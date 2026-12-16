package xrayprobe

import (
	"net/netip"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/speedtest"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// entryOf wraps an address in the single-address probe target.
func entryOf(addr netip.Addr) target.Target {
	return target.NewIPTarget(addr, 0, "")
}

// TestXrayResult_Key covers the xray result key scenario.
func TestXrayResult_Key(t *testing.T) {
	t.Parallel()

	r := XrayResult{BaseResult: probe.BaseResult{Target: entryOf(netip.MustParseAddr("192.168.1.1"))}}
	if got, want := r.Key(), "192.168.1.1/32:0:"; got != want {
		t.Errorf("Key() = %q, want %q", got, want)
	}
}

// TestXrayResult_Key_IPv6 covers the xray result key ipv6 scenario.
func TestXrayResult_Key_IPv6(t *testing.T) {
	t.Parallel()

	r := XrayResult{BaseResult: probe.BaseResult{Target: entryOf(netip.MustParseAddr("::1"))}}
	if got, want := r.Key(), "::1/128:0:"; got != want {
		t.Errorf("Key() = %q, want %q", got, want)
	}
}

// TestXrayResult_KeyType covers the xray result key type scenario.
func TestXrayResult_KeyType(t *testing.T) {
	t.Parallel()

	if got := (XrayResult{}).KeyType(); got != target.KindIP {
		t.Errorf("KeyType() = %v, want KeyIP", got)
	}
}

// TestXrayResult_Equal covers the xray result equal scenario.
func TestXrayResult_Equal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		r     XrayResult
		other result.Result
		want  bool
	}{
		{
			name: "same IP",
			r: XrayResult{BaseResult: probe.BaseResult{
				Target: entryOf(netip.MustParseAddr("1.2.3.4")),
			}},
			other: XrayResult{BaseResult: probe.BaseResult{
				Target:  entryOf(netip.MustParseAddr("1.2.3.4")),
				Latency: 99 * time.Second,
			}},
			want: true,
		},
		{
			name: "different IP",
			r: XrayResult{BaseResult: probe.BaseResult{
				Target: entryOf(netip.MustParseAddr("1.2.3.4")),
			}},
			other: XrayResult{BaseResult: probe.BaseResult{
				Target: entryOf(netip.MustParseAddr("5.6.7.8")),
			}},
			want: false,
		},
		{
			name: "same IPv6",
			r: XrayResult{BaseResult: probe.BaseResult{
				Target: entryOf(netip.MustParseAddr("2001:db8::1")),
			}},
			other: XrayResult{BaseResult: probe.BaseResult{
				Target: entryOf(netip.MustParseAddr("2001:db8::1")),
			}},
			want: true,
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

// TestXrayResult_ToRecord covers the xray result to record scenario.
func TestXrayResult_ToRecord(t *testing.T) {
	t.Parallel()

	r := XrayResult{
		BaseResult: probe.BaseResult{
			Target:  entryOf(netip.MustParseAddr("10.0.0.1")),
			Latency: 42 * time.Millisecond,
		},
		Download: 100_000_000, // 100 Mbps
		Upload:   50_000_000,  // 50 Mbps
	}

	rec := r.ToRecord()
	if len(rec) != 7 {
		t.Fatalf("ToRecord() len = %d, want 7", len(rec))
	}
	if rec[0] != "10.0.0.1/32" {
		t.Errorf("record[0] = %q, want %q", rec[0], "10.0.0.1/32")
	}
	if rec[4] != "42.00ms" {
		t.Errorf("record[4] = %q, want %q", rec[4], "42.00ms")
	}
	if want := speedtest.BitsPerSec(100_000_000).String(); rec[5] != want {
		t.Errorf("record[5] = %q, want %q", rec[5], want)
	}
	if want := speedtest.BitsPerSec(50_000_000).String(); rec[6] != want {
		t.Errorf("record[6] = %q, want %q", rec[6], want)
	}
}

// TestXrayResult_ToRecord_ZeroValues covers the zero speed values scenario.
func TestXrayResult_ToRecord_ZeroValues(t *testing.T) {
	t.Parallel()

	r := XrayResult{
		BaseResult: probe.BaseResult{
			Target:  entryOf(netip.MustParseAddr("1.1.1.1")),
			Latency: 5 * time.Millisecond,
		},
	}

	rec := r.ToRecord()
	if rec[5] != speedtest.BitsPerSec(0).String() {
		t.Errorf("record[5] = %q, want zero value string", rec[5])
	}
	if rec[6] != speedtest.BitsPerSec(0).String() {
		t.Errorf("record[6] = %q, want zero value string", rec[6])
	}
}

// TestXrayResult_Score covers the xray result score scenario.
func TestXrayResult_Score(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		latency time.Duration
		dl, ul  speedtest.BitsPerSec
		want    float64
	}{
		{
			"balanced result",
			100 * time.Millisecond,
			speedtest.BitsPerSec(100) * speedtest.Mbps,
			speedtest.BitsPerSec(50) * speedtest.Mbps,
			76.0,
		},
		{
			"connectivity only - zero speeds",
			50 * time.Millisecond,
			0,
			0,
			2.0,
		},
		{
			"sub-millisecond latency clamped to 1ms",
			500 * time.Microsecond,
			speedtest.BitsPerSec(10) * speedtest.Mbps,
			0,
			106.0,
		},
		{
			"zero latency clamped to 1ms",
			0,
			0,
			0,
			100.0,
		},
		{
			"high latency low score",
			1000 * time.Millisecond,
			speedtest.BitsPerSec(10) * speedtest.Mbps,
			speedtest.BitsPerSec(5) * speedtest.Mbps,
			7.6,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := XrayResult{
				BaseResult: probe.BaseResult{Latency: tt.latency},
				Download:   tt.dl,
				Upload:     tt.ul,
			}
			got := r.Score()
			if diff := got - tt.want; diff > 0.001 || diff < -0.001 {
				t.Errorf("Score() = %f, want %f", got, tt.want)
			}
		})
	}
}

