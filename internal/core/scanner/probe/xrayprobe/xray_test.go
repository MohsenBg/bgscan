package xrayprobe

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/config"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/speedtest"
	"github.com/MohsenBg/bgscan/internal/core/target"
	"github.com/MohsenBg/bgscan/internal/core/xray"
)

type fakePortManager struct {
	port        uint16
	getErr      error
	waitOpenErr error
	released    []uint16
}

func (m *fakePortManager) Get(context.Context) (uint16, error) {
	return m.port, m.getErr
}

func (m *fakePortManager) Release(port uint16) {
	m.released = append(m.released, port)
}

func (m *fakePortManager) Close() {}

func (m *fakePortManager) WaitOpen(context.Context, string, time.Duration) error {
	return m.waitOpenErr
}

type fakeInstance struct {
	closed   bool
	closeErr error
}

func (i *fakeInstance) Close() error {
	i.closed = true
	return i.closeErr
}

type fakeXrayService struct {
	templateErr error
	generateErr error
	validateErr error
	startErr    error

	instance *fakeInstance

	lastAddr       string
	lastRemotePort uint16
}

func (s *fakeXrayService) GetOutboundTemplateByName(string) (*xray.OutboundFile, error) {
	if s.templateErr != nil {
		return nil, s.templateErr
	}

	return &xray.OutboundFile{}, nil
}

func (s *fakeXrayService) GenerateConfig(_ string, addr string, _, remotePort uint16) (*xray.Config, error) {
	s.lastAddr = addr
	s.lastRemotePort = remotePort
	if s.generateErr != nil {
		return nil, s.generateErr
	}

	return &xray.Config{}, nil
}

func (s *fakeXrayService) ValidateConfig(context.Context, *xray.Config) error {
	return s.validateErr
}

func (s *fakeXrayService) Start(context.Context, *xray.Config) (xray.Instance, error) {
	if s.startErr != nil {
		return nil, s.startErr
	}

	return s.instance, nil
}

func (s *fakeXrayService) CloseShared() error { return nil }

type fakeSpeedTester struct {
	latencyResult  speedtest.LatencyResult
	latencyErr     error
	downloadResult speedtest.SpeedResult
	downloadErr    error
	uploadResult   speedtest.SpeedResult
	uploadErr      error

	opened         bool
	closed         bool
	lastSessionCfg speedtest.SessionConfig
	lastDownload   speedtest.DownloadConfig
	lastUpload     speedtest.UploadConfig
}

func (s *fakeSpeedTester) Open(cfg speedtest.SessionConfig) (speedtest.Session, error) {
	s.opened = true
	s.lastSessionCfg = cfg
	return s, nil
}

func (s *fakeSpeedTester) MeasureLatency(context.Context, speedtest.LatencyConfig) (speedtest.LatencyResult, error) {
	return s.latencyResult, s.latencyErr
}

func (s *fakeSpeedTester) MeasureDownload(_ context.Context, cfg speedtest.DownloadConfig) (speedtest.SpeedResult, error) {
	s.lastDownload = cfg
	return s.downloadResult, s.downloadErr
}

func (s *fakeSpeedTester) MeasureUpload(_ context.Context, cfg speedtest.UploadConfig) (speedtest.SpeedResult, error) {
	s.lastUpload = cfg
	return s.uploadResult, s.uploadErr
}

func (s *fakeSpeedTester) Close() {
	s.closed = true
}

func validConfig() *config.XrayConfig {
	return &config.XrayConfig{
		Timeout:                   config.NewDurationMS(5 * time.Second),
		MinDownloadSpeed:          1000,
		MinUploadSpeed:            500,
		SpeedTestDownloadSize:     512,
		SpeedTestUploadSize:       256,
		WarmUpSkip:                128,
		SpeedTestMinSlopeDuration: config.NewDurationMS(300 * time.Millisecond),
		SpeedTestDownloadTimeout:  config.NewDurationMS(5 * time.Second),
		SpeedTestUploadTimeout:    config.NewDurationMS(5 * time.Second),
		SpeedTestConcurrency:      2,
		ConnectivityTestType:      config.ConnectivityOnly,
	}
}

