package vaydnsprobe

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/socks"
	"github.com/MohsenBg/bgscan/internal/core/speedtest"
	"github.com/MohsenBg/bgscan/internal/core/ssh"
)

type mockVayDNSService struct {
	newTunnelFn func(dns.VayDNSConfig, string) (net.Conn, error)
}

// EditConfig implements [dns.VayDNSService].
func (m *mockVayDNSService) EditConfig(config dns.VayDNSConfig, originalName string) error {
	return nil
}

// ValidateAllConfigs implements [dns.VayDNSService].
func (m *mockVayDNSService) ValidateAllConfigs() ([]dns.ConfigValidationResult, error) {
	return nil, nil
}

func (m *mockVayDNSService) SaveConfig(dns.VayDNSConfig, string) error { return nil }
func (m *mockVayDNSService) LoadConfig(string) (dns.VayDNSConfig, error) {
	return dns.VayDNSConfig{}, nil
}
func (m *mockVayDNSService) GetAllConfigFiles() ([]dns.VayDNSConfigFile, error) { return nil, nil }
func (m *mockVayDNSService) NewTunnel(ctx context.Context, cfg dns.VayDNSConfig, resolverAddr string) (net.Conn, error) {
	return m.newTunnelFn(cfg, resolverAddr)
}

func (f *mockVayDNSService) RenameConfig(oldName, newName string) error {
	return nil
}

type mockSocksService struct {
	connectFn func(ctx context.Context, conn net.Conn, target string, cfg socks.Config) (net.Conn, error)
}

func (m *mockSocksService) Connect(ctx context.Context, conn net.Conn, target string, cfg socks.Config) (net.Conn, error) {
	return m.connectFn(ctx, conn, target, cfg)
}

type mockSpeedtestService struct {
	measureFn  func(ctx context.Context, cfg speedtest.LatencyConfig) (speedtest.LatencyResult, error)
	sessionCfg speedtest.SessionConfig
}

func (m *mockSpeedtestService) Open(cfg speedtest.SessionConfig) (speedtest.Session, error) {
	m.sessionCfg = cfg
	return m, nil
}

func (m *mockSpeedtestService) MeasureDownload(context.Context, speedtest.DownloadConfig) (speedtest.SpeedResult, error) {
	return speedtest.SpeedResult{}, nil
}

func (m *mockSpeedtestService) MeasureUpload(context.Context, speedtest.UploadConfig) (speedtest.SpeedResult, error) {
	return speedtest.SpeedResult{}, nil
}

func (m *mockSpeedtestService) MeasureLatency(ctx context.Context, cfg speedtest.LatencyConfig) (speedtest.LatencyResult, error) {
	return m.measureFn(ctx, cfg)
}

func (m *mockSpeedtestService) Close() {}

// ---- helpers -----------------------------------------------------------

func validConfig(t *testing.T) dns.VayDNSConfig {
	t.Helper()

	cfg := dns.DefaultVayDNSConfig()
	cfg.Domain = "tunnel.example.com"
	cfg.PubKey = "cd6d78e954f48f62cb74cdcf8a2459d3d39786a7e11fc4f74c04bca86371f748"
	cfg.ProxyPort = 1080
	cfg.AuthMethod = dns.AuthPassword
	cfg.Username = "user"
	cfg.Password = "pass"

	if errs := cfg.Validate(); len(errs) != 0 {
		t.Fatalf("test config is invalid: %v", errs)
	}

	return cfg
}

// netPipeConn returns one end of an in-memory net.Conn pair; the caller
// is responsible for closing both ends if needed.
func netPipeConn() net.Conn {
	client, _ := net.Pipe()
	return client
}

// ---- tests -----------------------------------------------------------

// TestNewVayDNSProbe_InvalidConfig covers the new vay dnsprobe invalid config scenario.
func TestNewVayDNSProbe_InvalidConfig(t *testing.T) {
	_, err := NewVayDNSProbe(dns.VayDNSConfig{}, time.Second)
	if err == nil {
		t.Fatal("expected error for invalid config, got nil")
	}
}

