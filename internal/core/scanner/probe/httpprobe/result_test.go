package httpprobe

import (
	"net/netip"
	"strconv"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// mustAddr parses an IP address string, failing the test if invalid.
func mustAddr(t *testing.T, s string) netip.Addr {
	t.Helper()

	ip, err := netip.ParseAddr(s)
	if err != nil {
		t.Fatalf("ParseAddr(%q): %v", s, err)
	}
	return ip
}

// mustTarget wraps an address in the single-address probe target.
func mustTarget(t *testing.T, s string) target.Target {
	t.Helper()
	return target.NewIPTarget(mustAddr(t, s), 0, "")
}

// TestHTTPResult_Key covers HTTP result key.
func TestHTTPResult_Key(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ip   string
		want string
	}{
		{"IPv4", "192.168.1.1", "192.168.1.1/32:0:"},
		{"IPv6", "2001:db8::1", "2001:db8::1/128:0:"},
		{"loopback", "127.0.0.1", "127.0.0.1/32:0:"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := HTTPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, tt.ip)}}
			if got := r.Key(); got != tt.want {
				t.Errorf("Key() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestHTTPResult_KeyType covers HTTP result key type.
func TestHTTPResult_KeyType(t *testing.T) {
	t.Parallel()

	if got := (HTTPResult{}).KeyType(); got != target.KindIP {
		t.Errorf("KeyType() = %v, want KeyIP", got)
	}
}

// TestHTTPResult_Equal covers HTTP result equal.
func TestHTTPResult_Equal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		r     HTTPResult
		other result.Result
		want  bool
	}{
		{
			name:  "same IP",
			r:     HTTPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "10.0.0.1")}},
			other: HTTPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "10.0.0.1")}, StatusCode: 200},
			want:  true,
		},
		{
			name:  "different IP",
			r:     HTTPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "10.0.0.1")}},
			other: HTTPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "10.0.0.2")}},
			want:  false,
		},
		{
			name:  "same IPv6",
			r:     HTTPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "::1")}},
			other: HTTPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "::1")}},
			want:  true,
		},
		{
			name:  "different IPv6",
			r:     HTTPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "::1")}},
			other: HTTPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "::2")}},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.r.Equal(tt.other); got != tt.want {
				t.Errorf("Equal() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestHTTPResult_ToRecord_Full covers HTTP result to record full.
func TestHTTPResult_ToRecord_Full(t *testing.T) {
	t.Parallel()

	r := HTTPResult{
		BaseResult: probe.BaseResult{
			Target:  mustTarget(t, "93.184.216.34"),
			Latency: 150 * time.Millisecond,
		},
		StatusCode:  200,
		HTTPVersion: "HTTP/2.0",
		UseTLS:      true,
	}

	rec := r.ToRecord()
	want := []string{"93.184.216.34/32", "0", "", "1", "150.00ms", "200", "HTTP/2.0", "true"}
	if len(rec) != len(want) {
		t.Fatalf("len = %d, want %d", len(rec), len(want))
	}
	for i, w := range want {
		if rec[i] != w {
			t.Errorf("record[%d] = %q, want %q", i, rec[i], w)
		}
	}
}

// TestHTTPResult_ToRecord_NoTLS covers HTTP result to record no TLS.
func TestHTTPResult_ToRecord_NoTLS(t *testing.T) {
	t.Parallel()

	r := HTTPResult{
		BaseResult: probe.BaseResult{
			Target:  mustTarget(t, "10.0.0.1"),
			Latency: 25 * time.Millisecond,
		},
		StatusCode:  301,
		HTTPVersion: "HTTP/1.1",
		UseTLS:      false,
	}

	rec := r.ToRecord()
	if rec[5] != "301" {
		t.Errorf("status = %q, want %q", rec[5], "301")
	}
	if rec[7] != "false" {
		t.Errorf("tls = %q, want %q", rec[7], "false")
	}
}

// TestHTTPResult_ToRecord_ZeroStatusCode verifies that when StatusCode is 0,
// status and TLS fields are rendered as "-" regardless of the UseTLS value.
func TestHTTPResult_ToRecord_ZeroStatusCode(t *testing.T) {
	t.Parallel()

	r := HTTPResult{
		BaseResult: probe.BaseResult{
			Target:  mustTarget(t, "1.2.3.4"),
			Latency: 10 * time.Millisecond,
		},
		StatusCode:  0,
		HTTPVersion: "HTTP/1.1",
		UseTLS:      true,
	}

	rec := r.ToRecord()
	if rec[5] != "-" {
		t.Errorf("status = %q, want %q for zero StatusCode", rec[5], "-")
	}
	if rec[7] != "-" {
		t.Errorf("tls = %q, want %q for zero StatusCode", rec[7], "-")
	}
}

// TestHTTPResult_ToRecord_VariousStatusCodes covers HTTP result to record various status codes.
func TestHTTPResult_ToRecord_VariousStatusCodes(t *testing.T) {
	t.Parallel()

	for _, code := range []int{100, 204, 301, 403, 404, 500, 503} {
		r := HTTPResult{
			BaseResult: probe.BaseResult{
				Target:  mustTarget(t, "1.2.3.4"),
				Latency: time.Millisecond,
			},
			StatusCode:  code,
			HTTPVersion: "HTTP/1.1",
			UseTLS:      true,
		}
		rec := r.ToRecord()
		if want := strconv.Itoa(code); rec[5] != want {
			t.Errorf("StatusCode %d: record[5] = %q, want %q", code, rec[5], want)
		}
	}
}

// TestHTTPResult_Score covers HTTP result score.
func TestHTTPResult_Score(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		latency time.Duration
		want    float64
	}{
		{"100ms", 100 * time.Millisecond, 10.0},
		{"50ms", 50 * time.Millisecond, 20.0},
		{"10ms", 10 * time.Millisecond, 100.0},
		{"1ms", 1 * time.Millisecond, 1000.0},
		{"200ms", 200 * time.Millisecond, 5.0},
		{"1000ms", 1000 * time.Millisecond, 1.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := HTTPResult{BaseResult: probe.BaseResult{Latency: tt.latency}}
			if got := r.Score(); got != tt.want {
				t.Errorf("Score() = %f, want %f", got, tt.want)
			}
		})
	}
}

