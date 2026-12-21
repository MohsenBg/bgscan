package resolveprobe

import (
	"context"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// queryExecutor abstracts DNS query execution, primarily to allow
// mocking in tests.
type queryExecutor func(ctx context.Context, q dns.Query) (*dns.Msg, error)

// DNSRequest configures the parameters for testing a DNS resolver.
type DNSRequest struct {
	// Domain is the base domain to query.
	// If RandomSubdomain is true, a random prefix is added to bypass cache.
	Domain string

	// Port is the resolver port (e.g., 53).
	Port uint16

	// RandomSubdomain prevents resolver caching by appending a random
	// label to the Domain for each probe.
	RandomSubdomain bool

	// DpiCheck enables an honesty check using a guaranteed NXDOMAIN
	// (.invalid) prior to normal queries to detect hijacking or DPI.
	DpiCheck bool

	// DpiTimeout is the per-request timeout for DPI verification queries.
	// Defaults to 500ms if zero.
	DpiTimeout time.Duration

	// DpiTries is the max number of DPI verification attempts.
	// Defaults to 1 if zero or negative.
	DpiTries int

	// Edns0Size sets the advertised EDNS0 UDP buffer size.
	Edns0Size uint16

	// CheckTypes is the ordered list of DNS record types to test
	// (e.g., "A", "AAAA"). The first acceptable response stops the probe.
	CheckTypes []string

	// AcceptedRcodes lists the DNS response codes considered successful.
	// Responses outside this list are treated as failures for that type.
	AcceptedRcodes []uint16

	// Timeout is the per-query timeout for normal resolver tests.
	Timeout time.Duration

	// Transport is the underlying mechanism (UDP, TCP, DoT, DoH, etc.).
	Transport dns.ResolverType

	// Tries is the max number of retries per record type during normal probing.
	// Defaults to 1 if zero or negative.
	Tries int
}

// ResolverProbe validates a single DNS resolver IP address.
// It optionally performs a DPI/hijacking honesty check before executing
// standard record queries based on the DNSRequest configuration.
type ResolverProbe struct {
	request  *DNSRequest
	query    queryExecutor
	resolver dns.Resolver
}

// Kinds returns AcceptIP | AcceptDomain: a resolver may be an address or a
// hostname that resolves to one.
func (r *ResolverProbe) Kinds() probe.Kindset {
	return probe.AcceptIP | probe.AcceptDomain
}

// NewResolverProbe returns a probe that mutates req to ensure Tries and
// DpiTries are at least 1.
func NewResolverProbe(req *DNSRequest) probe.Probe {
	if req.Tries <= 0 {
		req.Tries = 1
	}

	if req.DpiTries <= 0 {
		req.DpiTries = 1
	}

	resolver := dns.NewResolver()

	return &ResolverProbe{
		request:  req,
		resolver: resolver,
		query: func(ctx context.Context, q dns.Query) (*dns.Msg, error) {
			return resolver.Query(ctx, q)
		},
	}
}

// Schema returns the result schema for this probe.
func (r *ResolverProbe) Schema() result.ResultSchema {
	return Schema
}

// Init is a no-op: the probe is stateless.
func (r *ResolverProbe) Init(_ context.Context) error {
	return nil
}

// Close is a no-op: the probe holds no shared resources to release.
func (r *ResolverProbe) Close() error {
	return nil
}

// Run validates the resolver at the target's host, with an optional DPI
// honesty check first. It returns a ResolverResult for the first check
// type that gets an accepted response code, and returns
// probe.ErrBadResponse when no check type gets one.
func (r *ResolverProbe) Run(ctx context.Context, t target.Target) (result.Result, error) {
	resolver := t.HostName()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if r.request.DpiCheck {
		if err := r.verifyResolverHonesty(ctx, resolver); err != nil {
			return nil, probe.NormalizeErr(err)
		}
	}

	res, err := r.executeNormalProbe(ctx, t)
	if err != nil {
		return nil, probe.NormalizeErr(err)
	}
	return res, nil
}

// verifyResolverHonesty queries a guaranteed-invalid .invalid domain; rcode 0
// means the resolver answers for names that cannot exist (hijacking/DPI).
func (r *ResolverProbe) verifyResolverHonesty(ctx context.Context, resolver string) error {
	fakeDomain := generateRandomString(16) + ".invalid"

	timeout := r.request.DpiTimeout
	if timeout == 0 {
		timeout = 500 * time.Millisecond
	}

	query := dns.Query{
		Resolver:         resolver,
		Port:             r.request.Port,
		Domain:           fakeDomain,
		RecordType:       dns.TypeA,
		Transport:        r.request.Transport,
		EDNSBufSize:      r.request.Edns0Size,
		RecursionDesired: true,
		Timeout:          timeout,
	}

	var lastErr error

	for i := 0; i < r.request.DpiTries; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		resp, err := r.query(ctx, query)
		if err != nil {
			lastErr = err
			continue
		}

		if resp.Rcode == 0 {
			return fmt.Errorf("%w: resolver returned rcode 0", probe.ErrBadResponse)
		}

		return nil
	}

	return fmt.Errorf("verify resolver honesty after %d tries: %w", r.request.DpiTries, lastErr)
}

// executeNormalProbe returns the first CheckType yielding an AcceptedRcode.
func (r *ResolverProbe) executeNormalProbe(ctx context.Context, t target.Target) (result.Result, error) {
	query := dns.Query{
		Resolver:         t.HostName(),
		Port:             r.request.Port,
		Transport:        r.request.Transport,
		EDNSBufSize:      r.request.Edns0Size,
		RecursionDesired: true,
		Timeout:          r.request.Timeout,
	}

	target := r.request.Domain
	if r.request.RandomSubdomain {
		target = generateRandomString(10) + "." + target
	}
	query.Domain = target

	for _, typeStr := range r.request.CheckTypes {
		query.RecordType = parseRecordType(typeStr)

		var lastErr error

		for i := 0; i < r.request.Tries; i++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}

			start := time.Now()

			resp, err := r.query(ctx, query)
			if err != nil {
				lastErr = err
				continue
			}

			latency := time.Since(start)

			if r.isRcodeAccepted(uint16(resp.Rcode)) {
				return ResolverResult{
					BaseResult: probe.BaseResult{
						Target:  t.WithPort(r.request.Port),
						Latency: latency,
					},
					RecordType: strings.ToUpper(typeStr),
					Tries:      i + 1,
					Rcode:      uint16(resp.Rcode),
					DPIChecked: r.request.DpiCheck,
				}, nil
			}

			break
		}

		_ = lastErr
	}

	return nil, fmt.Errorf("%w: no accepted rcode", probe.ErrBadResponse)
}

func (r *ResolverProbe) isRcodeAccepted(code uint16) bool {
	return slices.Contains(r.request.AcceptedRcodes, code)
}

// parseRecordType maps a string to a dns.RecordType, defaulting to TypeA.
func parseRecordType(s string) dns.RecordType {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "A":
		return dns.TypeA
	case "AAAA":
		return dns.TypeAAAA
	case "TXT":
		return dns.TypeTXT
	case "NS":
		return dns.TypeNS
	case "CNAME":
		return dns.TypeCNAME
	case "MX":
		return dns.TypeMX
	default:
		return dns.TypeA
	}
}

// generateRandomString returns n random lowercase alphanumerics. math/rand is
// fine here: cache-busting needs no cryptographic strength.
func generateRandomString(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = chars[rand.Intn(len(chars))]
	}

	return string(b)
}
