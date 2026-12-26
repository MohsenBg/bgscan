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
	log         *logger.Logger
	port        uint16
	timeout     time.Duration
	dialer      net.Dialer
	tries       uint16
	dynamicPort bool
}

// NewTCPProbe creates a TCPProbe targeting the specified port.
// If dynamicPort is enabled, a nonzero target port overrides the configured port.
// If the configured port is invalid or out of range, it defaults to 80.
func NewTCPProbe(port string, timeout time.Duration, tries uint16, dynamicPort bool, log *logger.Logger) probe.Probe {
	p, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		p = 80
	}

	return &TCPProbe{
		log:         log,
		port:        uint16(p),
		tries:       tries,
		dynamicPort: dynamicPort,
		timeout:     timeout,
		dialer: net.Dialer{
			Timeout: timeout,
		},
	}
}

// Schema returns the result schema for TCP probes.
func (p *TCPProbe) Schema() result.ResultSchema {
	return Schema
}

// Init implements probe.Probe. It is a no-op since TCPProbe is stateless.
func (p *TCPProbe) Init(_ context.Context) error {
	return nil
}

// Input returns target.KindHost, so Run accepts IP and domain targets.
func (p *TCPProbe) Input() target.Kind {
	return target.KindHost
}

// Run implements probe.Probe. It attempts up to `tries` TCP handshakes to the
// target address. Timeouts are retried, while other errors (e.g., connection
// refused) fail immediately to preserve scanning throughput. On success, it
// returns a TCPResult with the latency of the first successful attempt.
func (p *TCPProbe) Run(ctx context.Context, entry target.Entry) (result.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var host string
	switch entry.Kind {
	case target.KindIP:
		host = entry.IP.Addr().String()
	case target.KindDomain:
		host = entry.Domain
	default:
		return nil, fmt.Errorf("unsupported target kind %s", entry.Kind)
	}

	port := p.port
	if p.dynamicPort && entry.Port != 0 {
		port = entry.Port
	}
	address := net.JoinHostPort(host, strconv.FormatUint(uint64(port), 10))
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

		return TCPResult{
			Entry:   entry,
			Port:    port,
			Latency: rtt,
			Tries:   i + 1,
		}, nil
	}

	return nil, probe.NormalizeErr(fmt.Errorf("tcp probe failed after %d tries: %w", p.tries, lastErr))
}

// Close implements probe.Probe. It is a no-op, as connections are released
// immediately after each attempt within Run.
func (p *TCPProbe) Close() error {
	return nil
}
