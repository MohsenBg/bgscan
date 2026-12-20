package vaydnsprobe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/socks"
	"github.com/MohsenBg/bgscan/internal/core/speedtest"
	"github.com/MohsenBg/bgscan/internal/core/ssh"
	"github.com/MohsenBg/bgscan/internal/core/target"
	"github.com/MohsenBg/bgscan/internal/logger"
)

// VayDNSProbe verifies connectivity through a VayDNS tunnel.
type VayDNSProbe struct {
	log              *logger.Logger
	cfg              dns.VayDNSConfig
	vaydnsService    dns.VayDNSService
	sshService       ssh.SSHService
	socksService     socks.Service
	speedtestService speedtest.Service
	timeout          time.Duration
	tries            int
}

// Kinds returns AcceptIP | AcceptDomain: a tunnel may target an address or
// a hostname.
func (v *VayDNSProbe) Kinds() probe.Kindset {
	return probe.AcceptIP | probe.AcceptDomain
}

// Option configures a VayDNSProbe.
type Option func(*VayDNSProbe)

// WithLogger sets the logger for probe lifecycle events (nil-safe).
func WithLogger(log *logger.Logger) Option {
	return func(p *VayDNSProbe) {
		p.log = log
	}
}

// WithVayDNSService sets the VayDNS service the probe uses.
// A nil service is ignored.
func WithVayDNSService(service dns.VayDNSService) Option {
	return func(p *VayDNSProbe) {
		if service != nil {
			p.vaydnsService = service
		}
	}
}

// WithSSHService sets the SSH service the probe uses.
// A nil service is ignored.
func WithSSHService(service ssh.SSHService) Option {
	return func(p *VayDNSProbe) {
		if service != nil {
			p.sshService = service
		}
	}
}

// WithSocksService sets the SOCKS service the probe uses.
// A nil service is ignored.
func WithSocksService(service socks.Service) Option {
	return func(p *VayDNSProbe) {
		if service != nil {
			p.socksService = service
		}
	}
}

// WithSpeedtestService sets the speed test service the probe uses.
// A nil service is ignored.
func WithSpeedtestService(service speedtest.Service) Option {
	return func(p *VayDNSProbe) {
		if service != nil {
			p.speedtestService = service
		}
	}
}

// WithTries sets how many times a failed probe is retried.
// Values below 1 are ignored; the default is a single attempt.
func WithTries(n int) Option {
	return func(p *VayDNSProbe) {
		if n >= 1 {
			p.tries = n
		}
	}
}

// NewVayDNSProbe creates a VayDNSProbe from config and timeout.
// It returns an error when config fails validation. Services that
// no option sets get their default implementations.
func NewVayDNSProbe(
	config dns.VayDNSConfig,
	timeout time.Duration,
	opts ...Option,
) (probe.Probe, error) {
	if errs := config.Validate(); len(errs) != 0 {
		var joined error
		for field, err := range errs {
			joined = errors.Join(joined, fmt.Errorf("%s: %w", field, err))
		}
		return nil, joined
	}

	p := &VayDNSProbe{
		cfg:     config,
		timeout: timeout,
		tries:   1,
	}

	for _, opt := range opts {
		opt(p)
	}

	if p.vaydnsService == nil {
		p.vaydnsService = dns.NewVayDNSService()
	}
	if p.sshService == nil {
		p.sshService = ssh.NewSSHService()
	}
	if p.socksService == nil {
		p.socksService = socks.NewService()
	}
	if p.speedtestService == nil {
		p.speedtestService = speedtest.NewService(speedtest.Options{})
	}

	return p, nil
}

// Schema returns the result schema for VayDNS results.
func (v *VayDNSProbe) Schema() result.ResultSchema {
	return Schema
}

// Init does nothing because the probe needs no setup.
func (v *VayDNSProbe) Init(context.Context) error {
	return nil
}

// Run tests VayDNS connectivity for the entry's address, retrying failed
// attempts up to the configured tries.
func (v *VayDNSProbe) Run(ctx context.Context, t target.Target) (result.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	tries := v.tries
	if tries < 1 {
		tries = 1
	}

	var err error
	for attempt := 0; attempt < tries; attempt++ {
		var res result.Result
		if res, err = v.runOnce(ctx, t); err == nil {
			return res, nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
	}

	return nil, probe.NormalizeErr(err)
}

func (v *VayDNSProbe) runOnce(ctx context.Context, t target.Target) (result.Result, error) {
	// The scanned target acts as the DNS resolver, matching the
	// Slipstream and DNSTT probes.
	tunnel, err := v.vaydnsService.NewTunnel(ctx, v.cfg, t.HostName())
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := tunnel.Close(); err != nil {
			v.log.Debug("close VayDNS tunnel: %v", err)
		}
	}()

	var dialContext func(context.Context, string, string) (net.Conn, error)

	switch v.cfg.ProxyType {
	case dns.ResolverProxySSH:
		dialContext, err = v.dialSSH(ctx, tunnel)
	case dns.ResolverProxySOCKS:
		dialContext, err = v.dialSOCKS(tunnel)
	default:
		return nil, fmt.Errorf("unsupported proxy type: %v", v.cfg.ProxyType)
	}
	if err != nil {
		return nil, err
	}

	return v.measureLatency(ctx, t, dialContext)
}

