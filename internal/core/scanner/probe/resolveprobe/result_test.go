package resolveprobe

import (
	"net/netip"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// entryOf wraps an address in the single-address probe target.
func entryOf(addr netip.Addr) target.Target {
	return target.NewIPTarget(addr, 0, "")
}

// mustAddr parses an IP address string, failing the test if invalid.
func mustAddr(t *testing.T, s string) netip.Addr {
	t.Helper()

	ip, err := netip.ParseAddr(s)
	if err != nil {
		t.Fatalf("ParseAddr(%q) error = %v", s, err)
	}

	return ip
}

// TestSchema checks schema.
func TestSchema(t *testing.T) {
	t.Parallel()

	if Schema.Name != "DNSResolver" {
		t.Fatalf("Schema.Name = %q, want %q", Schema.Name, "DNSResolver")
	}

	if Schema.Directory != "dns_resolver" {
		t.Fatalf("Schema.Directory = %q, want %q", Schema.Directory, "dns_resolver")
	}

	if Schema.Parser == nil {
		t.Fatal("Schema.Parser is nil")
	}
}

// TestResolverResultKey checks resolver result key.
func TestResolverResultKey(t *testing.T) {
	t.Parallel()

	r := ResolverResult{
		BaseResult: probe.BaseResult{Target: entryOf(mustAddr(t, "192.0.2.10"))},
	}

	if got := r.Key(); got != "192.0.2.10/32:0:" {
		t.Fatalf("Key() = %q, want %q", got, "192.0.2.10/32:0:")
	}
}

// TestResolverResultKeyType checks resolver result key type.
func TestResolverResultKeyType(t *testing.T) {
	t.Parallel()

	r := ResolverResult{}

	if got := r.KeyType(); got != target.KindIP {
		t.Fatalf("KeyType() = %v, want %v", got, target.KindIP)
	}
}

// TestResolverResultEqual checks resolver result equal.
func TestResolverResultEqual(t *testing.T) {
	t.Parallel()

	r1 := ResolverResult{BaseResult: probe.BaseResult{Target: entryOf(mustAddr(t, "198.51.100.7"))}}
	r2 := ResolverResult{BaseResult: probe.BaseResult{Target: entryOf(mustAddr(t, "198.51.100.7"))}}
	r3 := ResolverResult{BaseResult: probe.BaseResult{Target: entryOf(mustAddr(t, "198.51.100.8"))}}

	if !r1.Equal(r2) {
		t.Fatal("Equal() = false, want true for same IP")
	}

	if r1.Equal(r3) {
		t.Fatal("Equal() = true, want false for different IP")
	}
}

// TestResolverResultToRecord checks resolver result to record.
func TestResolverResultToRecord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   ResolverResult
		want []string
	}{
		{
			name: "dpi passed",
			in: ResolverResult{
				BaseResult: probe.BaseResult{
					Target:  entryOf(mustAddr(t, "203.0.113.1")),
					Latency: 25 * time.Millisecond,
				},
				RecordType: "A",
				Tries:      3,
				Rcode:      0,
				DPIChecked: true,
			},
			want: []string{"203.0.113.1/32", "0", "", "1", "25.00ms", "A", "3", "0", "passed"},
		},
		{
			name: "dpi skipped",
			in: ResolverResult{
				BaseResult: probe.BaseResult{
					Target:  entryOf(mustAddr(t, "203.0.113.2")),
					Latency: 40 * time.Millisecond,
				},
				RecordType: "AAAA",
				Tries:      1,
				Rcode:      3,
				DPIChecked: false,
			},
			want: []string{"203.0.113.2/32", "0", "", "1", "40.00ms", "AAAA", "1", "3", "skipped"},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.in.ToRecord()
			if len(got) != len(tt.want) {
				t.Fatalf("len(ToRecord()) = %d, want %d", len(got), len(tt.want))
			}

			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("ToRecord()[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

// TestResolverResultScore checks resolver result score.
func TestResolverResultScore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   ResolverResult
		want float64
	}{
		{
			name: "1ms",
			in: ResolverResult{
				BaseResult: probe.BaseResult{Latency: 1 * time.Millisecond},
			},
			want: 1000,
		},
		{
			name: "10ms",
			in: ResolverResult{
				BaseResult: probe.BaseResult{Latency: 10 * time.Millisecond},
			},
			want: 100,
		},
		{
			name: "sub-millisecond clamped to 1ms",
			in: ResolverResult{
				BaseResult: probe.BaseResult{Latency: 500 * time.Microsecond},
			},
			want: 1000,
		},
		{
			name: "zero clamped to 1ms",
			in: ResolverResult{
				BaseResult: probe.BaseResult{Latency: 0},
			},
			want: 1000,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.in.Score()
			if got != tt.want {
				t.Fatalf("Score() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestParseResolverResult checks parse resolver result.
func TestParseResolverResult(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		record    []string
		want      ResolverResult
		wantError bool
	}{
		{
			name:   "valid full record dpi passed",
			record: []string{"192.0.2.1/32", "0", "", "1", "25ms", "A", "3", "0", "passed"},
			want: ResolverResult{
				BaseResult: probe.BaseResult{
					Target:  entryOf(mustAddr(t, "192.0.2.1")),
					Latency: 25 * time.Millisecond,
				},
				RecordType: "A",
				Tries:      3,
				Rcode:      0,
				DPIChecked: true,
			},
		},
		{
			name:   "valid full record dpi skipped",
			record: []string{"192.0.2.2/32", "0", "", "1", "40ms", "AAAA", "2", "3", "skipped"},
			want: ResolverResult{
				BaseResult: probe.BaseResult{
					Target:  entryOf(mustAddr(t, "192.0.2.2")),
					Latency: 40 * time.Millisecond,
				},
				RecordType: "AAAA",
				Tries:      2,
				Rcode:      3,
				DPIChecked: false,
			},
		},
		{
			name:      "legacy record rejected",
			record:    []string{"192.0.2.3/32", "0", "", "1", "12ms"},
			wantError: true,
		},
		{
			name:   "latency rounded to nearest millisecond",
			record: []string{"192.0.2.4/32", "0", "", "1", "1500us", "A", "1", "0", "passed"},
			want: ResolverResult{
				BaseResult: probe.BaseResult{
					Target:  entryOf(mustAddr(t, "192.0.2.4")),
					Latency: 2 * time.Millisecond,
				},
				RecordType: "A",
				Tries:      1,
				Rcode:      0,
				DPIChecked: true,
			},
		},
		{
			name:   "latency minimum one millisecond",
			record: []string{"192.0.2.5/32", "0", "", "1", "100us", "TXT", "1", "0", "skipped"},
			want: ResolverResult{
				BaseResult: probe.BaseResult{
					Target:  entryOf(mustAddr(t, "192.0.2.5")),
					Latency: 1 * time.Millisecond,
				},
				RecordType: "TXT",
				Tries:      1,
				Rcode:      0,
				DPIChecked: false,
			},
		},
		{
			name:   "tries zero coerced to one",
			record: []string{"192.0.2.6/32", "0", "", "1", "18ms", "MX", "0", "2", "passed"},
			want: ResolverResult{
				BaseResult: probe.BaseResult{
					Target:  entryOf(mustAddr(t, "192.0.2.6")),
					Latency: 18 * time.Millisecond,
				},
				RecordType: "MX",
				Tries:      1,
				Rcode:      2,
				DPIChecked: true,
			},
		},
		{
			name:      "target without measurements",
			record:    []string{"192.0.2.7/32", "0", "", "1"},
			wantError: true,
		},
		{
			name:      "invalid ip",
			record:    []string{"not-an-ip", "0", "", "1", "10ms", "A", "1", "0", "passed"},
			wantError: true,
		},
		{
			name:      "invalid latency",
			record:    []string{"192.0.2.8/32", "0", "", "1", "not-a-duration", "A", "1", "0", "passed"},
			wantError: true,
		},
		{
			name:      "invalid tries",
			record:    []string{"192.0.2.9/32", "0", "", "1", "10ms", "A", "bad", "0", "passed"},
			wantError: true,
		},
		{
			name:      "invalid rcode",
			record:    []string{"192.0.2.10/32", "0", "", "1", "10ms", "A", "1", "bad", "passed"},
			wantError: true,
		},
		{
			name:   "unknown dpi string treated as false",
			record: []string{"192.0.2.11/32", "0", "", "1", "11ms", "AAAA", "1", "0", "unknown"},
			want: ResolverResult{
				BaseResult: probe.BaseResult{
					Target:  entryOf(mustAddr(t, "192.0.2.11")),
					Latency: 11 * time.Millisecond,
				},
				RecordType: "AAAA",
				Tries:      1,
				Rcode:      0,
				DPIChecked: false,
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseResolverResult(tt.record)
			if tt.wantError {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("parseResolverResult() error = %v", err)
			}

			res, ok := got.(ResolverResult)
			if !ok {
				t.Fatalf("parseResolverResult() type = %T, want ResolverResult", got)
			}

			if res.Target.Addr() != tt.want.Target.Addr() {
				t.Fatalf("IP = %v, want %v", res.Target.Addr(), tt.want.Target.Addr())
			}
			if res.Latency != tt.want.Latency {
				t.Fatalf("Latency = %v, want %v", res.Latency, tt.want.Latency)
			}
			if res.RecordType != tt.want.RecordType {
				t.Fatalf("RecordType = %q, want %q", res.RecordType, tt.want.RecordType)
			}
			if res.Tries != tt.want.Tries {
				t.Fatalf("Tries = %d, want %d", res.Tries, tt.want.Tries)
			}
			if res.Rcode != tt.want.Rcode {
				t.Fatalf("Rcode = %d, want %d", res.Rcode, tt.want.Rcode)
			}
			if res.DPIChecked != tt.want.DPIChecked {
				t.Fatalf("DPIChecked = %v, want %v", res.DPIChecked, tt.want.DPIChecked)
			}
		})
	}
}

// TestParseResolverResultLegacy checks parse resolver result legacy.
func TestParseResolverResultLegacy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		record    []string
		wantError bool
	}{
		{
			name:      "legacy valid record rejected",
			record:    []string{"198.51.100.1/32", "0", "", "1", "9ms"},
			wantError: true,
		},
		{
			name:      "legacy latency rounded up and clamped rejected",
			record:    []string{"198.51.100.2/32", "0", "", "1", "100us"},
			wantError: true,
		},
		{
			name:      "legacy invalid ip",
			record:    []string{"bad-ip", "0", "", "1", "9ms"},
			wantError: true,
		},
		{
			name:      "legacy invalid latency",
			record:    []string{"198.51.100.3/32", "0", "", "1", "bad-duration"},
			wantError: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseResolverResult(tt.record)
			if tt.wantError {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("parseResolverResult() error = %v", err)
			}

			_ = got.(ResolverResult)
		})
	}
}