// TestXrayResult_Score_Ordering verifies that a fast server with good throughput
// scores higher than a slow server.
func TestXrayResult_Score_Ordering(t *testing.T) {
	t.Parallel()

	fast := XrayResult{
		BaseResult: probe.BaseResult{Latency: 20 * time.Millisecond},
		Download:   speedtest.BitsPerSec(200) * speedtest.Mbps,
		Upload:     speedtest.BitsPerSec(100) * speedtest.Mbps,
	}
	slow := XrayResult{
		BaseResult: probe.BaseResult{Latency: 300 * time.Millisecond},
		Download:   speedtest.BitsPerSec(10) * speedtest.Mbps,
		Upload:     speedtest.BitsPerSec(5) * speedtest.Mbps,
	}

	if fast.Score() <= slow.Score() {
		t.Errorf("fast.Score() = %f should be > slow.Score() = %f", fast.Score(), slow.Score())
	}
}

// TestParseXrayResult_Valid covers the parse xray result valid scenario.
func TestParseXrayResult_Valid(t *testing.T) {
	t.Parallel()

	dl := speedtest.BitsPerSec(100_000_000)
	ul := speedtest.BitsPerSec(50_000_000)

	record := []string{
		"192.168.1.100/32", "0", "", "1",
		"42ms",
		dl.String(),
		ul.String(),
	}

	res, err := parseXrayResult(record)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	xr, ok := res.(XrayResult)
	if !ok {
		t.Fatalf("expected XrayResult, got %T", res)
	}

	if xr.Target.Addr() != netip.MustParseAddr("192.168.1.100") {
		t.Errorf("Addr() = %v, want 192.168.1.100", xr.Target.Addr())
	}
	if xr.Latency != 42*time.Millisecond {
		t.Errorf("Latency = %v, want 42ms", xr.Latency)
	}
	if xr.Download != dl {
		t.Errorf("Download = %v, want %v", xr.Download, dl)
	}
	if xr.Upload != ul {
		t.Errorf("Upload = %v, want %v", xr.Upload, ul)
	}
}

