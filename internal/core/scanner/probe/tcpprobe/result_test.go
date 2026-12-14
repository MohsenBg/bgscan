package tcpprobe

import (
	"net/netip"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// mustAddr parses an IP address string, failing the test if invalid.
func mustAddr(t *testing.T, s string) netip.Addr {
	t.Helper()

	ip, err := netip.ParseAddr(s)
	if err != nil {
		t.Fatalf("ParseAddr(%q) error = %v", s, err)
	}

	return ip
}

// mustTarget wraps an address in the single-address probe target.
func mustTarget(t *testing.T, s string) target.Target {
	t.Helper()
	return target.NewIPTarget(mustAddr(t, s), 0, "")
}

// TestSchema checks schema.
func TestSchema(t *testing.T) {
	t.Parallel()

	if Schema.Name != "TCP" {
		t.Fatalf("Schema.Name = %q, want %q", Schema.Name, "TCP")
	}
	if Schema.Directory != "tcp" {
		t.Fatalf("Schema.Directory = %q, want %q", Schema.Directory, "tcp")
	}
	if Schema.Parser == nil {
		t.Fatal("Schema.Parser is nil")
	}
}

// TestTCPResultKey checks tcp result key.
func TestTCPResultKey(t *testing.T) {
	t.Parallel()

	tgt := mustTarget(t, "192.0.2.10")
	r := TCPResult{BaseResult: probe.BaseResult{Target: tgt}}

	if got, want := r.Key(), tgt.Key(); got != want {
		t.Fatalf("Key() = %q, want %q", got, want)
	}
}

// TestTCPResultKeyType checks tcp result key type.
func TestTCPResultKeyType(t *testing.T) {
	t.Parallel()

	if got := (TCPResult{}).KeyType(); got != target.KindIP {
		t.Fatalf("KeyType() = %v, want %v", got, target.KindIP)
	}
}

// TestTCPResultEqual checks tcp result equal.
func TestTCPResultEqual(t *testing.T) {
	t.Parallel()

	r1 := TCPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "198.51.100.7")}}
	r2 := TCPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "198.51.100.7")}}
	r3 := TCPResult{BaseResult: probe.BaseResult{Target: mustTarget(t, "198.51.100.8")}}

	if !r1.Equal(r2) {
		t.Fatal("Equal() = false, want true for same target")
	}
	if r1.Equal(r3) {
		t.Fatal("Equal() = true, want false for different target")
	}
}

