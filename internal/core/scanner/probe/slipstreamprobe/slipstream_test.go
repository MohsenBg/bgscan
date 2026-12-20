package slipstreamprobe

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	ffislipstream "github.com/MohsenBg/bgscan/internal/core/ffi/slipstream"
	"github.com/MohsenBg/bgscan/internal/core/socks"
	"github.com/MohsenBg/bgscan/internal/core/speedtest"
	"github.com/MohsenBg/bgscan/internal/core/ssh"
)

type fakePortManager struct {
	port        uint16
	getErr      error
	released    []uint16
	waitOpenErr error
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

// fakeClient implements ffislipstream.Client for testing.
type fakeClient struct {
	stopCalled bool
	stopErr    error
	running    bool
}

func (f *fakeClient) Running() bool { return f.running }
func (f *fakeClient) Stop() error {
	f.stopCalled = true
	return f.stopErr
}

var _ ffislipstream.Client = (*fakeClient)(nil)

// fakeSlipstreamService implements dns.SlipstreamService for testing
type fakeSlipstreamService struct {
	client        ffislipstream.Client
	runErr        error
	runCalled     bool
	runConfig     dns.SlipstreamConfig
	runResolverIP netip.Addr
	runListenPort uint16
	runKeepAlive  uint16
}

// EditConfig implements [dns.SlipstreamService].
func (s *fakeSlipstreamService) EditConfig(config dns.SlipstreamConfig, originalName string) error {
	return nil
}

func (s *fakeSlipstreamService) ValidateAllConfigs() ([]dns.ConfigValidationResult, error) {
	return nil, nil
}

func (s *fakeSlipstreamService) SaveConfig(config dns.SlipstreamConfig, name string) error {
	return nil
}

func (s *fakeSlipstreamService) LoadConfig(name string) (dns.SlipstreamConfig, error) {
	return dns.SlipstreamConfig{}, nil
}

func (s *fakeSlipstreamService) GetAllConfigFiles() ([]dns.SlipstreamConfigFile, error) {
	return []dns.SlipstreamConfigFile{}, nil
}

func (s *fakeSlipstreamService) RenameConfig(oldName, newName string) error {
	return nil
}

func (s *fakeSlipstreamService) RunTunnel(ctx context.Context, config dns.SlipstreamConfig, resolverIP netip.Addr, listenPort uint16, keepAlive uint16) (ffislipstream.Client, error) {
	s.runCalled = true
	s.runConfig = config
	s.runResolverIP = resolverIP
	s.runListenPort = listenPort
	s.runKeepAlive = keepAlive
	return s.client, s.runErr
}

// fakeSocksService implements socks.Service for testing
type fakeSocksService struct {
	connectErr    error
	connectCalled bool
	connectConn   net.Conn
	connectTarget string
	connectConfig socks.Config
}

func (s *fakeSocksService) Connect(ctx context.Context, conn net.Conn, target string, config socks.Config) (net.Conn, error) {
	s.connectCalled = true
	s.connectConn = conn
	s.connectTarget = target
	s.connectConfig = config
	return conn, s.connectErr
}

// fakeSpeedtestService implements speedtest.Service for testing
type fakeSpeedtestService struct {
	latencyErr    error
	latencyCalled bool
	latencyRTT    time.Duration
}

func (s *fakeSpeedtestService) Open(speedtest.SessionConfig) (speedtest.Session, error) {
	return s, nil
}

func (s *fakeSpeedtestService) MeasureLatency(ctx context.Context, cfg speedtest.LatencyConfig) (speedtest.LatencyResult, error) {
	s.latencyCalled = true
	if s.latencyErr != nil {
		return speedtest.LatencyResult{}, s.latencyErr
	}
	return speedtest.LatencyResult{RTT: s.latencyRTT, MaxLatency: cfg.MaxLatency}, nil
}

func (s *fakeSpeedtestService) MeasureDownload(context.Context, speedtest.DownloadConfig) (speedtest.SpeedResult, error) {
	return speedtest.SpeedResult{}, nil
}

func (s *fakeSpeedtestService) MeasureUpload(context.Context, speedtest.UploadConfig) (speedtest.SpeedResult, error) {
	return speedtest.SpeedResult{}, nil
}

func (s *fakeSpeedtestService) Close() {}

func validConfig() dns.SlipstreamConfig {
	return dns.SlipstreamConfig{
		Domain:            "tunnel.example.com",
		ResolverPort:      53,
		CertPath:          "/certs/ca.pem",
		DNSResolution:     dns.DNSResolutionRecursive,
		CongestionControl: dns.CongestionControlBBR,
		GSO:               false,
		KeepAliveInterval: 10,
		ProxyType:         dns.ResolverProxySOCKS,
		ProxyPort:         1080,
		AuthMethod:        dns.AuthPassword,
		Username:          "user",
		Password:          "pass",
	}
}

func testIP() netip.Addr {
	return netip.MustParseAddr("1.2.3.4")
}

func newTestProbe(t *testing.T, config dns.SlipstreamConfig, pm *fakePortManager,
	slipstreamSvc *fakeSlipstreamService, socksSvc *fakeSocksService, speedtestSvc *fakeSpeedtestService,
) *SlipstreamProbe {
	t.Helper()

	got, err := NewSlipstreamProbe(
		config,
		time.Second*5,
		pm,
		WithSlipstreamService(slipstreamSvc),
		WithSocksService(socksSvc),
		WithSpeedtestService(speedtestSvc),
	)
	if err != nil {
		t.Fatal(err)
	}

	p, ok := got.(*SlipstreamProbe)
	if !ok {
		t.Fatalf("NewSlipstreamProbe returned %T, want *SlipstreamProbe", got)
	}

	return p
}

// TestNewSlipstreamProbeValidation checks new slipstream probe validation.
func TestNewSlipstreamProbeValidation(t *testing.T) {
	slipstreamSvc := &fakeSlipstreamService{}
	socksSvc := &fakeSocksService{}
	speedtestSvc := &fakeSpeedtestService{}

	if _, err := NewSlipstreamProbe(validConfig(), time.Second*5, nil, WithSlipstreamService(slipstreamSvc), WithSocksService(socksSvc), WithSpeedtestService(speedtestSvc)); err == nil {
		t.Fatal("expected an error for a nil port manager")
	}

	config := validConfig()
	config.Domain = ""

	if _, err := NewSlipstreamProbe(config, time.Second*5, &fakePortManager{}, WithSlipstreamService(slipstreamSvc), WithSocksService(socksSvc), WithSpeedtestService(speedtestSvc)); err == nil {
		t.Fatal("expected an error for an empty domain")
	}
}

// TestNewSlipstreamProbeAppliesDefaultTimeoutAndOptions checks new slipstream probe applies
// default timeout and options.
func TestNewSlipstreamProbeAppliesDefaultTimeoutAndOptions(t *testing.T) {
	config := validConfig()

	pm := &fakePortManager{}
	slipstreamSvc := &fakeSlipstreamService{}
	socksSvc := &fakeSocksService{}
	speedtestSvc := &fakeSpeedtestService{}

	got, err := NewSlipstreamProbe(
		config,
		time.Second*5,
		pm,
		WithSlipstreamService(slipstreamSvc),
		WithSocksService(socksSvc),
		WithSpeedtestService(speedtestSvc),
	)
	if err != nil {
		t.Fatal(err)
	}

	p := got.(*SlipstreamProbe)

	if p.config.Domain != config.Domain {
		t.Fatalf("domain not set correctly")
	}

	if p.slipstreamSvc != slipstreamSvc {
		t.Fatal("slipstream service option was not applied")
	}

	if p.socksService != socksSvc {
		t.Fatal("socks service option was not applied")
	}

	if p.speedtestSvc != speedtestSvc {
		t.Fatal("speedtest service option was not applied")
	}
}

// TestInitReturnsNil checks init returns nil.
func TestInitReturnsNil(t *testing.T) {
	p := newTestProbe(t, validConfig(), &fakePortManager{},
		&fakeSlipstreamService{}, &fakeSocksService{}, &fakeSpeedtestService{})

	if err := p.Init(context.Background()); err != nil {
		t.Fatalf("Init() error = %v, want nil", err)
	}
}

// TestRunReturnsCanceledContextBeforeAllocatingPort checks run returns canceled context before
// allocating port.
func TestRunReturnsCanceledContextBeforeAllocatingPort(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	pm := &fakePortManager{port: 4000}
	p := newTestProbe(t, validConfig(), pm,
		&fakeSlipstreamService{}, &fakeSocksService{}, &fakeSpeedtestService{})

	_, err := p.Run(ctx, entryOf(testIP()))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	if len(pm.released) != 0 {
		t.Fatalf("released ports = %v, want none", pm.released)
	}
}

// TestRunReleasesPortWhenAllocationFails checks run releases port when allocation fails.
func TestRunReleasesPortWhenAllocationFails(t *testing.T) {
	pm := &fakePortManager{getErr: errors.New("no ports available")}
	p := newTestProbe(t, validConfig(), pm,
		&fakeSlipstreamService{}, &fakeSocksService{}, &fakeSpeedtestService{})

	_, err := p.Run(context.Background(), entryOf(testIP()))
	if err == nil {
		t.Fatal("expected an allocation error")
	}

	if len(pm.released) != 0 {
		t.Fatalf("released ports = %v, want none", pm.released)
	}
}

// TestRunReleasesPortWhenTunnelFails checks run releases port when tunnel fails.
func TestRunReleasesPortWhenTunnelFails(t *testing.T) {
	client := &fakeClient{}
	pm := &fakePortManager{port: 5000}
	slipstreamSvc := &fakeSlipstreamService{client: client, runErr: errors.New("start failed")}
	p := newTestProbe(t, validConfig(), pm, slipstreamSvc, &fakeSocksService{}, &fakeSpeedtestService{})

	_, err := p.Run(context.Background(), entryOf(testIP()))
	if err == nil {
		t.Fatal("expected a tunnel error")
	}

	if client.stopCalled {
		t.Fatal("Stop should not be called when the tunnel never started")
	}

	if got := pm.released; len(got) != 1 || got[0] != 5000 {
		t.Fatalf("released ports = %v, want [5000]", got)
	}
}

// TestRunStopsTunnelWhenWaitOpenFails checks run stops tunnel when wait open fails.
func TestRunStopsTunnelWhenWaitOpenFails(t *testing.T) {
	client := &fakeClient{}
	pm := &fakePortManager{port: 6000, waitOpenErr: errors.New("proxy never opened")}
	slipstreamSvc := &fakeSlipstreamService{client: client}
	p := newTestProbe(t, validConfig(), pm, slipstreamSvc, &fakeSocksService{}, &fakeSpeedtestService{})

	_, err := p.Run(context.Background(), entryOf(testIP()))
	if err == nil {
		t.Fatal("expected a wait-open error")
	}

	if !client.stopCalled {
		t.Fatal("Stop was not called after wait-open failure")
	}

	if got := pm.released; len(got) != 1 || got[0] != 6000 {
		t.Fatalf("released ports = %v, want [6000]", got)
	}
}

// TestRunReturnsContextErrorWhenMeasureLatencyCancelsContext checks run returns context error when
// measure latency cancels context.
func TestRunReturnsContextErrorWhenMeasureLatencyCancelsContext(t *testing.T) {
	ctx := t.Context()

	client := &fakeClient{}
	slipstreamSvc := &fakeSlipstreamService{client: client}
	socksSvc := &fakeSocksService{}
	speedtestSvc := &fakeSpeedtestService{
		latencyErr: context.Canceled,
	}

	p := newTestProbe(t, validConfig(), &fakePortManager{port: 8000}, slipstreamSvc, socksSvc, speedtestSvc)

	_, err := p.Run(ctx, entryOf(testIP()))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	if !client.stopCalled {
		t.Fatal("Stop was not called after latency error")
	}
}

// TestRunSuccess checks run success.
func TestRunSuccess(t *testing.T) {
	client := &fakeClient{}
	pm := &fakePortManager{port: 9000}
	slipstreamSvc := &fakeSlipstreamService{client: client}
	socksSvc := &fakeSocksService{}
	speedtestSvc := &fakeSpeedtestService{latencyRTT: 50 * time.Millisecond}

	p := newTestProbe(t, validConfig(), pm, slipstreamSvc, socksSvc, speedtestSvc)

	result, err := p.Run(context.Background(), entryOf(testIP()))
	if err != nil {
		t.Fatal(err)
	}

	got, ok := result.(SlipstreamResult)
	if !ok {
		t.Fatalf("result type = %T, want SlipstreamResult", result)
	}

	if got.Target.Addr() != testIP() || got.Target.Port() != validConfig().ResolverPort {
		t.Fatalf("unexpected result: %#v", got)
	}

	if got.Latency != 50*time.Millisecond {
		t.Fatalf("latency = %s, want 50ms", got.Latency)
	}

	if !slipstreamSvc.runCalled || slipstreamSvc.runResolverIP != testIP() || slipstreamSvc.runListenPort != 9000 {
		t.Fatalf("RunTunnel call = (%q, %d), want (1.2.3.4, 9000)", slipstreamSvc.runResolverIP, slipstreamSvc.runListenPort)
	}

	// The probe derives keepalive from its timeout (5s in tests).
	if slipstreamSvc.runKeepAlive != 5 {
		t.Fatalf("RunTunnel keepalive = %d, want 5 (probe timeout)", slipstreamSvc.runKeepAlive)
	}

	if !speedtestSvc.latencyCalled {
		t.Fatal("MeasureLatency was not called")
	}

	if !client.stopCalled {
		t.Fatal("Stop was not called")
	}

	if got := pm.released; len(got) != 1 || got[0] != 9000 {
		t.Fatalf("released ports = %v, want [9000]", got)
	}
}

// TestClose checks close.
func TestClose(t *testing.T) {
	if err := (&SlipstreamProbe{}).Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

type fakeSSHService struct {
	called    bool
	gotConfig ssh.SSHConfig
}

func (f *fakeSSHService) Connect(
	_ context.Context,
	_ net.Conn,
	_ string,
	config ssh.SSHConfig,
) (*ssh.Client, error) {
	f.called = true
	f.gotConfig = config
	return nil, errors.New("stop after capture")
}

func (f *fakeSSHService) SSHDialContext(*ssh.Client) func(context.Context, string, string) (net.Conn, error) {
	return nil
}

// TestDialSSH_KeyAuthPreservesUser is the regression test for the key-auth
// branch dropping the configured SSH username.
func TestDialSSH_KeyAuthPreservesUser(t *testing.T) {
	service := &fakeSSHService{}
	p := &SlipstreamProbe{
		config: dns.SlipstreamConfig{
			Domain:         "tunnel.example.com",
			ProxyPort:      2222,
			AuthMethod:     dns.AuthKey,
			Username:       "alice",
			PrivateKey:     "private-key",
			KnownHostsFile: "/tmp/known_hosts",
		},
		sshService: service,
		timeout:    7 * time.Second,
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = listener.Close() }()

	dial, err := p.dialSSH(listener.Addr().String())
	if err != nil {
		t.Fatalf("dialSSH: %v", err)
	}

	if _, err := dial(context.Background(), "tcp", "example.com:443"); err == nil {
		t.Fatal("expected the fake SSH service error")
	}

	if !service.called {
		t.Fatal("SSH service was not called")
	}

	if got := service.gotConfig.User; got != "alice" {
		t.Errorf("User = %q, want %q", got, "alice")
	}

	if got := service.gotConfig.PrivateKey; got != "private-key" {
		t.Errorf("PrivateKey = %q, want %q", got, "private-key")
	}

	if got := service.gotConfig.KnownHostsFile; got != "/tmp/known_hosts" {
		t.Errorf("KnownHostsFile = %q, want %q", got, "/tmp/known_hosts")
	}
}
