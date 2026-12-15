package httpprobe

import (
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/config"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// TestHostMode checks host mode capability and request building.
func TestHostMode(t *testing.T) {
	t.Parallel()

	cfg := config.HTTPConfig{Host: "example.com"}
	settings := Settings{Timeout: time.Second, UseTLS: true, DefaultPort: 443}

	mode, err := NewHostMode(cfg, settings)
	if err != nil {
		t.Fatalf("NewHostMode() error = %v", err)
	}

	if got, want := mode.Kinds(), probe.AcceptIP; got != want {
		t.Fatalf("Kinds() = %v, want %v", got, want)
	}

	addr := netip.MustParseAddr("93.184.216.34")

	t.Run("IPTarget", func(t *testing.T) {
		req, err := mode.Build(target.NewIPTarget(addr, 0, ""))
		if err != nil {
			t.Fatalf("Build() error = %v", err)
		}
		if req.URL != "https://example.com:443" {
			t.Errorf("URL = %q, want %q", req.URL, "https://example.com:443")
		}
		if req.Host != "example.com" {
			t.Errorf("Host = %q, want example.com", req.Host)
		}
		if req.SNI != "example.com" {
			t.Errorf("SNI = %q, want example.com", req.SNI)
		}
		if req.DialIP != addr {
			t.Errorf("DialIP = %v, want %v", req.DialIP, addr)
		}
		if req.Port != 443 {
			t.Errorf("Port = %d, want 443", req.Port)
		}
	})

	t.Run("ResolvedDomainAccepted", func(t *testing.T) {
		tgt := target.NewDomainTarget("other.example", 0, "").WithAddr(addr)
		req, err := mode.Build(tgt)
		if err != nil {
			t.Fatalf("Build() error = %v", err)
		}
		if req.DialIP != addr {
			t.Errorf("DialIP = %v, want %v", req.DialIP, addr)
		}
		if req.URL != "https://example.com:443" {
			t.Errorf("URL = %q, want fixed host", req.URL)
		}
	})

	t.Run("UnresolvedDomainRejected", func(t *testing.T) {
		_, err := mode.Build(target.NewDomainTarget("example.com", 0, ""))
		if !errors.Is(err, probe.ErrDomainTarget) {
			t.Fatalf("Build() error = %v, want ErrDomainTarget", err)
		}
	})
}

// TestDirectMode checks direct mode capability and request building for IP,
// unresolved-domain, and resolved-domain targets.
func TestDirectMode(t *testing.T) {
	t.Parallel()

	settings := Settings{
		Timeout:     time.Second,
		UseTLS:      false,
		DefaultPort: 80,
		DynamicPort: true,
	}
	mode := NewDirectMode(config.HTTPConfig{ServerName: "sni.test"}, settings)

	if got, want := mode.Kinds(), probe.AcceptIP|probe.AcceptDomain; got != want {
		t.Fatalf("Kinds() = %v, want %v", got, want)
	}

	t.Run("IPTarget", func(t *testing.T) {
		addr := netip.MustParseAddr("1.2.3.4")
		req, err := mode.Build(target.NewIPTarget(addr, 8080, "/x"))
		if err != nil {
			t.Fatalf("Build() error = %v", err)
		}
		if req.URL != "http://1.2.3.4:8080/x" {
			t.Errorf("URL = %q, want http://1.2.3.4:8080/x", req.URL)
		}
		if req.DialIP != addr {
			t.Errorf("DialIP = %v, want %v", req.DialIP, addr)
		}
		if req.Port != 8080 {
			t.Errorf("Port = %d, want 8080", req.Port)
		}
		if req.Host != "" {
			t.Errorf("Host = %q, want empty", req.Host)
		}
		if req.SNI != "sni.test" {
			t.Errorf("SNI = %q, want sni.test", req.SNI)
		}
	})

	t.Run("UnresolvedDomain", func(t *testing.T) {
		req, err := mode.Build(target.NewDomainTarget("example.com", 8080, "/a"))
		if err != nil {
			t.Fatalf("Build() error = %v", err)
		}
		if req.URL != "http://example.com:8080/a" {
			t.Errorf("URL = %q, want http://example.com:8080/a", req.URL)
		}
		if req.DialIP.IsValid() {
			t.Errorf("DialIP = %v, want invalid", req.DialIP)
		}
		if req.Port != 8080 {
			t.Errorf("Port = %d, want 8080", req.Port)
		}
	})

	t.Run("ResolvedDomainPinsAddress", func(t *testing.T) {
		addr := netip.MustParseAddr("93.184.216.34")
		tgt := target.NewDomainTarget("example.com", 0, "").WithAddr(addr)
		req, err := mode.Build(tgt)
		if err != nil {
			t.Fatalf("Build() error = %v", err)
		}
		if req.URL != "http://example.com:80" {
			t.Errorf("URL = %q, want http://example.com:80", req.URL)
		}
		if req.DialIP != addr {
			t.Errorf("DialIP = %v, want %v", req.DialIP, addr)
		}
		if req.Port != 80 {
			t.Errorf("Port = %d, want 80", req.Port)
		}
	})
}

// TestHTTPProbeKindsDelegatesToMode checks both probes expose the mode's
// capability set.
func TestHTTPProbeKindsDelegatesToMode(t *testing.T) {
	t.Parallel()

	mode := staticMode{}
	p := NewHTTPProbe(Settings{}, mode, nil, nil)
	if got, want := p.Kinds(), mode.Kinds(); got != want {
		t.Fatalf("HTTPProbe.Kinds() = %v, want %v", got, want)
	}

	p3, err := NewHTTP3Probe(Settings{}, mode, nil, nil)
	if err != nil {
		t.Fatalf("NewHTTP3Probe() error = %v", err)
	}
	if got, want := p3.Kinds(), mode.Kinds(); got != want {
		t.Fatalf("HTTP3Probe.Kinds() = %v, want %v", got, want)
	}
}