// TestTCPResultToRecord checks tcp result to record.
func TestTCPResultToRecord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   TCPResult
		want []string
	}{
		{
			name: "full values",
			in: TCPResult{
				BaseResult: probe.BaseResult{
					Target:  target.NewIPTarget(mustAddr(t, "203.0.113.5"), 443, ""),
					Latency: 23 * time.Millisecond,
				},
				ResolvedFrom: "198.51.100.9",
				Tries:        4,
			},
			want: []string{"203.0.113.5/32", "443", "", "1", "23.00ms", "198.51.100.9", "4"},
		},
		{
			name: "empty resolvedFrom becomes dash",
			in: TCPResult{
				BaseResult: probe.BaseResult{
					Target:  mustTarget(t, "203.0.113.6"),
					Latency: 50 * time.Millisecond,
				},
				Tries: 2,
			},
			want: []string{"203.0.113.6/32", "0", "", "1", "50.00ms", "-", "2"},
		},
		{
			name: "zero tries defaults to one",
			in: TCPResult{
				BaseResult: probe.BaseResult{
					Target:  target.NewIPTarget(mustAddr(t, "203.0.113.7"), 80, ""),
					Latency: 75 * time.Millisecond,
				},
				Tries: 0,
			},
			want: []string{"203.0.113.7/32", "80", "", "1", "75.00ms", "-", "1"},
		},
	}

	for _, tt := range tests {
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

// TestTCPResultScore checks tcp result score.
func TestTCPResultScore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		latency time.Duration
		want    float64
	}{
		{"1ms", 1 * time.Millisecond, 1000},
		{"10ms", 10 * time.Millisecond, 100},
		{"sub-millisecond is clamped to 1ms", 500 * time.Microsecond, 1000},
		{"zero is clamped to 1ms", 0, 1000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := TCPResult{BaseResult: probe.BaseResult{Latency: tt.latency}}
			if got := r.Score(); got != tt.want {
				t.Fatalf("Score() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestParseTCPResult verifies parsing of the target, measurements, and
// invalid or edge-case inputs.
func TestParseTCPResult(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		record    []string
		want      TCPResult
		wantError bool
	}{
		{
			name:   "valid resolved record",
			record: []string{"192.0.2.1", "8443", "/probe", "1", "25ms", "93.184.216.34", "3"},
			want: TCPResult{
				BaseResult: probe.BaseResult{
					Target:  target.NewIPTarget(netip.MustParseAddr("192.0.2.1"), 8443, "/probe"),
					Latency: 25 * time.Millisecond,
				},
				ResolvedFrom: "93.184.216.34",
				Tries:        3,
			},
		},
		{
			name:   "record with dash resolvedFrom",
			record: []string{"192.0.2.2", "0", "", "1", "40ms", "-", "1"},
			want: TCPResult{
				BaseResult: probe.BaseResult{
					Target:  mustTarget(t, "192.0.2.2"),
					Latency: 40 * time.Millisecond,
				},
				Tries: 1,
			},
		},
		{
			name:   "latency rounded to nearest millisecond",
			record: []string{"192.0.2.4", "22", "", "1", "1500us", "-", "1"},
			want: TCPResult{
				BaseResult: probe.BaseResult{
					Target:  target.NewIPTarget(mustAddr(t, "192.0.2.4"), 22, ""),
					Latency: 2 * time.Millisecond,
				},
				Tries: 1,
			},
		},
		{
			name:   "latency minimum one millisecond",
			record: []string{"192.0.2.5", "53", "", "1", "100us", "-", "1"},
			want: TCPResult{
				BaseResult: probe.BaseResult{
					Target:  target.NewIPTarget(mustAddr(t, "192.0.2.5"), 53, ""),
					Latency: 1 * time.Millisecond,
				},
				Tries: 1,
			},
		},
		{
			name:   "zero tries coerced to one",
			record: []string{"192.0.2.6", "8080", "", "1", "18ms", "-", "0"},
			want: TCPResult{
				BaseResult: probe.BaseResult{
					Target:  target.NewIPTarget(mustAddr(t, "192.0.2.6"), 8080, ""),
					Latency: 18 * time.Millisecond,
				},
				Tries: 1,
			},
		},
		{name: "too few fields", record: []string{"192.0.2.7", "10ms"}, wantError: true},
		{name: "missing tries", record: []string{"192.0.2.7", "0", "", "1", "10ms", "-"}, wantError: true},
		{name: "invalid ip", record: []string{"not-an-ip", "0", "", "1", "10ms", "-", "1"}, wantError: true},
		{name: "invalid latency", record: []string{"192.0.2.8", "0", "", "1", "not-a-duration", "-", "1"}, wantError: true},
		{name: "invalid tries", record: []string{"192.0.2.9", "0", "", "1", "10ms", "-", "bad"}, wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseTCPResult(tt.record)
			if tt.wantError {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseTCPResult() error = %v", err)
			}

			res, ok := got.(TCPResult)
			if !ok {
				t.Fatalf("parseTCPResult() type = %T, want TCPResult", got)
			}

			if res.Target.Key() != tt.want.Target.Key() {
				t.Fatalf("Target = %v, want %v", res.Target.Key(), tt.want.Target.Key())
			}
			if res.Latency != tt.want.Latency {
				t.Fatalf("Latency = %v, want %v", res.Latency, tt.want.Latency)
			}
			if res.ResolvedFrom != tt.want.ResolvedFrom {
				t.Fatalf("ResolvedFrom = %q, want %q", res.ResolvedFrom, tt.want.ResolvedFrom)
			}
			if res.Tries != tt.want.Tries {
				t.Fatalf("Tries = %d, want %d", res.Tries, tt.want.Tries)
			}
		})
	}
}