func testIP() netip.Addr {
	return netip.MustParseAddr("1.2.3.4")
}

func newTestProbe(mode config.ConnectivityTest) (*XrayProbe, *fakePortManager, *fakeXrayService, *fakeSpeedTester) {
	pm := &fakePortManager{port: 1080}
	service := &fakeXrayService{instance: &fakeInstance{}}
	speed := &fakeSpeedTester{
		latencyResult:  speedtest.LatencyResult{RTT: 25 * time.Millisecond},
		downloadResult: speedtest.SpeedResult{Speed: 50 * speedtest.Mbps},
		uploadResult:   speedtest.SpeedResult{Speed: 20 * speedtest.Mbps},
	}

	p := &XrayProbe{
		pm:             pm,
		xray:           service,
		speed:          speed,
		outbound:       "test-outbound",
		latencyTimeout: 5 * time.Second,
		downloadCfg: speedtest.DownloadConfig{
			Size:             512 << 10,
			WarmUpSkip:       128 << 10,
			MinSlopeDuration: 300 * time.Millisecond,
			MinSpeed:         1000,
			Timeout:          5 * time.Second,
		},
		uploadCfg: speedtest.UploadConfig{
			Size:     256 << 10,
			MinSpeed: 500,
			Timeout:  5 * time.Second,
		},
		testMode: mode,
	}

	return p, pm, service, speed
}

// TestNewXrayProbeValidation covers the new xray probe validation scenario.
func TestNewXrayProbeValidation(t *testing.T) {
	service := &fakeXrayService{}

	if _, err := NewXrayProbe(nil, "outbound", &fakePortManager{}, WithXrayService(service)); err == nil {
		t.Fatal("expected an error for a nil config")
	}

	if _, err := NewXrayProbe(validConfig(), "outbound", nil, WithXrayService(service)); err == nil {
		t.Fatal("expected an error for a nil port manager")
	}

	if _, err := NewXrayProbe(validConfig(), "", &fakePortManager{}, WithXrayService(service)); err == nil {
		t.Fatal("expected an error for an empty outbound name")
	}
}

// TestNewXrayProbeRejectsUnknownTemplate covers the new xray probe rejects unknown template scenario.
func TestNewXrayProbeRejectsUnknownTemplate(t *testing.T) {
	service := &fakeXrayService{templateErr: errors.New("not found")}

	_, err := NewXrayProbe(
		validConfig(),
		"missing",
		&fakePortManager{},
		WithXrayService(service),
	)
	if err == nil {
		t.Fatal("expected an error")
	}

	if !errors.Is(err, service.templateErr) {
		t.Fatalf("error = %v, want wrapped template error", err)
	}
}

