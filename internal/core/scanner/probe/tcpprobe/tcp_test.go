package tcpprobe

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/netutil"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// mustParseAddr parses an IP address string, failing the test if invalid.
func mustParseAddr(t *testing.T, s string) netip.Addr {
	t.Helper()

	ip, err := netip.ParseAddr(s)
	if err != nil {
		t.Fatalf("ParseAddr(%q) error = %v", s, err)
	}

	return ip
}

// startTCPListener binds a TCP listener to a random available port on localhost.
func startTCPListener(t *testing.T) (net.Listener, uint16) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}

	port := uint16(ln.Addr().(*net.TCPAddr).Port)
	return ln, port
}

// getUnusedTCPPort finds and returns an available TCP port by briefly binding and closing a listener.
func getUnusedTCPPort(t *testing.T) uint16 {
	t.Helper()

	ln, port := startTCPListener(t)
	_ = ln.Close()
	return port
}

// acceptLoop continuously accepts and immediately closes incoming connections to keep the port open during tests.
func acceptLoop(t *testing.T, ln net.Listener, stop <-chan struct{}) {
	t.Helper()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				select {
				case <-stop:
					return
				default:
				}
				return
			}
			_ = conn.Close()
		}
	}()
}

// TestNewTCPProbeDefaultsAndOptions checks the constructor applies options.
func TestNewTCPProbeDefaultsAndOptions(t *testing.T) {
	t.Parallel()

	p := NewTCPProbe(nil, WithPort(443), WithTimeout(2*time.Second), WithTries(3))

	tcp, ok := p.(*TCPProbe)
	if !ok {
		t.Fatalf("NewTCPProbe() type = %T, want *TCPProbe", p)
	}

	if tcp.defaultPort != 443 {
		t.Fatalf("defaultPort = %d, want %d", tcp.defaultPort, 443)
	}
	if tcp.dialer.Timeout != 2*time.Second {
		t.Fatalf("dialer.Timeout = %v, want %v", tcp.dialer.Timeout, 2*time.Second)
	}
	if tcp.tries != 3 {
		t.Fatalf("tries = %d, want %d", tcp.tries, 3)
	}
}

// TestNewTCPProbeDefaults checks the built-in defaults and that WithPort(0)
// keeps the default port.
func TestNewTCPProbeDefaults(t *testing.T) {
	t.Parallel()

	for _, p := range []probe.Probe{NewTCPProbe(nil), NewTCPProbe(nil, WithPort(0))} {
		tcp, ok := p.(*TCPProbe)
		if !ok {
			t.Fatalf("NewTCPProbe() type = %T, want *TCPProbe", p)
		}
		if tcp.defaultPort != 80 {
			t.Fatalf("defaultPort = %d, want 80", tcp.defaultPort)
		}
		if tcp.tries != 1 {
			t.Fatalf("tries = %d, want 1", tcp.tries)
		}
		if tcp.dialer.Timeout != 2*time.Second {
			t.Fatalf("dialer.Timeout = %v, want %v", tcp.dialer.Timeout, 2*time.Second)
		}
	}
}

// TestTCPProbeSchema checks tcp probe schema.
func TestTCPProbeSchema(t *testing.T) {
	t.Parallel()

	p := &TCPProbe{}
	got := p.Schema()

	if got.Name != Schema.Name {
		t.Fatalf("Schema().Name = %q, want %q", got.Name, Schema.Name)
	}
	if got.Directory != Schema.Directory {
		t.Fatalf("Schema().Directory = %q, want %q", got.Directory, Schema.Directory)
	}
	if got.Parser == nil {
		t.Fatal("Schema().Parser is nil")
	}
}

// TestTCPProbeInitNoOp checks tcp probe init no op.
func TestTCPProbeInitNoOp(t *testing.T) {
	t.Parallel()

	p := &TCPProbe{}

	if err := p.Init(context.Background()); err != nil {
		t.Fatalf("Init() error = %v, want nil", err)
	}
}