// TestHTTPResult_Score_Clamped covers the sub-millisecond floor and ordering.
func TestHTTPResult_Score_Clamped(t *testing.T) {
	t.Parallel()

	for _, latency := range []time.Duration{500 * time.Microsecond, 0} {
		r := HTTPResult{BaseResult: probe.BaseResult{Latency: latency}}
		if got := r.Score(); got != 1000.0 {
			t.Errorf("Score(%v) = %f, want 1000.0 (clamped)", latency, got)
		}
	}

	fast := HTTPResult{BaseResult: probe.BaseResult{Latency: 10 * time.Millisecond}}
	slow := HTTPResult{BaseResult: probe.BaseResult{Latency: 500 * time.Millisecond}}
	if fast.Score() <= slow.Score() {
		t.Errorf("fast (%f) should score higher than slow (%f)", fast.Score(), slow.Score())
	}
}

// TestParseHTTPResult_FullRecord covers parse HTTP result full record.
func TestParseHTTPResult_FullRecord(t *testing.T) {
	t.Parallel()

	record := []string{"93.184.216.34", "0", "", "1", "150.00ms", "200", "HTTP/2.0", "true"}

	res, err := parseHTTPResult(record)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	hr := res.(HTTPResult)
	if hr.Target.Addr() != netip.MustParseAddr("93.184.216.34") {
		t.Errorf("Target.Addr() = %v, want 93.184.216.34", hr.Target.Addr())
	}
	if hr.Latency != 150*time.Millisecond {
		t.Errorf("Latency = %v, want 150ms", hr.Latency)
	}
	if hr.StatusCode != 200 {
		t.Errorf("StatusCode = %d, want 200", hr.StatusCode)
	}
	if hr.HTTPVersion != "HTTP/2.0" {
		t.Errorf("HTTPVersion = %q, want %q", hr.HTTPVersion, "HTTP/2.0")
	}
	if !hr.UseTLS {
		t.Error("UseTLS = false, want true")
	}
}

// TestParseHTTPResult_RejectsShortAndMalformedRecords covers bad shapes.
func TestParseHTTPResult_RejectsShortAndMalformedRecords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		record []string
	}{
		{"legacy short", []string{"10.0.0.1", "42ms"}},
		{"missing status/target cols", []string{"1.2.3.4", "10ms", "200", "HTTP/1.1", "true"}},
		{"too few fields", []string{"1.2.3.4"}},
		{"empty", nil},
		{"invalid ip", []string{"not-an-ip", "0", "", "1", "42ms", "200", "HTTP/1.1", "true"}},
		{"invalid latency", []string{"1.2.3.4", "0", "", "1", "garbage", "200", "HTTP/1.1", "true"}},
		{"invalid status", []string{"1.2.3.4", "0", "", "1", "10ms", "not-a-number", "HTTP/1.1", "true"}},
		{"invalid tls", []string{"1.2.3.4", "0", "", "1", "10ms", "200", "HTTP/1.1", "maybe"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got, err := parseHTTPResult(tt.record); err == nil {
				t.Fatalf("expected error, got %#v", got)
			}
		})
	}
}

