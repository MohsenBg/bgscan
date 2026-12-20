package masterdnsprobe

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/portmgr"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/socks"
	"github.com/MohsenBg/bgscan/internal/core/speedtest"
	"github.com/MohsenBg/bgscan/internal/core/target"
	"github.com/MohsenBg/bgscan/internal/logger"
)

// MasterDNSProbe verifies connectivity through a MasterDNS tunnel.
//
// The embedded MasterDNS client exposes a local no-auth SOCKS5 listener;
// the probe boots it against the scanned IP as resolver and measures
// latency through that listener.
type MasterDNSProbe struct {
	log              *logger.Logger
	pm               portmgr.Manager
	config           dns.MasterDNSConfig
	masterDNSService dns.MasterDNSService
	socksService     socks.Service
	speedtestService speedtest.Service
	timeout          time.Duration
	tries            int
}

// Kinds returns AcceptIP: MasterDNS needs an address, never a domain.
func (p *MasterDNSProbe) Kinds() probe.Kindset {
	return probe.AcceptIP
}

// Option sets one field of a MasterDNSProbe during construction.
type Option func(*MasterDNSProbe)

// WithLogger sets the logger for probe lifecycle events (nil-safe).
func WithLogger(log *logger.Logger) Option {
	return func(p *MasterDNSProbe) {
		p.log = log
	}
}

// WithMasterDNSService sets the MasterDNS service the probe uses.
// A nil service is ignored, so the default service stays in place.
func WithMasterDNSService(service dns.MasterDNSService) Option {
	return func(p *MasterDNSProbe) {
		if service != nil {
			p.masterDNSService = service
		}
	}
}

// WithSocksService sets the SOCKS service the probe uses.
// A nil service is ignored, so the default service stays in place.
func WithSocksService(service socks.Service) Option {
	return func(p *MasterDNSProbe) {
		if service != nil {
			p.socksService = service
		}
	}
}

// WithSpeedtestService sets the speed test service the probe uses.
// A nil service is ignored, so the default service stays in place.
func WithSpeedtestService(service speedtest.Service) Option {
	return func(p *MasterDNSProbe) {
		if service != nil {
			p.speedtestService = service
		}
	}
}

// WithTries sets how many times a failed probe is retried.
// Values below 1 are ignored; the default is a single attempt.
func WithTries(n int) Option {
	return func(p *MasterDNSProbe) {
		if n >= 1 {
			p.tries = n
		}
	}
}

// NewMasterDNSProbe creates a MasterDNSProbe with default services, then
// applies opts. It returns an error when pm is nil or the config
// fails validation.
func NewMasterDNSProbe(
	config dns.MasterDNSConfig,
	timeout time.Duration,
	pm portmgr.Manager,
	opts ...Option,
) (probe.Probe, error) {
	if pm == nil {
		return nil, fmt.Errorf("port manager is nil")
	}

	if errs := config.Validate(); len(errs) != 0 {
		return nil, joinConfigErrors(errs)
	}

	p := &MasterDNSProbe{
		pm:      pm,
		config:  config,
		timeout: timeout,
		tries:   1,
	}

	for _, opt := range opts {
		opt(p)
	}

	if p.masterDNSService == nil {
		p.masterDNSService = dns.NewMasterDNSService()
	}
	if p.socksService == nil {
		p.socksService = socks.NewService()
	}
	if p.speedtestService == nil {
		p.speedtestService = speedtest.NewService(speedtest.Options{})
	}

	return p, nil
}

// Schema returns the result schema for MasterDNS probes.
func (p *MasterDNSProbe) Schema() result.ResultSchema {
	return Schema
}

// Init is a no-op: the probe starts its tunnel inside Run.
func (p *MasterDNSProbe) Init(context.Context) error {
	return nil
}

// Run boots the embedded MasterDNS client against the entry's address and
// measures latency through its local SOCKS5 listener, retrying failed
// attempts up to the configured tries.
//
// Domain targets are refused: a probe needs an address, and nothing resolves
// names yet.
func (p *MasterDNSProbe) Run(ctx context.Context, t target.Target) (result.Result, error) {
	if !t.Addr().IsValid() {
		return nil, fmt.Errorf("%w: %s", probe.ErrDomainTarget, t.Domain())
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	localPort, err := p.pm.Get(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		return nil, fmt.Errorf("lease port for MasterDNS: %w", err)
	}
	defer p.pm.Release(localPort)

	tries := p.tries
	if tries < 1 {
		tries = 1
	}

	for attempt := 0; attempt < tries; attempt++ {
		var res result.Result
		if res, err = p.runOnce(ctx, t, localPort); err == nil {
			return res, nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
	}

	return nil, probe.NormalizeErr(err)
}

func (p *MasterDNSProbe) runOnce(ctx context.Context, t target.Target, localPort uint16) (result.Result, error) {
	// RunTunnel blocks until the tunnel session is ready.
	handle, err := p.masterDNSService.RunTunnel(ctx, p.config, t.Addr().String(), localPort)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := handle.Close(); err != nil {
			p.log.Debug("close MasterDNS tunnel: %v", err)
		}
	}()

	proxyAddr := net.JoinHostPort("127.0.0.1", fmt.Sprint(localPort))
	if err := p.pm.WaitOpen(ctx, proxyAddr, time.Second); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("wait for MasterDNS proxy: %w", err)
	}

	sess, err := p.speedtestService.Open(speedtest.SessionConfig{DialContext: p.dialSOCKS(proxyAddr)})
	if err != nil {
		return nil, fmt.Errorf("open speedtest session: %w", err)
	}
	defer sess.Close()

	latency, err := sess.MeasureLatency(ctx, speedtest.LatencyConfig{
		Timeout:    p.timeout,
		MaxLatency: p.timeout,
		URL:        speedtest.GoogleGenerate204HTTP,
	})
	if err != nil {
		return nil, fmt.Errorf("measure latency: %w", err)
	}

	return MasterDNSResult{
		BaseResult: probe.BaseResult{
			Target:  t.WithPort(p.config.ResolverPort),
			Latency: latency.RTT,
		},
		Enc: p.config.DataEncMethod,
	}, nil
}

// dialSOCKS dials through the embedded client's local no-auth SOCKS5
// listener on each call.
func (p *MasterDNSProbe) dialSOCKS(proxyAddr string) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, _, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", proxyAddr)
		if err != nil {
			return nil, fmt.Errorf("dial MasterDNS proxy: %w", err)
		}

		socksConn, err := p.socksService.Connect(ctx, conn, address, socks.Config{})
		if err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("connect SOCKS proxy: %w", err)
		}

		return socksConn, nil
	}
}

// Close releases no shared resources. Each Run cleans up its own tunnel.
func (p *MasterDNSProbe) Close() error {
	return nil
}
