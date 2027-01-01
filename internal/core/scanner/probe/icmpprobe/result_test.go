package icmpprobe

import (
	"net/netip"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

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

// TestICMPResult_Key checks icmp result key.
func TestICMPResult_Key(t *testing.T) {
	t.Parallel()

	r := ICMPResult{
		BaseResult: probe.BaseResult{Target: mustTarget(t, "1.2.3.4")},
	}

	if got, want := r.Key(), mustTarget(t, "1.2.3.4").Key(); got != want {
		t.Fatalf("Key() = %q, want %q", got, want)
	}
}

// TestICMPResult_KeyType checks icmp result key type.
func TestICMPResult_KeyType(t *testing.T) {
	t.Parallel()

	if got := (ICMPResult{}).KeyType(); got != target.KindIP {
		t.Fatalf("KeyType() = %v, want %v", got, target.KindIP)
	}
}

// TestICMPResult_Equal checks icmp result equal.
func TestICMPResult_Equal(t *testing.T) {
	t.Parallel()

	base := ICMPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "8.8.8.8")}}
	same := ICMPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "8.8.8.8")}}
	diff := ICMPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "1.1.1.1")}}

	if !base.Equal(same) {
		t.Fatal("Equal() = false, want true for same IP")
	}
	if base.Equal(diff) {
		t.Fatal("Equal() = true, want false for different IP")
	}
}

