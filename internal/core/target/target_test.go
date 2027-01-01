package target

import (
	"errors"
	"net/netip"
	"reflect"
	"testing"
)

// TestTarget_States checks the identity, resolution, and host accessors for
// the three target states.
func TestTarget_States(t *testing.T) {
	t.Parallel()

	ip := netip.MustParseAddr("1.2.3.4")
	ipv6 := netip.MustParseAddr("2001:db8::1")

	tests := []struct {
		name       string
		target     Target
		wantIP     bool
		wantDomain bool
		wantResolv bool
		wantHost   string
		wantDial   string
	}{
		{
			name:     "IPRow",
			target:   NewIPTarget(ip, 443, "/x"),
			wantIP:   true,
			wantHost: "1.2.3.4",
			wantDial: "1.2.3.4",
		},
		{
			name:     "IPv6Row",
			target:   NewIPTarget(ipv6, 0, ""),
			wantIP:   true,
			wantHost: "2001:db8::1",
			wantDial: "2001:db8::1",
		},
		{
			name:       "UnresolvedDomain",
			target:     NewDomainTarget("example.com", 443, ""),
			wantDomain: true,
			wantHost:   "example.com",
			wantDial:   "example.com",
		},
		{
			name:       "ResolvedDomain",
			target:     NewIPTarget(ip, 443, "/a").WithDomain("example.com"),
			wantIP:     true,
			wantResolv: true,
			wantHost:   "1.2.3.4",
			wantDial:   "1.2.3.4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.target.IsIP(); got != tt.wantIP {
				t.Errorf("IsIP() = %v, want %v", got, tt.wantIP)
			}
			if got := tt.target.IsDomain(); got != tt.wantDomain {
				t.Errorf("IsDomain() = %v, want %v", got, tt.wantDomain)
			}
			if got := tt.target.IsResolved(); got != tt.wantResolv {
				t.Errorf("IsResolved() = %v, want %v", got, tt.wantResolv)
			}
			if got := tt.target.HostName(); got != tt.wantHost {
				t.Errorf("HostName() = %q, want %q", got, tt.wantHost)
			}
			if got := tt.target.DialHost(); got != tt.wantDial {
				t.Errorf("DialHost() = %q, want %q", got, tt.wantDial)
			}
		})
	}
}

// TestTarget_WithAddr checks that WithAddr keeps kind and domain intact and
// leaves the original target unchanged.
func TestTarget_WithAddr(t *testing.T) {
	t.Parallel()

	base := NewDomainTarget("example.com", 443, "/a")
	ip := netip.MustParseAddr("93.184.216.34")

	resolved := base.WithAddr(ip)

	if base.Addr().IsValid() {
		t.Fatal("WithAddr mutated the original target")
	}
	if resolved.IsResolved() || !resolved.IsDomain() {
		t.Fatalf("resolved target: IsResolved=%v IsDomain=%v, want false/true",
			resolved.IsResolved(), resolved.IsDomain())
	}
	if resolved.Addr() != ip {
		t.Errorf("Addr() = %v, want %v", resolved.Addr(), ip)
	}
	if resolved.Domain() != "example.com" {
		t.Errorf("Domain() = %q, want %q", resolved.Domain(), "example.com")
	}
}

// TestTarget_WithDomain checks that WithDomain keeps IP kind and records the
// source domain on a resolved target.
func TestTarget_WithDomain(t *testing.T) {
	t.Parallel()

	base := NewIPTarget(netip.MustParseAddr("93.184.216.34"), 443, "/a")
	resolved := base.WithDomain("example.com")

	if base.IsResolved() {
		t.Fatal("WithDomain mutated the original target")
	}
	if !resolved.IsIP() || !resolved.IsResolved() {
		t.Fatalf("resolved target: IsIP=%v IsResolved=%v, want true/true",
			resolved.IsIP(), resolved.IsResolved())
	}
	if resolved.Domain() != "example.com" {
		t.Errorf("Domain() = %q, want example.com", resolved.Domain())
	}
	if got := resolved.Value(); got != "93.184.216.34/32" {
		t.Errorf("Value() = %q, want 93.184.216.34/32", got)
	}
}

