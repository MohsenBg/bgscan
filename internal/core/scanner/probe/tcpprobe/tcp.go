package tcpprobe

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/netutil"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
	"github.com/MohsenBg/bgscan/internal/logger"
)

// TCPProbe verifies Layer-4 reachability and measures handshake RTT without
// making assumptions about the application-layer protocol.
type TCPProbe struct {
	log            *logger.Logger
	dialer         net.Dialer
	defaultPort    uint16
	tries          uint16
	dynamicPort    bool
	resolveDomains bool
}

// Option configures a TCPProbe.
type Option func(*TCPProbe)

// WithDynamicPort makes the probe use the target's port when one is set,
// falling back to the configured default port otherwise.
func WithDynamicPort(enabled bool) Option {
	return func(p *TCPProbe) { p.dynamicPort = enabled }
}

// WithResolveDomains tells the engine to resolve domain targets before the
// probe runs, so only addresses reach it.
func WithResolveDomains(enabled bool) Option {
	return func(p *TCPProbe) { p.resolveDomains = enabled }
}

// WithPort sets the default target port.
func WithPort(port uint16) Option {
	return func(p *TCPProbe) {
		if port != 0 {
			p.defaultPort = port
		}
	}
}

// WithTimeout sets the connection timeout.
func WithTimeout(timeout time.Duration) Option {
	return func(p *TCPProbe) {
		if timeout > 0 {
			p.dialer.Timeout = timeout
		}
	}
}

// WithTries sets the number of connection attempts per target.
func WithTries(tries uint16) Option {
	return func(p *TCPProbe) {
		if tries > 0 {
			p.tries = tries
		}
	}
}

// NewTCPProbe creates a TCPProbe with defaults (port 80, 2s timeout, 1 try)
// and applies opts.
func NewTCPProbe(log *logger.Logger, opts ...Option) probe.Probe {
	prb := &TCPProbe{
		log:         log,
		defaultPort: 80,
		tries:       1,
		dialer: net.Dialer{
			Timeout: 2 * time.Second,
		},
	}

	for _, opt := range opts {
		if opt != nil {
			opt(prb)
		}
	}

	return prb
}

// Schema returns the result schema for TCP probes.
func (p *TCPProbe) Schema() result.ResultSchema {
	return Schema
}

// Init implements probe.Probe. It is a no-op since TCPProbe is stateless.
func (p *TCPProbe) Init(_ context.Context) error {
	return nil
}

// Kinds reports which target kinds the probe accepts. It accepts both IP and
// domain targets by default; with ResolveDomains set, domains are resolved
// before the probe runs and only addresses reach it.
func (p *TCPProbe) Kinds() probe.Kindset {
	if p.resolveDomains {
		return probe.AcceptIP
	}
	return probe.AcceptIP | probe.AcceptDomain
}

// Run implements probe.Probe. It attempts up to `tries` TCP handshakes to the
// target address. Timeouts are retried, while other errors (e.g., connection
// refused) fail immediately to preserve scanning throughput. On success, it
// returns a TCPResult with the latency of the first successful attempt.
func (p *TCPProbe) Run(ctx context.Context, t target.Target) (result.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	port := t.Port()
	if !p.dynamicPort || port == 0 {
		port = p.defaultPort
	}

	address := net.JoinHostPort(t.DialHost(), strconv.FormatUint(uint64(port), 10))

	var lastErr error

	for i := 0; i < int(p.tries); i++ {
		start := time.Now()

		conn, err := p.dialer.DialContext(ctx, "tcp", address)
		if err != nil {
			lastErr = err
			if netutil.IsTimeout(err) {
				continue
			}
			return nil, probe.NormalizeErr(err)
		}

		rtt := time.Since(start)

		if err := conn.Close(); err != nil {
			p.log.Error("error closing connection: %v", err)
		}

		resolvedFrom := ""
		if t.IsDomain() && t.Addr().IsValid() {
			resolvedFrom = t.Addr().String()
		}

		return TCPResult{
			BaseResult: probe.BaseResult{
				Target:  t.WithPort(port),
				Latency: rtt,
			},
			ResolvedFrom: resolvedFrom,
			Tries:        i + 1,
		}, nil
	}

	return nil, probe.NormalizeErr(fmt.Errorf("tcp probe failed after %d tries: %w", p.tries, lastErr))
}

// Close implements probe.Probe. It is a no-op, as connections are released
// immediately after each attempt within Run.
func (p *TCPProbe) Close() error {
	return nil
}
