package xrayprobe

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/config"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/portmgr"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/speedtest"
	"github.com/MohsenBg/bgscan/internal/core/target"
	"github.com/MohsenBg/bgscan/internal/core/xray"
	"github.com/MohsenBg/bgscan/internal/logger"
	"github.com/xtls/xray-core/shared"
)

// XrayService is the probe's view of xray.XrayService.
type XrayService interface {
	// GetOutboundTemplateByName returns the named outbound template.
	GetOutboundTemplateByName(string) (*xray.OutboundFile, error)
	// GenerateConfig builds a config for addr from an outbound template.
	GenerateConfig(outbound string, addr string, localPort, remotePort uint16) (*xray.Config, error)
	// ValidateConfig checks that a config can run.
	ValidateConfig(context.Context, *xray.Config) error
	// Start runs an Xray instance from a config.
	Start(context.Context, *xray.Config) (xray.Instance, error)
	// CloseShared releases process wide state shared by all instances.
	CloseShared() error
}

// XrayProbe validates connectivity and performance through a temporary local
// Xray SOCKS proxy configured for a target IP.
type XrayProbe struct {
	log   *logger.Logger
	pm    portmgr.Manager
	xray  XrayService
	speed speedtest.Service

	outbound       string
	latencyTimeout time.Duration
	downloadCfg    speedtest.DownloadConfig
	uploadCfg      speedtest.UploadConfig
	testMode       config.ConnectivityTest
	dynamicPort    bool

	newSpeed func(speedtest.Options) speedtest.Service
}

// Kinds returns AcceptIP | AcceptDomain: Xray accepts addresses and domains.
func (p *XrayProbe) Kinds() probe.Kindset {
	return probe.AcceptIP | probe.AcceptDomain
}

// Option configures an XrayProbe.
type Option func(*XrayProbe)

// WithLogger sets the logger for probe lifecycle events (nil-safe).
func WithLogger(log *logger.Logger) Option {
	return func(p *XrayProbe) {
		p.log = log
	}
}

// WithXrayService uses service for Xray configuration and instance operations.
func WithXrayService(service XrayService) Option {
	return func(p *XrayProbe) {
		if service != nil {
			p.xray = service
		}
	}
}

// WithSpeedTester uses tester for proxy latency and speed measurements.
func WithSpeedTester(tester speedtest.Service) Option {
	return func(p *XrayProbe) {
		if tester != nil {
			p.speed = tester
		}
	}
}

// withSpeedFactory replaces speed service construction in tests.
func withSpeedFactory(factory func(speedtest.Options) speedtest.Service) Option {
	return func(p *XrayProbe) {
		if factory != nil {
			p.newSpeed = factory
		}
	}
}

// NewXrayProbe creates an Xray probe for outboundName.
func NewXrayProbe(
	cfg *config.XrayConfig,
	outboundName string,
	pm portmgr.Manager,
	opts ...Option,
) (probe.Probe, error) {
	if cfg == nil {
		return nil, fmt.Errorf("xray config is nil")
	}

	if pm == nil {
		return nil, fmt.Errorf("port manager is nil")
	}

	if outboundName == "" {
		return nil, fmt.Errorf("outbound template name is empty")
	}

	timeout := cfg.Timeout.Duration()
	if timeout <= 0 {
		return nil, fmt.Errorf("xray timeout must be positive")
	}

	downloadCfg := speedtest.DefaultDownloadConfig()
	downloadCfg.Size = int64(cfg.SpeedTestDownloadSize) << 10
	downloadCfg.WarmUpSkip = int64(cfg.WarmUpSkip) << 10
	downloadCfg.MinSlopeDuration = cfg.SpeedTestMinSlopeDuration.Duration()
	downloadCfg.MinSpeed = speedtest.BitsPerSec(cfg.MinDownloadSpeed) * speedtest.Kbps
	downloadCfg.Timeout = cfg.SpeedTestDownloadTimeout.Duration()
	if err := downloadCfg.Validate(); err != nil {
		return nil, fmt.Errorf("xray download speed test config: %w", err)
	}

	uploadCfg := speedtest.DefaultUploadConfig()
	uploadCfg.Size = int64(cfg.SpeedTestUploadSize) << 10
	uploadCfg.MinSpeed = speedtest.BitsPerSec(cfg.MinUploadSpeed) * speedtest.Kbps
	uploadCfg.Timeout = cfg.SpeedTestUploadTimeout.Duration()
	if err := uploadCfg.Validate(); err != nil {
		return nil, fmt.Errorf("xray upload speed test config: %w", err)
	}

	p := &XrayProbe{
		pm:       pm,
		newSpeed: speedtest.NewService,

		outbound:       outboundName,
		latencyTimeout: timeout,
		downloadCfg:    downloadCfg,
		uploadCfg:      uploadCfg,
		testMode:       cfg.ConnectivityTestType,
		dynamicPort:    cfg.DynamicPort,
	}

	for _, opt := range opts {
		opt(p)
	}

	if p.speed == nil {
		p.speed = p.newSpeed(speedtest.Options{
			Concurrency: cfg.SpeedTestConcurrency,
		})
	}

	if p.xray == nil {
		p.xray = xray.NewXrayService(xray.WithScanTuning(shared.ScanTuning{
			DialTimeout:        timeout,
			MaxConcurrentDials: cfg.MaxConcurrentDials,
			DialMaxAttempts:    cfg.DialMaxAttempts,
		}))
	}

	if _, err := p.xray.GetOutboundTemplateByName(outboundName); err != nil {
		return nil, fmt.Errorf("unknown outbound template %q: %w", outboundName, err)
	}

	return p, nil
}