// TestICMPResult_ToRecord checks icmp result to record.
func TestICMPResult_ToRecord(t *testing.T) {
	t.Parallel()

	r := ICMPResult{
		BaseResult: probe.BaseResult{
			Target:  mustTarget(t, "192.0.2.1"),
			Latency: 25 * time.Millisecond,
		},
		ResolvedFrom: "example.com",
		Tries:        3,
		Mode:         "raw",
	}

	got := r.ToRecord()
	want := []string{
		"192.0.2.1/32",
		"0",
		"",
		"1",
		"25.00ms",
		"example.com",
		"3",
		"raw",
	}

	if len(got) != len(want) {
		t.Fatalf("len(ToRecord()) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ToRecord()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestICMPResult_ToRecord_DefaultTries checks icmp result to record default tries.
func TestICMPResult_ToRecord_DefaultTries(t *testing.T) {
	t.Parallel()

	r := ICMPResult{
		BaseResult: probe.BaseResult{
			Target:  mustTarget(t, "192.0.2.2"),
			Latency: 10 * time.Millisecond,
		},
		Tries: 0,
		Mode:  "udp",
	}

	got := r.ToRecord()
	want := []string{
		"192.0.2.2/32",
		"0",
		"",
		"1",
		"10.00ms",
		"-",
		"1",
		"udp",
	}

	if len(got) != len(want) {
		t.Fatalf("len(ToRecord()) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ToRecord()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestICMPResult_Score checks icmp result score.
func TestICMPResult_Score(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		latency time.Duration
		want    float64
	}{
		{"1ms", 1 * time.Millisecond, 1000.0},
		{"10ms", 10 * time.Millisecond, 100.0},
		{"250ms", 250 * time.Millisecond, 4.0},
		{"sub-millisecond clamps to 1ms", 500 * time.Microsecond, 1000.0},
		{"zero clamps to 1ms", 0, 1000.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := ICMPResult{BaseResult: probe.BaseResult{Latency: tt.latency}}
			if got := r.Score(); got != tt.want {
				t.Fatalf("Score() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestParseICMPResult_MinimalRecord checks parse icmp result minimal record.
func TestParseICMPResult_MinimalRecord(t *testing.T) {
	t.Parallel()

	rec := []string{"203.0.113.10", "0", "", "1", "23ms", "-", "1", ""}

	got, err := parseICMPResult(rec)
	if err != nil {
		t.Fatalf("parseICMPResult() error = %v", err)
	}

	r, ok := got.(ICMPResult)
	if !ok {
		t.Fatalf("parseICMPResult() type = %T, want ICMPResult", got)
	}
	if r.Target.Addr() != mustAddr(t, "203.0.113.10") {
		t.Fatalf("Target.Addr() = %v, want %v", r.Target.Addr(), mustAddr(t, "203.0.113.10"))
	}
	if r.Latency != 23*time.Millisecond {
		t.Fatalf("Latency = %v, want %v", r.Latency, 23*time.Millisecond)
	}
	if r.ResolvedFrom != "" {
		t.Fatalf("ResolvedFrom = %q, want empty", r.ResolvedFrom)
	}
	if r.Tries != 1 {
		t.Fatalf("Tries = %d, want %d", r.Tries, 1)
	}
	if r.Mode != "" {
		t.Fatalf("Mode = %q, want empty string", r.Mode)
	}
}

// TestParseICMPResult_FullRecord checks parse icmp result full record.
func TestParseICMPResult_FullRecord(t *testing.T) {
	t.Parallel()

	rec := []string{"203.0.113.11", "0", "", "1", "42ms", "example.com", "4", "udp"}

	got, err := parseICMPResult(rec)
	if err != nil {
		t.Fatalf("parseICMPResult() error = %v", err)
	}

	r := got.(ICMPResult)
	if r.Target.Addr() != mustAddr(t, "203.0.113.11") {
		t.Fatalf("Target.Addr() = %v, want %v", r.Target.Addr(), mustAddr(t, "203.0.113.11"))
	}
	if r.Latency != 42*time.Millisecond || r.ResolvedFrom != "example.com" || r.Tries != 4 || r.Mode != "udp" {
		t.Fatalf("parsed = %+v, want latency=42ms resolved=example.com tries=4 mode=udp", r)
	}
}

// TestParseICMPResult_RoundsLatencyToMilliseconds checks latency rounding.
func TestParseICMPResult_RoundsLatencyToMilliseconds(t *testing.T) {
	t.Parallel()

	rec := []string{"203.0.113.12", "0", "", "1", "1500us", "-", "1", ""}

	got, err := parseICMPResult(rec)
	if err != nil {
		t.Fatalf("parseICMPResult() error = %v", err)
	}
	if r := got.(ICMPResult); r.Latency != 2*time.Millisecond {
		t.Fatalf("Latency = %v, want %v", r.Latency, 2*time.Millisecond)
	}
}

// TestParseICMPResult_MinimumLatencyIsOneMillisecond checks the 1ms floor.
func TestParseICMPResult_MinimumLatencyIsOneMillisecond(t *testing.T) {
	t.Parallel()

	rec := []string{"203.0.113.13", "0", "", "1", "200us", "-", "1", ""}

	got, err := parseICMPResult(rec)
	if err != nil {
		t.Fatalf("parseICMPResult() error = %v", err)
	}
	if r := got.(ICMPResult); r.Latency != 1*time.Millisecond {
		t.Fatalf("Latency = %v, want %v", r.Latency, 1*time.Millisecond)
	}
}

// TestParseICMPResult_TriesMinimumIsOne checks the tries floor.
func TestParseICMPResult_TriesMinimumIsOne(t *testing.T) {
	t.Parallel()

	for _, tries := range []string{"0", "-3"} {
		rec := []string{"203.0.113.14", "0", "", "1", "5ms", "-", tries, "raw"}

		got, err := parseICMPResult(rec)
		if err != nil {
			t.Fatalf("parseICMPResult(tries=%s) error = %v", tries, err)
		}
		if r := got.(ICMPResult); r.Tries != 1 {
			t.Fatalf("Tries = %d, want 1", r.Tries)
		}
	}
}

// TestParseICMPResult_InvalidRecords checks malformed records are rejected.
func TestParseICMPResult_InvalidRecords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		rec  []string
	}{
		{"zero fields", []string{}},
		{"short record", []string{"203.0.113.10", "0", "", "1", "10ms"}},
		{"old fixed layout rejected", []string{"203.0.113.15", "0", "", "1", "10ms", "1", "raw"}},
		{"invalid latency", []string{"203.0.113.16", "0", "", "1", "not-a-duration", "-", "1", ""}},
		{"invalid tries", []string{"203.0.113.17", "0", "", "1", "10ms", "-", "NaN", "udp"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got, err := parseICMPResult(tt.rec); err == nil {
				t.Fatalf("expected error, got result = %#v", got)
			}
		})
	}
}

// TestSchema checks schema.
func TestSchema(t *testing.T) {
	t.Parallel()

	if Schema.Name != "ICMP" {
		t.Fatalf("Schema.Name = %q, want %q", Schema.Name, "ICMP")
	}
	if Schema.Directory != "icmp" {
		t.Fatalf("Schema.Directory = %q, want %q", Schema.Directory, "icmp")
	}
	if Schema.Parser == nil {
		t.Fatal("Schema.Parser is nil")
	}
}

// TestSchemaParser checks schema parser.
func TestSchemaParser(t *testing.T) {
	t.Parallel()

	got, err := Schema.Parser([]string{"198.51.100.20", "0", "", "1", "8ms", "-", "2", "raw"})
	if err != nil {
		t.Fatalf("Schema.Parser() error = %v", err)
	}

	r, ok := got.(ICMPResult)
	if !ok {
		t.Fatalf("Schema.Parser() type = %T, want ICMPResult", got)
	}
	if r.Target.Addr() != mustAddr(t, "198.51.100.20") {
		t.Fatalf("Target.Addr() = %v, want %v", r.Target.Addr(), mustAddr(t, "198.51.100.20"))
	}
	if r.Latency != 8*time.Millisecond || r.ResolvedFrom != "" || r.Tries != 2 || r.Mode != "raw" {
		t.Fatalf("parsed = %+v, want latency=8ms resolved empty tries=2 mode=raw", r)
	}
}

// TestICMPResult_ImplementsResult checks icmp result implements result.
func TestICMPResult_ImplementsResult(t *testing.T) {
	t.Parallel()

	var _ result.Result = ICMPResult{}
}