// TestParseHTTPResult_Values covers parsed status, TLS, rounding, the 1ms
// floor, and IPv6 targets.
func TestParseHTTPResult_Values(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		record   []string
		wantAddr netip.Addr
		wantLat  time.Duration
		wantCode int
		wantTLS  bool
		wantVer  string
	}{
		{
			name:     "no tls",
			record:   []string{"172.16.0.1", "0", "", "1", "30ms", "404", "HTTP/1.1", "false"},
			wantAddr: netip.MustParseAddr("172.16.0.1"),
			wantLat:  30 * time.Millisecond,
			wantCode: 404,
			wantVer:  "HTTP/1.1",
		},
		{
			name:     "latency rounded",
			record:   []string{"1.2.3.4", "0", "", "1", "42.6ms", "200", "HTTP/1.1", "true"},
			wantAddr: netip.MustParseAddr("1.2.3.4"),
			wantLat:  43 * time.Millisecond,
			wantCode: 200,
			wantTLS:  true,
			wantVer:  "HTTP/1.1",
		},
		{
			name:     "latency clamped",
			record:   []string{"1.2.3.4", "0", "", "1", "0s", "200", "HTTP/1.1", "true"},
			wantAddr: netip.MustParseAddr("1.2.3.4"),
			wantLat:  time.Millisecond,
			wantCode: 200,
			wantTLS:  true,
			wantVer:  "HTTP/1.1",
		},
		{
			name:     "ipv6",
			record:   []string{"2001:db8::42", "0", "", "1", "55ms", "200", "HTTP/2.0", "true"},
			wantAddr: netip.MustParseAddr("2001:db8::42"),
			wantLat:  55 * time.Millisecond,
			wantCode: 200,
			wantTLS:  true,
			wantVer:  "HTTP/2.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := parseHTTPResult(tt.record)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			hr := res.(HTTPResult)
			if hr.Target.Addr() != tt.wantAddr {
				t.Errorf("Addr() = %v, want %v", hr.Target.Addr(), tt.wantAddr)
			}
			if hr.Latency != tt.wantLat {
				t.Errorf("Latency = %v, want %v", hr.Latency, tt.wantLat)
			}
			if hr.StatusCode != tt.wantCode {
				t.Errorf("StatusCode = %d, want %d", hr.StatusCode, tt.wantCode)
			}
			if hr.UseTLS != tt.wantTLS {
				t.Errorf("UseTLS = %v, want %v", hr.UseTLS, tt.wantTLS)
			}
			if hr.HTTPVersion != tt.wantVer {
				t.Errorf("HTTPVersion = %q, want %q", hr.HTTPVersion, tt.wantVer)
			}
		})
	}
}

// TestHTTPResult_RoundTrip covers serialization symmetry, including failed
// requests ("-" status parses back to zero).
func TestHTTPResult_RoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		original HTTPResult
	}{
		{
			name: "full",
			original: HTTPResult{
				BaseResult: probe.BaseResult{
					Target:  mustTarget(t, "104.16.132.229"),
					Latency: 87 * time.Millisecond,
				},
				StatusCode:  200,
				HTTPVersion: "HTTP/2.0",
				UseTLS:      true,
			},
		},
		{
			name: "zero status",
			original: HTTPResult{
				BaseResult: probe.BaseResult{
					Target:  mustTarget(t, "8.8.8.8"),
					Latency: 12 * time.Millisecond,
				},
				StatusCode:  0,
				HTTPVersion: "HTTP/1.1",
				UseTLS:      false,
			},
		},
		{
			name: "ipv6",
			original: HTTPResult{
				BaseResult: probe.BaseResult{
					Target:  mustTarget(t, "::1"),
					Latency: 3 * time.Millisecond,
				},
				StatusCode:  204,
				HTTPVersion: "HTTP/1.1",
				UseTLS:      false,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			parsed, err := parseHTTPResult(tt.original.ToRecord())
			if err != nil {
				t.Fatalf("round-trip parse failed: %v", err)
			}

			got := parsed.(HTTPResult)
			if got.Target.Key() != tt.original.Target.Key() {
				t.Errorf("Target = %q, want %q", got.Target.Key(), tt.original.Target.Key())
			}
			if got.Latency != tt.original.Latency {
				t.Errorf("Latency = %v, want %v", got.Latency, tt.original.Latency)
			}
			if got.StatusCode != tt.original.StatusCode {
				t.Errorf("StatusCode = %d, want %d", got.StatusCode, tt.original.StatusCode)
			}
			if got.HTTPVersion != tt.original.HTTPVersion {
				t.Errorf("HTTPVersion = %q, want %q", got.HTTPVersion, tt.original.HTTPVersion)
			}
			if got.UseTLS != tt.original.UseTLS {
				t.Errorf("UseTLS = %v, want %v", got.UseTLS, tt.original.UseTLS)
			}
		})
	}
}

// TestSchema covers schema fields and parser.
func TestSchema(t *testing.T) {
	t.Parallel()

	if Schema.Name != "HTTP" {
		t.Errorf("Name = %q, want %q", Schema.Name, "HTTP")
	}
	if Schema.Directory != "http" {
		t.Errorf("Directory = %q, want %q", Schema.Directory, "http")
	}
	if Schema.Parser == nil {
		t.Fatal("Schema.Parser is nil")
	}

	res, err := Schema.Parser([]string{"1.1.1.1", "0", "", "1", "20ms", "200", "HTTP/1.1", "true"})
	if err != nil {
		t.Fatalf("Schema.Parser error: %v", err)
	}
	hr := res.(HTTPResult)
	if hr.Target.Addr() != netip.MustParseAddr("1.1.1.1") {
		t.Errorf("Addr() = %v, want 1.1.1.1", hr.Target.Addr())
	}
	if hr.StatusCode != 200 {
		t.Errorf("StatusCode = %d, want 200", hr.StatusCode)
	}
}
