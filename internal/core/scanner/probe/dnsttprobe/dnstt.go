// Package dnsttprobe checks targets by opening a DNSTT tunnel
// through them. For each target it builds a tunnel that uses the
// target as its DNS resolver, connects through the tunnel with SSH
// or SOCKS as the stored DNSTT configuration says, and measures the
// latency of a plain HTTP request through that connection.
package dnsttprobe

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

// DNSTTProbe verifies connectivity through a DNSTT tunnel.
type DNSTTProbe struct {
	log              *logger.Logger
	cfg              dns.DNSTTConfig
	dnsttService     dns.DNSTTService
	sshService       ssh.SSHService
	socksService     socks.Service
	speedtestService speedtest.Service
	timeout          time.Duration
	tries            int
}

// Kinds returns AcceptIP | AcceptDomain: a tunnel may target an address or
// a hostname.
func (d *DNSTTProbe) Kinds() probe.Kindset {
	return probe.AcceptIP | probe.AcceptDomain
}

// Option configures a DNSTTProbe. Options are passed to NewDNSTTProbe.
type Option func(*DNSTTProbe)

// WithLogger sets the logger for probe lifecycle events (nil-safe).
func WithLogger(log *logger.Logger) Option {
	return func(p *DNSTTProbe) {
		p.log = log
	}
}

// WithDNSTTService sets the DNSTT service the probe uses. A nil service is ignored.
func WithDNSTTService(service dns.DNSTTService) Option {
	return func(p *DNSTTProbe) {
		if service != nil {
			p.dnsttService = service
		}
	}
}

// WithSSHService sets the SSH service the probe uses. A nil service is ignored.
func WithSSHService(service ssh.SSHService) Option {
	return func(p *DNSTTProbe) {
		if service != nil {
			p.sshService = service
		}
	}
}

// WithSocksService sets the SOCKS service the probe uses. A nil service is ignored.
func WithSocksService(service socks.Service) Option {
	return func(p *DNSTTProbe) {
		if service != nil {
			p.socksService = service
		}
	}
}

// WithSpeedtestService sets the speed test service the probe uses. A nil service is ignored.
func WithSpeedtestService(service speedtest.Service) Option {
	return func(p *DNSTTProbe) {
		if service != nil {
			p.speedtestService = service
		}
	}
}

// WithTries sets how many times a failed probe is retried.
// Values below 1 are ignored; the default is a single attempt.
func WithTries(n int) Option {
	return func(p *DNSTTProbe) {
		if n >= 1 {
			p.tries = n
		}
	}
}