// TestRow_ToTarget checks conversion of rows to probe targets.
func TestRow_ToTarget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		entry   Row
		wantErr error
		check   func(t *testing.T, got Target)
	}{
		{
			name:  "SingleIP",
			entry: Row{Kind: KindIP, IP: netip.MustParsePrefix("1.2.3.4/32"), Port: 443, RequestURI: "/a"},
			check: func(t *testing.T, got Target) {
				if !got.IsIP() || got.Addr() != netip.MustParseAddr("1.2.3.4") {
					t.Fatalf("got %+v, want IP 1.2.3.4", got)
				}
				if got.Port() != 443 || got.URI() != "/a" {
					t.Fatalf("port/uri = %d/%q, want 443/%q", got.Port(), got.URI(), "/a")
				}
			},
		},
		{
			name:  "SingleIPv6",
			entry: Row{Kind: KindIP, IP: netip.MustParsePrefix("2001:db8::1/128")},
			check: func(t *testing.T, got Target) {
				if got.Addr() != netip.MustParseAddr("2001:db8::1") {
					t.Fatalf("Addr() = %v, want 2001:db8::1", got.Addr())
				}
			},
		},
		{
			name:  "Domain",
			entry: Row{Kind: KindDomain, Domain: "example.com", Port: 80, RequestURI: "/x"},
			check: func(t *testing.T, got Target) {
				if !got.IsDomain() || got.IsResolved() {
					t.Fatalf("IsDomain=%v IsResolved=%v, want true/false", got.IsDomain(), got.IsResolved())
				}
				if got.Domain() != "example.com" {
					t.Fatalf("Domain() = %q, want example.com", got.Domain())
				}
				if got.Addr().IsValid() {
					t.Fatalf("Addr() = %v, want invalid", got.Addr())
				}
			},
		},
		{
			name:    "CIDRRejected",
			entry:   Row{Kind: KindIP, IP: netip.MustParsePrefix("10.0.0.0/24")},
			wantErr: ErrNotSingle,
		},
		{
			name:    "UnknownKind",
			entry:   Row{Kind: Kind(9)},
			wantErr: ErrUnsupportedKind,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.entry.ToTarget()
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ToTarget() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ToTarget() error = %v", err)
			}
			tt.check(t, got)
		})
	}
}

// TestTarget_KeyMatchesRow checks that a probe target produces the same
// key and CSV row as its source entry.
func TestTarget_KeyMatchesRow(t *testing.T) {
	t.Parallel()

	entries := []Row{
		{Kind: KindIP, IP: netip.MustParsePrefix("1.2.3.4/32"), Port: 443, RequestURI: "/login", Enable: true},
		{Kind: KindIP, IP: netip.MustParsePrefix("2001:db8::1/128"), Enable: true},
		{Kind: KindDomain, Domain: "example.com", Port: 8443, RequestURI: "/dns-query", Enable: true},
	}

	for _, entry := range entries {
		target, err := entry.ToTarget()
		if err != nil {
			t.Fatalf("ToTarget(%v) error = %v", entry, err)
		}

		if got, want := target.Key(), entry.Key(); got != want {
			t.Errorf("Key() = %q, want %q", got, want)
		}

		got := target.EncodeCSV()
		want := entry.EncodeCSV()

		if !reflect.DeepEqual(got, want) {
			t.Errorf("EncodeCSV() = %v, want %v", got, want)
		}
	}
}

// TestTarget_ResolvedEncodeCSV checks a resolved domain keeps its domain
// row identity in results.
func TestTarget_ResolvedEncodeCSV(t *testing.T) {
	t.Parallel()

	entry := Row{Kind: KindDomain, Domain: "example.com", Port: 443, RequestURI: "/a", Enable: true}

	target, err := entry.ToTarget()
	if err != nil {
		t.Fatalf("ToTarget() error = %v", err)
	}

	target = target.WithAddr(netip.MustParseAddr("93.184.216.34"))

	if got, want := target.Value(), "example.com"; got != want {
		t.Errorf("Value() = %q, want %q", got, want)
	}
	if got, want := target.Key(), entry.Key(); got != want {
		t.Errorf("Key() = %q, want %q", got, want)
	}
	if got, want := target.EncodeCSV(), entry.EncodeCSV(); !reflect.DeepEqual(got, want) {
		t.Errorf("EncodeCSV() = %v, want %v", got, want)
	}
}

// TestTarget_WithPort checks WithPort sets the port on a copy without
// touching the original target.
func TestTarget_WithPort(t *testing.T) {
	t.Parallel()

	base := NewDomainTarget("example.com", 0, "/a")
	withPort := base.WithPort(8443)

	if base.Port() != 0 {
		t.Fatalf("WithPort mutated the original target port: %d", base.Port())
	}
	if withPort.Port() != 8443 {
		t.Fatalf("Port() = %d, want 8443", withPort.Port())
	}
	if !withPort.IsDomain() || withPort.Domain() != "example.com" || withPort.URI() != "/a" {
		t.Fatalf("WithPort lost target fields: %+v", withPort)
	}
}