// TestNewXrayProbeAppliesOptionsAndMapsTransferSettings covers options and
// config mapping for speed thresholds and timeout.
func TestNewXrayProbeAppliesOptionsAndMapsTransferSettings(t *testing.T) {
	cfg := validConfig()
	cfg.Timeout = config.NewDurationMS(10 * time.Second)
	cfg.MinDownloadSpeed = 8000
	cfg.MinUploadSpeed = 4000
	cfg.SpeedTestDownloadSize = 1024
	cfg.SpeedTestUploadSize = 512
	cfg.WarmUpSkip = 128
	cfg.SpeedTestMinSlopeDuration = config.NewDurationMS(500 * time.Millisecond)
	cfg.SpeedTestDownloadTimeout = config.NewDurationMS(7 * time.Second)
	cfg.SpeedTestUploadTimeout = config.NewDurationMS(8 * time.Second)
	cfg.ConnectivityTestType = config.Both
	cfg.DynamicPort = true

	pm := &fakePortManager{}
	service := &fakeXrayService{}
	speed := &fakeSpeedTester{}

	got, err := NewXrayProbe(
		cfg,
		"outbound",
		pm,
		WithXrayService(service),
		WithSpeedTester(speed),
	)
	if err != nil {
		t.Fatal(err)
	}

	p := got.(*XrayProbe)

	if p.xray != XrayService(service) || p.speed != speed {
		t.Fatal("injected dependency was not applied")
	}
	if want := speedtest.BitsPerSec(8000) * speedtest.Kbps; p.downloadCfg.MinSpeed != want {
		t.Fatalf("downloadCfg.MinSpeed = %v, want %v", p.downloadCfg.MinSpeed, want)
	}
	if want := speedtest.BitsPerSec(4000) * speedtest.Kbps; p.uploadCfg.MinSpeed != want {
		t.Fatalf("uploadCfg.MinSpeed = %v, want %v", p.uploadCfg.MinSpeed, want)
	}
	if p.downloadCfg.Size != 1024<<10 {
		t.Fatalf("downloadCfg.Size = %d, want %d", p.downloadCfg.Size, 1024<<10)
	}
	if p.uploadCfg.Size != 512<<10 {
		t.Fatalf("uploadCfg.Size = %d, want %d", p.uploadCfg.Size, 512<<10)
	}
	if p.downloadCfg.WarmUpSkip != 128<<10 {
		t.Fatalf("downloadCfg.WarmUpSkip = %d, want %d", p.downloadCfg.WarmUpSkip, 128<<10)
	}
	if p.downloadCfg.MinSlopeDuration != 500*time.Millisecond {
		t.Fatalf("downloadCfg.MinSlopeDuration = %v, want 500ms", p.downloadCfg.MinSlopeDuration)
	}
	if p.downloadCfg.Timeout != 7*time.Second {
		t.Fatalf("downloadCfg.Timeout = %v, want 7s", p.downloadCfg.Timeout)
	}
	if p.uploadCfg.Timeout != 8*time.Second {
		t.Fatalf("uploadCfg.Timeout = %v, want 8s", p.uploadCfg.Timeout)
	}
	if !p.dynamicPort {
		t.Fatal("dynamicPort = false, want true from config")
	}
}

// TestNewXrayProbeMapsSpeedOptions checks config speed-test concurrency
// reaches the speedtest service options.
func TestNewXrayProbeMapsSpeedOptions(t *testing.T) {
	cfg := validConfig()
	cfg.SpeedTestConcurrency = 4

	var got speedtest.Options
	fake := &fakeSpeedTester{}

	probe, err := NewXrayProbe(
		cfg,
		"outbound",
		&fakePortManager{},
		WithXrayService(&fakeXrayService{}),
		withSpeedFactory(func(o speedtest.Options) speedtest.Service {
			got = o
			return fake
		}),
	)
	if err != nil {
		t.Fatal(err)
	}

	if probe.(*XrayProbe).speed != fake {
		t.Fatal("factory result was not used as the speed service")
	}
	if got.Concurrency != 4 {
		t.Fatalf("Concurrency = %d, want 4", got.Concurrency)
	}
}