// TestParseXrayResult_LatencyRounded covers latency rounding.
func TestParseXrayResult_LatencyRounded(t *testing.T) {
	t.Parallel()

	res, err := parseXrayResult([]string{"1.2.3.4/32", "0", "", "1", "42.7ms", "0", "0"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if xr := res.(XrayResult); xr.Latency != 43*time.Millisecond {
		t.Errorf("Latency = %v, want 43ms (rounded)", xr.Latency)
	}
}

// TestParseXrayResult_LatencyClampedToMinimum covers the 1ms floor.
func TestParseXrayResult_LatencyClampedToMinimum(t *testing.T) {
	t.Parallel()

	res, err := parseXrayResult([]string{"1.2.3.4/32", "0", "", "1", "0s", "0", "0"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if xr := res.(XrayResult); xr.Latency != time.Millisecond {
		t.Errorf("Latency = %v, want 1ms (clamped)", xr.Latency)
	}
}

// TestParseXrayResult_InvalidRecords checks malformed records are rejected.
func TestParseXrayResult_InvalidRecords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		record []string
	}{
		{"too few fields", []string{"1.2.3.4/32", "0", "", "1", "42ms", "100"}},
		{"empty record", nil},
		{"invalid ip", []string{"not-an-ip", "0", "", "1", "42ms", "0", "0"}},
		{"invalid latency", []string{"1.2.3.4/32", "0", "", "1", "not-a-duration", "0", "0"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got, err := parseXrayResult(tt.record); err == nil {
				t.Fatalf("expected error, got %#v", got)
			}
		})
	}
}

// TestParseXrayResult_InvalidSpeed_Ignored verifies that unparseable speed
// values are discarded and default to zero.
func TestParseXrayResult_InvalidSpeed_Ignored(t *testing.T) {
	t.Parallel()

	res, err := parseXrayResult([]string{"1.2.3.4/32", "0", "", "1", "10ms", "garbage", "also-garbage"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	xr := res.(XrayResult)
	if xr.Download != 0 {
		t.Errorf("Download = %v, want 0 for unparseable value", xr.Download)
	}
	if xr.Upload != 0 {
		t.Errorf("Upload = %v, want 0 for unparseable value", xr.Upload)
	}
}

// TestXrayResult_RoundTrip ensures ToRecord and parseXrayResult are symmetric.
func TestXrayResult_RoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		original XrayResult
	}{
		{
			name: "IPv4 with speeds",
			original: XrayResult{
				BaseResult: probe.BaseResult{
					Target:  entryOf(netip.MustParseAddr("172.16.0.1")),
					Latency: 123 * time.Millisecond,
				},
				Download: speedtest.BitsPerSec(75_000_000),
				Upload:   speedtest.BitsPerSec(25_000_000),
			},
		},
		{
			name: "IPv6 connectivity only",
			original: XrayResult{
				BaseResult: probe.BaseResult{
					Target:  entryOf(netip.MustParseAddr("2001:db8::42")),
					Latency: 7 * time.Millisecond,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			parsed, err := parseXrayResult(tt.original.ToRecord())
			if err != nil {
				t.Fatalf("round-trip parse failed: %v", err)
			}

			got := parsed.(XrayResult)
			if got.Target.Key() != tt.original.Target.Key() {
				t.Errorf("Target = %q, want %q", got.Target.Key(), tt.original.Target.Key())
			}
			if got.Latency != tt.original.Latency {
				t.Errorf("Latency = %v, want %v", got.Latency, tt.original.Latency)
			}
			if got.Download != tt.original.Download {
				t.Errorf("Download = %v, want %v", got.Download, tt.original.Download)
			}
			if got.Upload != tt.original.Upload {
				t.Errorf("Upload = %v, want %v", got.Upload, tt.original.Upload)
			}
		})
	}
}

// TestSchema covers the schema fields and parser.
func TestSchema(t *testing.T) {
	t.Parallel()

	if Schema.Name != "Xray" {
		t.Errorf("Schema.Name = %q, want %q", Schema.Name, "Xray")
	}
	if Schema.Directory != "xray" {
		t.Errorf("Schema.Directory = %q, want %q", Schema.Directory, "xray")
	}
	if Schema.Parser == nil {
		t.Fatal("Schema.Parser is nil")
	}

	res, err := Schema.Parser([]string{"8.8.8.8/32", "0", "", "1", "15ms", "0", "0"})
	if err != nil {
		t.Fatalf("Schema.Parser error: %v", err)
	}
	xr := res.(XrayResult)
	if xr.Target.Addr() != netip.MustParseAddr("8.8.8.8") {
		t.Errorf("Addr() = %v, want 8.8.8.8", xr.Target.Addr())
	}
}
