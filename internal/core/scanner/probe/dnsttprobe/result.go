package dnsttprobe

import (
	"fmt"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
)

const Name = "DNSTT"

// Schema defines the database layout and parsing rules for DNSTT probe outcomes.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "dnstt",
	Parser:    parseDNSTTResult,
}

// DNSTTResult holds the outcome of a single DNSTT tunnel probe.
//
// Latency measures only the proxy validation phase, from the first
// byte sent through the tunnel until a valid response is received.
// It excludes the initial tunnel startup overhead.
type DNSTTResult struct {
	probe.BaseResult
	Transport         dns.ResolverType      // Underlying DNS transport used for the tunnel (e.g., UDP, DoH, DoT).
	AuthMethod        dns.AuthMethod        // How the tunnel authenticates.
	ResolverProxyType dns.ResolverProxyType // Proxy type used to reach the resolver.
}

// Key returns the identity of the probed target with probe index prefix.
func (r DNSTTResult) Key() string { return "0:" + r.Target.Key() }

// Equal reports whether rs has the same key as r. It must be overridden
// alongside Key so the prefixed identity is used on both sides.
func (r DNSTTResult) Equal(rs result.Result) bool {
	return r.Key() == rs.Key()
}

// ToRecord returns the result as a record row. The target comes
// first, in value, port, uri, enable form. The measurements follow.
func (r DNSTTResult) ToRecord() []string {
	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		string(r.Transport),
		string(r.AuthMethod),
		string(r.ResolverProxyType),
	)
}

func parseDNSTTResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 4)
	if err != nil {
		return nil, err
	}

	latency, err := time.ParseDuration(fields[0])
	if err != nil {
		return nil, fmt.Errorf("parse latency: %w", err)
	}

	return DNSTTResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: latency,
		},
		Transport:         dns.ParseResolverType(fields[1]),
		AuthMethod:        dns.ParseAuthMethod(fields[2]),
		ResolverProxyType: dns.ParseResolverProxyType(fields[3]),
	}, nil
}