// NewDNSTTProbe creates a DNSTTProbe from a stored DNSTT configuration.
// It returns an error that joins every configuration problem found
// when the configuration is invalid. Services that no option sets are
// created with their default constructors.
func NewDNSTTProbe(
	config dns.DNSTTConfig,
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

	p := &DNSTTProbe{
		cfg:     config,
		timeout: timeout,
		tries:   1,
	}

	for _, opt := range opts {
		opt(p)
	}

	if p.dnsttService == nil {
		p.dnsttService = dns.NewDNSTTService()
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

// Schema returns the result schema for DNSTT probe results.
func (d *DNSTTProbe) Schema() result.ResultSchema {
	return Schema
}

// Init does nothing. The probe builds a fresh tunnel for each target
// in Run, so it has no shared state to set up.
func (d *DNSTTProbe) Init(context.Context) error {
	return nil
}

// Run tests DNSTT connectivity for the entry's host, retrying failed
// attempts up to the configured tries. It returns the context error
// at once when ctx is cancelled, and it returns the last failure,
// passed through probe.NormalizeErr, after all tries fail.
func (d *DNSTTProbe) Run(ctx context.Context, t target.Target) (result.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	tries := d.tries
	if tries < 1 {
		tries = 1
	}

	var err error
	for attempt := 0; attempt < tries; attempt++ {
		var res result.Result
		if res, err = d.runOnce(ctx, t); err == nil {
			return res, nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
	}

	return nil, probe.NormalizeErr(err)
}

func (d *DNSTTProbe) runOnce(ctx context.Context, t target.Target) (result.Result, error) {
	cfg := d.cfg
	tunnel, err := d.dnsttService.NewTunnel(ctx, cfg, t.HostName())
	if err != nil {
		return nil, err
	}
	defer func() {
		err := tunnel.Close()
		if err != nil {
			d.log.Debug("close DNSTT tunnel: %v", err)
		}
	}()

	var dialContext func(context.Context, string, string) (net.Conn, error)

	switch d.cfg.ProxyType {
	case dns.ResolverProxySSH:
		dialContext, err = d.dialSSH(ctx, tunnel)
	case dns.ResolverProxySOCKS:
		dialContext, err = d.dialSOCKS(tunnel)
	default:
		return nil, fmt.Errorf("unsupported proxy type: %v", d.cfg.ProxyType)
	}

	if err != nil {
		return nil, err
	}

	return d.measureLatency(ctx, t, dialContext)
}

// dialSSH authenticates an SSH session over tunnel and returns a
// DialContext that proxies connections through it.
func (d *DNSTTProbe) dialSSH(ctx context.Context, tunnel net.Conn) (func(context.Context, string, string) (net.Conn, error), error) {
	if d.cfg.AuthMethod == dns.AuthNone {
		return nil, errors.New("SSH authentication is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	port := d.cfg.ProxyPort
	if port == 0 {
		port = 22
	}
	addr := net.JoinHostPort(d.cfg.Domain, strconv.Itoa(int(port)))

	auth := ssh.SSHConfig{
		Password:         d.cfg.Password,
		User:             d.cfg.Username,
		KnownHostsFile:   d.cfg.KnownHostsFile,
		HandshakeTimeout: d.timeout,
	}

	if d.cfg.AuthMethod == dns.AuthKey {
		auth = ssh.SSHConfig{
			User:             d.cfg.Username,
			PrivateKey:       d.cfg.PrivateKey,
			KnownHostsFile:   d.cfg.KnownHostsFile,
			HandshakeTimeout: d.timeout,
		}
	}

	type sshResult struct {
		client *ssh.Client
		err    error
	}
	resultCh := make(chan sshResult, 1)
	go func() {
		client, err := d.sshService.Connect(ctx, tunnel, addr, auth)
		resultCh <- sshResult{client: client, err: err}
	}()

	select {
	case <-ctx.Done():
		err := tunnel.Close()
		if err != nil {
			d.log.Debug("close tunnel: %s", err.Error())
		}
		return nil, fmt.Errorf("connect SSH proxy: %w", ctx.Err())
	case res := <-resultCh:
		if res.err != nil {
			return nil, fmt.Errorf("connect SSH proxy: %w", res.err)
		}
		return d.sshService.SSHDialContext(res.client), nil
	}
}

// dialSOCKS returns a DialContext that performs the SOCKS5 handshake over
// tunnel using the real destination address requested by the caller.
func (d *DNSTTProbe) dialSOCKS(tunnel net.Conn) (func(context.Context, string, string) (net.Conn, error), error) {
	if d.cfg.AuthMethod == dns.AuthKey {
		return nil, errors.New("SOCKS proxy does not support key authentication")
	}

	socksConfig := socks.Config{
		Password: d.cfg.Password,
		User:     d.cfg.Username,
	}

	if d.cfg.AuthMethod == dns.AuthNone {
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
			conn, err := d.socksService.Connect(ctx, tunnel, address, socksConfig)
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

func (d *DNSTTProbe) measureLatency(
	ctx context.Context,
	t target.Target,
	dialContext func(context.Context, string, string) (net.Conn, error),
) (result.Result, error) {
	sess, err := d.speedtestService.Open(speedtest.SessionConfig{DialContext: dialContext})
	if err != nil {
		return nil, fmt.Errorf("open speedtest session: %w", err)
	}
	defer sess.Close()

	latency, err := sess.MeasureLatency(ctx, speedtest.LatencyConfig{
		Timeout:    d.timeout,
		MaxLatency: d.timeout,
		URL:        speedtest.GoogleGenerate204HTTP,
	})
	if err != nil {
		return nil, fmt.Errorf("measure latency: %w", err)
	}

	return DNSTTResult{
		BaseResult: probe.BaseResult{
			Target:  t.WithPort(d.cfg.ResolverPort),
			Latency: latency.RTT,
		},
		Transport:         d.cfg.ResolverType,
		AuthMethod:        d.cfg.AuthMethod,
		ResolverProxyType: d.cfg.ProxyType,
	}, nil
}

// Close releases resources owned by the probe.
func (v *DNSTTProbe) Close() error {
	return nil
}