// TestInitValidatesTemplate covers the init validates template scenario.
func TestInitValidatesTemplate(t *testing.T) {
	p, pm, _, _ := newTestProbe(config.ConnectivityOnly)

	if err := p.Init(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := pm.released; len(got) != 1 || got[0] != 1080 {
		t.Fatalf("released ports = %v, want [1080]", got)
	}
}

// TestRunReturnsCanceledContextBeforeAllocatingPort covers the run returns canceled context before allocating port scenario.
func TestRunReturnsCanceledContextBeforeAllocatingPort(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	p, pm, _, _ := newTestProbe(config.ConnectivityOnly)

	_, err := p.Run(ctx, entryOf(testIP()))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	if len(pm.released) != 0 {
		t.Fatalf("released ports = %v, want none", pm.released)
	}
}

// TestRunReleasesPortWhenConfigGenerationFails covers the run releases port when config generation fails scenario.
func TestRunReleasesPortWhenConfigGenerationFails(t *testing.T) {
	p, pm, service, _ := newTestProbe(config.ConnectivityOnly)
	service.generateErr = errors.New("generation failed")

	_, err := p.Run(context.Background(), entryOf(testIP()))
	if err == nil {
		t.Fatal("expected an error")
	}

	if got := pm.released; len(got) != 1 || got[0] != 1080 {
		t.Fatalf("released ports = %v, want [1080]", got)
	}
}

// TestRunReleasesPortWhenStartFails covers the run releases port when start fails scenario.
func TestRunReleasesPortWhenStartFails(t *testing.T) {
	p, pm, service, _ := newTestProbe(config.ConnectivityOnly)
	service.startErr = errors.New("start failed")

	_, err := p.Run(context.Background(), entryOf(testIP()))
	if err == nil {
		t.Fatal("expected an error")
	}

	if got := pm.released; len(got) != 1 || got[0] != 1080 {
		t.Fatalf("released ports = %v, want [1080]", got)
	}
}

// TestInitFailsOnValidationError covers the init fails on validation error scenario.
func TestInitFailsOnValidationError(t *testing.T) {
	p, pm, service, _ := newTestProbe(config.ConnectivityOnly)
	service.validateErr = errors.New("invalid config")

	err := p.Init(context.Background())
	if err == nil {
		t.Fatal("expected an error")
	}

	if got := pm.released; len(got) != 1 || got[0] != 1080 {
		t.Fatalf("released ports = %v, want [1080]", got)
	}
}

// TestRunClosesInstanceAfterWaitOpenFailure covers the run closes instance after wait open failure scenario.
func TestRunClosesInstanceAfterWaitOpenFailure(t *testing.T) {
	p, pm, service, _ := newTestProbe(config.ConnectivityOnly)
	pm.waitOpenErr = errors.New("proxy did not open")

	_, err := p.Run(context.Background(), entryOf(testIP()))
	if err == nil {
		t.Fatal("expected an error")
	}

	if !service.instance.closed {
		t.Fatal("instance was not closed")
	}

	if got := pm.released; len(got) != 1 || got[0] != 1080 {
		t.Fatalf("released ports = %v, want [1080]", got)
	}
}

// TestRunConnectivityOnly covers the run connectivity only scenario.
func TestRunConnectivityOnly(t *testing.T) {
	p, pm, service, speed := newTestProbe(config.ConnectivityOnly)

	result, err := p.Run(context.Background(), entryOf(testIP()))
	if err != nil {
		t.Fatal(err)
	}

	got, ok := result.(XrayResult)
	if !ok {
		t.Fatalf("result type = %T, want XrayResult", result)
	}

	if got.Target.Addr() != testIP() || got.Latency != 25*time.Millisecond {
		t.Fatalf("unexpected result: %#v", got)
	}

	if !service.instance.closed {
		t.Fatal("instance was not closed")
	}

	if !speed.opened || !speed.closed {
		t.Fatalf("speed session opened=%v closed=%v, want true/true", speed.opened, speed.closed)
	}
	if speed.lastSessionCfg.ProxyPort != 1080 {
		t.Fatalf("session ProxyPort = %d, want 1080", speed.lastSessionCfg.ProxyPort)
	}

	if len(pm.released) != 1 {
		t.Fatal("port was not released")
	}
}

// TestRunBoth covers the run both scenario.
func TestRunBoth(t *testing.T) {
	p, _, _, speed := newTestProbe(config.Both)

	result, err := p.Run(context.Background(), entryOf(testIP()))
	if err != nil {
		t.Fatal(err)
	}

	got := result.(XrayResult)

	if got.Download != 50*speedtest.Mbps {
		t.Fatalf("download = %s, want 50 Mbps", got.Download)
	}

	if got.Upload != 20*speedtest.Mbps {
		t.Fatalf("upload = %s, want 20 Mbps", got.Upload)
	}

	if speed.lastDownload.MinSpeed != 1000 || speed.lastDownload.Timeout != 5*time.Second {
		t.Fatalf("download cfg = %+v, want MinSpeed=1000 Timeout=5s", speed.lastDownload)
	}
	if speed.lastDownload.Size != 512<<10 {
		t.Fatalf("download Size = %d, want %d", speed.lastDownload.Size, 512<<10)
	}
	if speed.lastUpload.MinSpeed != 500 || speed.lastUpload.Timeout != 5*time.Second {
		t.Fatalf("upload cfg = %+v, want MinSpeed=500 Timeout=5s", speed.lastUpload)
	}
	if speed.lastUpload.Size != 256<<10 {
		t.Fatalf("upload Size = %d, want %d", speed.lastUpload.Size, 256<<10)
	}
}

// TestRunReturnsSpeedTestError covers the run returns speed test error scenario.
func TestRunReturnsSpeedTestError(t *testing.T) {
	p, _, _, speed := newTestProbe(config.DownloadSpeedOnly)
	speed.downloadErr = errors.New("speed below minimum")

	_, err := p.Run(context.Background(), entryOf(testIP()))
	if err == nil {
		t.Fatal("expected an error")
	}

	if !errors.Is(err, speed.downloadErr) {
		t.Fatalf("error = %v, want wrapped download error", err)
	}
}

// TestXrayProbeKinds checks Xray accepts addresses and domains.
func TestXrayProbeKinds(t *testing.T) {
	t.Parallel()

	var _ probe.Probe = (*XrayProbe)(nil)

	if got, want := (&XrayProbe{}).Kinds(), probe.AcceptIP|probe.AcceptDomain; got != want {
		t.Fatalf("Kinds() = %v, want %v", got, want)
	}
}

// TestRunPassesHostAndTargetPort checks that with DynamicPort enabled a
// non-zero target port overrides the template's remote port.
func TestRunPassesHostAndTargetPort(t *testing.T) {
	p, _, service, _ := newTestProbe(config.ConnectivityOnly)
	p.dynamicPort = true

	tgt := target.NewIPTarget(testIP(), 8443, "")
	if _, err := p.Run(context.Background(), tgt); err != nil {
		t.Fatal(err)
	}

	if service.lastAddr != testIP().String() {
		t.Fatalf("GenerateConfig addr = %q, want %q", service.lastAddr, testIP().String())
	}
	if service.lastRemotePort != 8443 {
		t.Fatalf("GenerateConfig remotePort = %d, want 8443", service.lastRemotePort)
	}
}

// TestRunDynamicPortDisabledKeepsTemplatePort checks that without DynamicPort
// the target port is ignored and the template's port (0 override) is kept.
func TestRunDynamicPortDisabledKeepsTemplatePort(t *testing.T) {
	p, _, service, _ := newTestProbe(config.ConnectivityOnly)

	tgt := target.NewIPTarget(testIP(), 8443, "")
	if _, err := p.Run(context.Background(), tgt); err != nil {
		t.Fatal(err)
	}

	if service.lastRemotePort != 0 {
		t.Fatalf("GenerateConfig remotePort = %d, want 0", service.lastRemotePort)
	}
}

// TestRunDomainTarget checks a domain target passes its name as the host and
// leaves the template port alone when the target has no port.
func TestRunDomainTarget(t *testing.T) {
	p, _, service, _ := newTestProbe(config.ConnectivityOnly)

	tgt := target.NewDomainTarget("example.com", 0, "")
	if _, err := p.Run(context.Background(), tgt); err != nil {
		t.Fatal(err)
	}

	if service.lastAddr != "example.com" {
		t.Fatalf("GenerateConfig addr = %q, want example.com", service.lastAddr)
	}
	if service.lastRemotePort != 0 {
		t.Fatalf("GenerateConfig remotePort = %d, want 0", service.lastRemotePort)
	}
}

// TestClose covers the close scenario.
func TestClose(t *testing.T) {
	if err := (&XrayProbe{}).Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}