// TestTCPProbeCloseNoOp checks tcp probe close no op.
func TestTCPProbeCloseNoOp(t *testing.T) {
	t.Parallel()

	p := &TCPProbe{}

	if err := p.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}
}

// TestTCPProbeRunContextCanceled checks tcp probe run context canceled.
func TestTCPProbeRunContextCanceled(t *testing.T) {
	t.Parallel()

	p := &TCPProbe{
		defaultPort: 80,
		tries:       3,
		dialer:      net.Dialer{Timeout: time.Second},
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := p.Run(ctx, mustTarget(t, "127.0.0.1"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want %v", err, context.Canceled)
	}
}

// TestTCPProbeRunSuccess checks tcp probe run success.
func TestTCPProbeRunSuccess(t *testing.T) {
	t.Parallel()

	ln, port := startTCPListener(t)
	defer func() { _ = ln.Close() }()

	stop := make(chan struct{})
	defer close(stop)
	acceptLoop(t, ln, stop)

	p := &TCPProbe{
		defaultPort: port,
		tries:       3,
		dialer:      net.Dialer{Timeout: 2 * time.Second},
	}

	got, err := p.Run(context.Background(), mustTarget(t, "127.0.0.1"))
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	res, ok := got.(TCPResult)
	if !ok {
		t.Fatalf("Run() result type = %T, want %T", got, TCPResult{})
	}

	if res.Target.Addr() != mustParseAddr(t, "127.0.0.1") {
		t.Fatalf("Target.Addr() = %v, want %v", res.Target.Addr(), mustParseAddr(t, "127.0.0.1"))
	}
	if res.Target.Port() != port {
		t.Fatalf("Port = %d, want %d", res.Target.Port(), port)
	}
	if res.Tries != 1 {
		t.Fatalf("Tries = %d, want %d", res.Tries, 1)
	}
	if res.Latency <= 0 {
		t.Fatalf("Latency = %v, want > 0", res.Latency)
	}
}

// TestTCPProbeRunConnectionRefusedFailsFast verifies that non-timeout errors
// (like connection refused) fail immediately without exhausting all retry attempts.
func TestTCPProbeRunConnectionRefusedFailsFast(t *testing.T) {
	t.Parallel()

	port := getUnusedTCPPort(t)

	p := &TCPProbe{
		defaultPort: port,
		tries:       5,
		dialer:      net.Dialer{Timeout: 2 * time.Second},
	}

	start := time.Now()
	_, err := p.Run(context.Background(), mustTarget(t, "127.0.0.1"))
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("Run() error = nil, want non-nil")
	}

	if strings.Contains(err.Error(), "tcp probe failed after") {
		t.Fatalf("Run() error = %q, want immediate underlying error", err.Error())
	}

	if elapsed > time.Second {
		t.Fatalf("Run() took %v, want fast failure", elapsed)
	}
}

// TestTCPProbeKinds checks the probe accepts both kinds unless resolve domains
// is enabled, which restricts it to resolved addresses.
func TestTCPProbeKinds(t *testing.T) {
	t.Parallel()

	if got, want := (&TCPProbe{}).Kinds(), probe.AcceptIP|probe.AcceptDomain; got != want {
		t.Fatalf("Kinds() = %v, want %v", got, want)
	}
	if got, want := (&TCPProbe{resolveDomains: true}).Kinds(), probe.AcceptIP; got != want {
		t.Fatalf("Kinds(resolveDomains) = %v, want %v", got, want)
	}
}

// TestNewTCPProbeOptions checks the constructor applies its options.
func TestNewTCPProbeOptions(t *testing.T) {
	t.Parallel()

	p := NewTCPProbe(nil, WithDynamicPort(true), WithResolveDomains(true))

	tcp, ok := p.(*TCPProbe)
	if !ok {
		t.Fatalf("NewTCPProbe() type = %T, want *TCPProbe", p)
	}
	if !tcp.dynamicPort || !tcp.resolveDomains {
		t.Fatalf("dynamicPort=%v resolveDomains=%v, want true/true", tcp.dynamicPort, tcp.resolveDomains)
	}
}

// TestTCPProbeRunHonorsTargetPort checks a non-zero target port overrides the
// probe's configured port when dynamic port is enabled.
func TestTCPProbeRunHonorsTargetPort(t *testing.T) {
	t.Parallel()

	ln, targetPort := startTCPListener(t)
	defer func() { _ = ln.Close() }()

	stop := make(chan struct{})
	defer close(stop)
	acceptLoop(t, ln, stop)

	p := &TCPProbe{
		defaultPort: 1, // unreachable; the target port must be used instead
		dynamicPort: true,
		tries:       1,
		dialer:      net.Dialer{Timeout: 2 * time.Second},
	}

	tgt := target.NewIPTarget(mustParseAddr(t, "127.0.0.1"), targetPort, "")
	got, err := p.Run(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if res := got.(TCPResult); res.Target.Port() != targetPort {
		t.Fatalf("Port = %d, want %d", res.Target.Port(), targetPort)
	}
}

// TestTCPProbeRunResolvedDomainRecordsDomain checks a resolved domain target
// is probed and saved as an IP target and remembers the domain it came from.
func TestTCPProbeRunResolvedDomainRecordsDomain(t *testing.T) {
	t.Parallel()

	ln, targetPort := startTCPListener(t)
	defer func() { _ = ln.Close() }()

	stop := make(chan struct{})
	defer close(stop)
	acceptLoop(t, ln, stop)

	p := &TCPProbe{
		defaultPort: 1,
		dynamicPort: true,
		tries:       1,
		dialer:      net.Dialer{Timeout: 2 * time.Second},
	}

	addr := mustParseAddr(t, "127.0.0.1")
	tgt := target.NewIPTarget(addr, targetPort, "").WithDomain("example.com")

	got, err := p.Run(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	res := got.(TCPResult)
	if !res.Target.IsIP() || !res.Target.IsResolved() || res.Target.Domain() != "example.com" {
		t.Fatalf("Target = %+v, want resolved IP target from example.com", res.Target)
	}
	if res.Target.Addr() != addr {
		t.Fatalf("Target.Addr() = %v, want %v", res.Target.Addr(), addr)
	}
	if res.ResolvedFrom != "example.com" {
		t.Fatalf("ResolvedFrom = %q, want %q", res.ResolvedFrom, "example.com")
	}
	if got, want := res.Target.Value(), addr.String()+"/32"; got != want {
		t.Fatalf("Target.Value() = %q, want %q", got, want)
	}
	if res.Target.Port() != targetPort {
		t.Fatalf("Target.Port() = %d, want %d", res.Target.Port(), targetPort)
	}
}

// TestTCPProbeImplementsProbeInterface checks tcp probe implements probe interface.
func TestTCPProbeImplementsProbeInterface(t *testing.T) {
	t.Parallel()

	var _ probe.Probe = (*TCPProbe)(nil)
}

// timeoutNetError implements net.Error to simulate a network timeout.
type timeoutNetError struct{}

func (timeoutNetError) Error() string   { return "timeout" }
func (timeoutNetError) Timeout() bool   { return true }
func (timeoutNetError) Temporary() bool { return true }

// nonTimeoutNetError implements net.Error to simulate a non-timeout network error.
type nonTimeoutNetError struct{}

func (nonTimeoutNetError) Error() string   { return "non-timeout" }
func (nonTimeoutNetError) Timeout() bool   { return false }
func (nonTimeoutNetError) Temporary() bool { return true }

// TestIsTimeout checks is timeout.
func TestIsTimeout(t *testing.T) {
	t.Parallel()

	if !netutil.IsTimeout(timeoutNetError{}) {
		t.Fatal("IsTimeout(timeoutNetError{}) = false, want true")
	}

	if netutil.IsTimeout(nonTimeoutNetError{}) {
		t.Fatal("IsTimeout(nonTimeoutNetError{}) = true, want false")
	}

	if netutil.IsTimeout(errors.New("plain error")) {
		t.Fatal("IsTimeout(plain error) = true, want false")
	}
}