// Schema returns the result schema for Xray results.
func (p *XrayProbe) Schema() result.ResultSchema {
	return Schema
}

// Init validates the outbound template once; per-IP configs only swap the
// address, so Run skips per-target validation.
func (p *XrayProbe) Init(ctx context.Context) error {
	port, err := p.pm.Get(ctx)
	if err != nil {
		return fmt.Errorf("lease port for Xray config validation: %w", err)
	}
	p.pm.Release(port)

	cfg, err := p.xray.GenerateConfig(p.outbound, "127.0.0.1", port, 0)
	if err != nil {
		return fmt.Errorf("generate Xray config for validation: %w", err)
	}

	if err := p.xray.ValidateConfig(ctx, cfg); err != nil {
		return fmt.Errorf("outbound template %q is invalid: %w", p.outbound, err)
	}

	return nil
}

// Run starts a temporary Xray instance for the target's host and performs
// the configured connectivity, download, and upload checks. When DynamicPort
// is enabled, a non-zero target port overrides the outbound template's remote
// port; a zero port keeps the template's port.
func (p *XrayProbe) Run(ctx context.Context, t target.Target) (result.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	port, err := p.pm.Get(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		return nil, probe.NormalizeErr(fmt.Errorf("lease port for Xray: %w", err))
	}
	defer p.pm.Release(port)

	var cfgPort uint16
	if p.dynamicPort {
		cfgPort = t.Port()
	}

	cfg, err := p.xray.GenerateConfig(p.outbound, t.HostName(), port, cfgPort)
	if err != nil {
		return nil, probe.NormalizeErr(fmt.Errorf("generate Xray config: %w", err))
	}

	inst, err := p.xray.Start(ctx, cfg)
	if err != nil {
		return nil, probe.NormalizeErr(fmt.Errorf("start Xray: %w", err))
	}

	// Always closed via defer below.
	defer func() {
		if err := inst.Close(); err != nil && p.log != nil {
			p.log.Error("terminate Xray: %v", err)
		}
	}()

	addr := net.JoinHostPort("127.0.0.1", fmt.Sprint(port))

	if err := p.pm.WaitOpen(ctx, addr, time.Second); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, probe.NormalizeErr(fmt.Errorf("wait for Xray proxy: %w", err))
	}

	sess, err := p.speed.Open(speedtest.SessionConfig{ProxyPort: port})
	if err != nil {
		return nil, probe.NormalizeErr(fmt.Errorf("open speedtest session: %w", err))
	}
	defer sess.Close()

	latency, err := sess.MeasureLatency(ctx, speedtest.LatencyConfig{
		Timeout: p.latencyTimeout,
	})
	if err != nil {
		return nil, probe.NormalizeErr(fmt.Errorf("measure latency: %w", err))
	}

	res := XrayResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: latency.RTT,
		},
	}

	if p.testMode == config.ConnectivityOnly {
		return res, nil
	}

	if p.testMode == config.DownloadSpeedOnly || p.testMode == config.Both {
		download, err := sess.MeasureDownload(ctx, p.downloadCfg)
		if err != nil {
			return nil, probe.NormalizeErr(fmt.Errorf("measure download: %w", err))
		}
		res.Download = download.Speed
	}

	if p.testMode == config.UploadSpeedOnly || p.testMode == config.Both {
		upload, err := sess.MeasureUpload(ctx, p.uploadCfg)
		if err != nil {
			return nil, probe.NormalizeErr(fmt.Errorf("measure upload: %w", err))
		}
		res.Upload = upload.Speed
	}

	return res, nil
}

// Close releases process-global transport state shared by all Xray
// instances (pooled dialers, stuck dials). Run's defer inst.Close() per IP
// is not enough: globals outlive every instance.
// Call once after a scan, when no concurrent Run is in flight.
func (p *XrayProbe) Close() error {
	if p.xray != nil {
		return p.xray.CloseShared()
	}
	return nil
}