// dialSSH authenticates an SSH session over tunnel and returns a
// DialContext that proxies connections through it.
func (v *VayDNSProbe) dialSSH(ctx context.Context, tunnel net.Conn) (func(context.Context, string, string) (net.Conn, error), error) {
	if v.cfg.AuthMethod == dns.AuthNone {
		return nil, errors.New("SSH authentication is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	port := v.cfg.ProxyPort
	if port == 0 {
		port = 22
	}
	addr := net.JoinHostPort(v.cfg.Domain, strconv.Itoa(int(port)))

	auth := ssh.SSHConfig{
		Password:         v.cfg.Password,
		User:             v.cfg.Username,
		KnownHostsFile:   v.cfg.KnownHostsFile,
		HandshakeTimeout: v.timeout,
	}
	if v.cfg.AuthMethod == dns.AuthKey {
		auth = ssh.SSHConfig{
			User:             v.cfg.Username,
			PrivateKey:       v.cfg.PrivateKey,
			KnownHostsFile:   v.cfg.KnownHostsFile,
			HandshakeTimeout: v.timeout,
		}
	}

	type sshResult struct {
		client *ssh.Client
		err    error
	}
	resultCh := make(chan sshResult, 1)
	go func() {
		client, err := v.sshService.Connect(ctx, tunnel, addr, auth)
		resultCh <- sshResult{client: client, err: err}
	}()

	select {
	case <-ctx.Done():
		err := tunnel.Close()
		if err != nil {
			v.log.Debug("close tunnel: %s", err.Error())
		}
		return nil, fmt.Errorf("connect SSH proxy: %w", ctx.Err())
	case res := <-resultCh:
		if res.err != nil {
			return nil, fmt.Errorf("connect SSH proxy: %w", res.err)
		}
		return v.sshService.SSHDialContext(res.client), nil
	}
}

// dialSOCKS returns a DialContext that performs the SOCKS5 handshake over
// tunnel using the real destination address requested by the caller.
func (v *VayDNSProbe) dialSOCKS(tunnel net.Conn) (func(context.Context, string, string) (net.Conn, error), error) {
	if v.cfg.AuthMethod == dns.AuthKey {
		return nil, errors.New("SOCKS proxy does not support key authentication")
	}

	socksConfig := socks.Config{
		Password: v.cfg.Password,
		User:     v.cfg.Username,
	}

	if v.cfg.AuthMethod == dns.AuthNone {
		socksConfig.User = ""
	}

	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		type socksResult struct {
			conn net.Conn
			err  error
		}
		resultCh := make(chan socksResult, 1)
		go func() {
			conn, err := v.socksService.Connect(ctx, tunnel, address, socksConfig)
			resultCh <- socksResult{conn: conn, err: err}
		}()

		select {
		case <-ctx.Done():
			_ = tunnel.Close()
			return nil, fmt.Errorf("connect SOCKS proxy: %w", ctx.Err())
		case res := <-resultCh:
			if res.err != nil {
				return nil, fmt.Errorf("connect SOCKS proxy: %w", res.err)
			}
			return res.conn, nil
		}
	}, nil
}

func (v *VayDNSProbe) measureLatency(
	ctx context.Context,
	t target.Target,
	dialContext func(context.Context, string, string) (net.Conn, error),
) (result.Result, error) {
	sess, err := v.speedtestService.Open(speedtest.SessionConfig{DialContext: dialContext})
	if err != nil {
		return nil, fmt.Errorf("open speedtest session: %w", err)
	}
	defer sess.Close()

	latency, err := sess.MeasureLatency(ctx, speedtest.LatencyConfig{
		Timeout:    v.timeout,
		MaxLatency: v.timeout,
		URL:        speedtest.GoogleGenerate204HTTP,
	})
	if err != nil {
		return nil, fmt.Errorf("measure latency: %w", err)
	}

	return VayDNSResult{
		BaseResult: probe.BaseResult{
			Target:  t.WithPort(v.cfg.ResolverPort),
			Latency: latency.RTT,
		},
		Transport:         v.cfg.ResolverType,
		AuthMethod:        v.cfg.AuthMethod,
		ResolverProxyType: v.cfg.ProxyType,
	}, nil
}

// Close releases resources owned by the probe.
func (v *VayDNSProbe) Close() error {
	return nil
}