// TestNewVayDNSProbe_DefaultsServicesWhenNotProvided covers the new vay dnsprobe defaults services when not provided scenario.
func TestNewVayDNSProbe_DefaultsServicesWhenNotProvided(t *testing.T) {
	p, err := NewVayDNSProbe(validConfig(t), time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	probe, ok := p.(*VayDNSProbe)
	if !ok {
		t.Fatalf("expected *VayDNSProbe, got %T", p)
	}

	if probe.vaydnsService == nil {
		t.Error("expected default vaydnsService to be set")
	}
	if probe.sshService == nil {
		t.Error("expected default sshService to be set")
	}
	if probe.socksService == nil {
		t.Error("expected default socksService to be set")
	}
	if probe.speedtestService == nil {
		t.Error("expected default speedtestService to be set")
	}
}

// TestRun_ContextAlreadyCanceled covers the run context already canceled scenario.
func TestRun_ContextAlreadyCanceled(t *testing.T) {
	cfg := validConfig(t)
	cfg.ProxyType = dns.ResolverProxySOCKS

	p, err := NewVayDNSProbe(cfg, time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = p.Run(ctx, mustEntry(t, "2.2.2.2"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

// TestRun_TunnelCreationFails covers the run tunnel creation fails scenario.
func TestRun_TunnelCreationFails(t *testing.T) {
	cfg := validConfig(t)
	cfg.ProxyType = dns.ResolverProxySOCKS

	wantErr := errors.New("boom")
	p, err := NewVayDNSProbe(
		cfg, time.Second,
		WithVayDNSService(&mockVayDNSService{
			newTunnelFn: func(dns.VayDNSConfig, string) (net.Conn, error) {
				return nil, wantErr
			},
		}),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = p.Run(context.Background(), mustEntry(t, "2.2.2.2"))
	if err == nil || !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
}

// TestRun_UnsupportedProxyType covers the run unsupported proxy type scenario.
func TestRun_UnsupportedProxyType(t *testing.T) {
	cfg := validConfig(t)
	cfg.ProxyType = dns.ResolverProxyType("")

	tunnel := netPipeConn()
	defer func() {
		_ = tunnel.Close()
	}()

	p, err := NewVayDNSProbe(
		cfg, time.Second,
		WithVayDNSService(&mockVayDNSService{
			newTunnelFn: func(dns.VayDNSConfig, string) (net.Conn, error) {
				return tunnel, nil
			},
		}),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = p.Run(context.Background(), mustEntry(t, "2.2.2.2"))
	if err == nil {
		t.Fatal("expected error for unsupported proxy type, got nil")
	}
}

// TestRun_SOCKS_Success covers the run socks success scenario.
func TestRun_SOCKS_Success(t *testing.T) {
	cfg := validConfig(t)
	cfg.ProxyType = dns.ResolverProxySOCKS
	cfg.AuthMethod = dns.AuthPassword

	tunnelClosed := false
	tunnel := netPipeConn()

	wantLatency := 42 * time.Millisecond
	entry := mustEntry(t, "2.2.2.2")
	targetIP := entry.Addr()

	var gotResolverAddr string

	speedSvc := &mockSpeedtestService{}
	speedSvc.measureFn = func(ctx context.Context, cfg speedtest.LatencyConfig) (speedtest.LatencyResult, error) {
		if speedSvc.sessionCfg.DialContext == nil {
			t.Error("expected DialContext to be set")
		}
		return speedtest.LatencyResult{RTT: wantLatency}, nil
	}

	p, err := NewVayDNSProbe(
		cfg, time.Second,
		WithVayDNSService(&mockVayDNSService{
			newTunnelFn: func(c dns.VayDNSConfig, r string) (net.Conn, error) {
				gotResolverAddr = r
				return &closeTrackingConn{Conn: tunnel, closed: &tunnelClosed}, nil
			},
		}),
		WithSocksService(&mockSocksService{
			connectFn: func(ctx context.Context, conn net.Conn, target string, cfg socks.Config) (net.Conn, error) {
				return conn, nil
			},
		}),
		WithSpeedtestService(speedSvc),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	res, err := p.Run(context.Background(), entry)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, ok := res.(VayDNSResult)
	if !ok {
		t.Fatalf("expected VayDNSResult, got %T", res)
	}
	if got.Target.Addr() != targetIP {
		t.Errorf("IP = %v, want %v", got.Target.Addr(), targetIP)
	}
	if got.Latency != wantLatency {
		t.Errorf("Latency = %v, want %v", got.Latency, wantLatency)
	}
	if !tunnelClosed {
		t.Error("expected tunnel to be closed after Run")
	}

	// The scanned target must be passed as the DNS resolver address.
	if gotResolverAddr != entry.HostName() {
		t.Errorf(
			"resolverAddr = %s, want %s",
			gotResolverAddr,
			entry.HostName(),
		)
	}
}

// TestRun_SOCKS_KeyAuthRejected covers the run socks key auth rejected scenario.
func TestRun_SOCKS_KeyAuthRejected(t *testing.T) {
	cfg := validConfig(t)
	cfg.ProxyType = dns.ResolverProxySOCKS
	cfg.AuthMethod = dns.AuthKey

	tunnel := netPipeConn()
	defer func() {
		_ = tunnel.Close()
	}()

	_, err := NewVayDNSProbe(
		cfg, time.Second,
		WithVayDNSService(&mockVayDNSService{
			newTunnelFn: func(dns.VayDNSConfig, string) (net.Conn, error) {
				return tunnel, nil
			},
		}),
	)
	if err == nil {
		t.Fatal("expected error for SOCKS + key auth from constructor")
	}
}

// TestRun_SSH_NoAuthRejected covers the run ssh no auth rejected scenario.
func TestRun_SSH_NoAuthRejected(t *testing.T) {
	cfg := validConfig(t)
	cfg.ProxyType = dns.ResolverProxySSH
	cfg.AuthMethod = dns.AuthNone

	tunnel := netPipeConn()
	defer func() {
		_ = tunnel.Close()
	}()

	_, err := NewVayDNSProbe(
		cfg, time.Second,
		WithVayDNSService(&mockVayDNSService{
			newTunnelFn: func(dns.VayDNSConfig, string) (net.Conn, error) {
				return tunnel, nil
			},
		}),
	)
	if err == nil {
		t.Fatal("expected error for SSH + no auth from constructor")
	}
}

// TestRun_MeasureLatencyFails covers the run measure latency fails scenario.
func TestRun_MeasureLatencyFails(t *testing.T) {
	cfg := validConfig(t)
	cfg.ProxyType = dns.ResolverProxySOCKS

	tunnel := netPipeConn()
	defer func() {
		_ = tunnel.Close()
	}()

	wantErr := errors.New("timeout")

	p, err := NewVayDNSProbe(
		cfg, time.Second,
		WithVayDNSService(&mockVayDNSService{
			newTunnelFn: func(dns.VayDNSConfig, string) (net.Conn, error) {
				return tunnel, nil
			},
		}),
		WithSocksService(&mockSocksService{
			connectFn: func(ctx context.Context, conn net.Conn, target string, cfg socks.Config) (net.Conn, error) {
				return conn, nil
			},
		}),
		WithSpeedtestService(&mockSpeedtestService{
			measureFn: func(ctx context.Context, cfg speedtest.LatencyConfig) (speedtest.LatencyResult, error) {
				return speedtest.LatencyResult{}, wantErr
			},
		}),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = p.Run(context.Background(), mustEntry(t, "2.2.2.2"))
	if err == nil || !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
}

// TestClose_NoOp covers the close no op scenario.
func TestClose_NoOp(t *testing.T) {
	p, err := NewVayDNSProbe(validConfig(t), time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := p.Close(); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

// closeTrackingConn wraps a net.Conn and records whether Close was called,
// so tests can assert the probe cleans up its tunnel.
type closeTrackingConn struct {
	net.Conn
	closed *bool
}

func (c *closeTrackingConn) Close() error {
	*c.closed = true
	return c.Conn.Close()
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
	p := &VayDNSProbe{
		cfg: dns.VayDNSConfig{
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

	tunnel, peer := net.Pipe()
	defer func() { _ = tunnel.Close() }()
	defer func() { _ = peer.Close() }()

	if _, err := p.dialSSH(context.Background(), tunnel); err == nil {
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
