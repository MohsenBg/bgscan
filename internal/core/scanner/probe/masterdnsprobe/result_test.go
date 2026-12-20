package masterdnsprobe

import (
	"net/netip"
	"reflect"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// entryOf wraps an address in the single-address row a probe now receives.
func entryOf(addr netip.Addr) target.Target {
	return target.NewIPTarget(addr, 0, "")
}

// TestMasterDNSResult_KeyAndType checks master dns result key and type.
func TestMasterDNSResult_KeyAndType(t *testing.T) {
	r := MasterDNSResult{BaseResult: probe.BaseResult{Target: entryOf(netip.MustParseAddr("1.2.3.4"))}}

	if got := r.Key(); got != "1.2.3.4/32:0:" {
		t.Errorf("Key() = %q, want 1.2.3.4/32:0:", got)
	}
	if got := r.KeyType(); got != target.KindIP {
		t.Errorf("KeyType() = %v, want %v", got, target.KindIP)
	}
}

// TestMasterDNSResult_Equal checks master dns result equal.
func TestMasterDNSResult_Equal(t *testing.T) {
	base := MasterDNSResult{BaseResult: probe.BaseResult{Target: entryOf(netip.MustParseAddr("8.8.8.8"))}}

	if !base.Equal(MasterDNSResult{BaseResult: probe.BaseResult{Target: entryOf(netip.MustParseAddr("8.8.8.8")), Latency: time.Second}}) {
		t.Error("same IP should be equal")
	}
	if base.Equal(MasterDNSResult{BaseResult: probe.BaseResult{Target: entryOf(netip.MustParseAddr("1.1.1.1"))}}) {
		t.Error("different IP should not be equal")
	}
}

// TestMasterDNSResult_ToRecord checks master dns result to record.
func TestMasterDNSResult_ToRecord(t *testing.T) {
	r := MasterDNSResult{
		BaseResult: probe.BaseResult{

			Target: entryOf(netip.MustParseAddr("2001:db8::1")).WithPort(20010),

			Latency: 1500 * time.Millisecond,
		},
		Enc: dns.EncChaCha20,
	}

	want := []string{"2001:db8::1/128", "20010", "", "1", "1.50s", "ChaCha20"}

	if got := r.ToRecord(); !reflect.DeepEqual(got, want) {
		t.Errorf("ToRecord() = %#v, want %#v", got, want)
	}
}

// TestMasterDNSResult_Score checks master dns result score.
func TestMasterDNSResult_Score(t *testing.T) {
	tests := []struct {
		latency time.Duration
		want    float64
	}{
		{100 * time.Millisecond, 10},
		{0, 1000},
		{-time.Second, 1000},
	}

	for _, tt := range tests {
		got := MasterDNSResult{Latency: tt.latency}.Score()
		if got != tt.want {
			t.Errorf("Score(%v) = %v, want %v", tt.latency, got, tt.want)
		}
	}
}

// TestParseMasterDNSResult checks parse master dns result.
func TestParseMasterDNSResult(t *testing.T) {
	ip := "1.2.3.4/32"

	tests := []struct {
		name    string
		record  []string
		want    MasterDNSResult
		wantErr bool
	}{
		{
			name:   "full record",
			record: []string{ip, "20010", "", "1", "250ms", "AES-128-GCM"},
			want: MasterDNSResult{
				BaseResult: probe.BaseResult{

					Target: entryOf(netip.MustParseAddr("1.2.3.4")).WithPort(20010),

					Latency: 250 * time.Millisecond,
				},
				Enc: dns.EncAES128GCM,
			},
		},
		{
			name:   "port only",
			record: []string{ip, "1234", "", "1", "250ms", "XOR"},
			want: MasterDNSResult{
				BaseResult: probe.BaseResult{

					Target: entryOf(netip.MustParseAddr("1.2.3.4")).WithPort(1234),

					Latency: 250 * time.Millisecond,
				},
				Enc: dns.EncXOR,
			},
		},
		{
			name:    "legacy record rejected",
			record:  []string{ip, "0", "", "1", "1.50s"},
			wantErr: true,
		},
		{
			name:    "too short",
			record:  []string{ip, "0", "", "1"},
			wantErr: true,
		},
		{
			name:    "bad ip",
			record:  []string{"not-an-ip", "0", "", "1", "250ms", "XOR"},
			wantErr: true,
		},
		{
			name:    "bad latency",
			record:  []string{ip, "0", "", "1", "soon", "XOR"},
			wantErr: true,
		},
		{
			name:    "bad port",
			record:  []string{ip, "port", "", "1", "250ms", "XOR"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseMasterDNSResult(tt.record)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseMasterDNSResult(%v) = %#v, want error", tt.record, got)
				}
				return
			}

			if err != nil {
				t.Fatalf("parseMasterDNSResult(%v) error = %v", tt.record, err)
			}

			if got != result.Result(tt.want) {
				t.Errorf("parseMasterDNSResult(%v) = %#v, want %#v", tt.record, got, tt.want)
			}
		})
	}
}

// TestMasterDNSResult_ParseRoundTrip checks master dns result parse round trip.
func TestMasterDNSResult_ParseRoundTrip(t *testing.T) {
	original := MasterDNSResult{
		BaseResult: probe.BaseResult{

			Target: entryOf(netip.MustParseAddr("5.6.7.8")).WithPort(20100),

			Latency: 321 * time.Millisecond,
		},
		Enc: dns.EncAES256GCM,
	}

	parsed, err := parseMasterDNSResult(original.ToRecord())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if parsed != result.Result(original) {
		t.Errorf("round trip = %#v, want %#v", parsed, original)
	}
}
