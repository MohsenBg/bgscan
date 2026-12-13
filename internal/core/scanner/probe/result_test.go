package probe

import (
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/target"
)

// testResult embeds BaseResult and supplies the probe-specific ToRecord so
// it satisfies result.Result.
type testResult struct {
	BaseResult
}

func (testResult) ToRecord() []string { return nil }

// TestBaseResult checks the shared Result identity and score methods.
func TestBaseResult(t *testing.T) {
	t.Parallel()

	ipTarget := target.NewIPTarget(netip.MustParseAddr("1.2.3.4"), 443, "/login")
	domainTarget := target.NewDomainTarget("example.com", 8443, "/dns-query")

	if got, want := (BaseResult{Target: ipTarget}).Key(), ipTarget.Key(); got != want {
		t.Fatalf("Key() = %q, want %q", got, want)
	}
	if got, want := (BaseResult{Target: domainTarget}).KeyType(), target.KindDomain; got != want {
		t.Fatalf("KeyType() = %v, want %v", got, want)
	}

	r := testResult{BaseResult{Target: ipTarget, Latency: 10 * time.Millisecond}}
	same := testResult{BaseResult{Target: ipTarget}}
	diff := testResult{BaseResult{Target: target.NewIPTarget(netip.MustParseAddr("5.6.7.8"), 443, "/login")}}

	if !r.Equal(same) {
		t.Fatal("Equal() = false, want true for same target")
	}
	if r.Equal(diff) {
		t.Fatal("Equal() = true, want false for different target")
	}

	if got, want := r.Score(), 100.0; got != want {
		t.Fatalf("Score() = %v, want %v", got, want)
	}
	if got, want := (BaseResult{Latency: 500 * time.Microsecond}).Score(), 1000.0; got != want {
		t.Fatalf("sub-ms Score() = %v, want %v", got, want)
	}
}

// TestBaseResult_Host checks the display host includes port and URI.
func TestBaseResult_Host(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tgt  target.Target
		want string
	}{
		{"IPOnly", target.NewIPTarget(netip.MustParseAddr("1.2.3.4"), 0, ""), "1.2.3.4"},
		{"IPWithPortAndURI", target.NewIPTarget(netip.MustParseAddr("1.2.3.4"), 443, "/a"), "1.2.3.4:443/a"},
		{"Domain", target.NewDomainTarget("example.com", 0, ""), "example.com"},
		{"DomainWithPortAndURI", target.NewDomainTarget("example.com", 8443, "/q"), "example.com:8443/q"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := (BaseResult{Target: tt.tgt}).Host(); got != tt.want {
				t.Fatalf("Host() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestSplitResultRecord checks record length validation, target parsing, and
// the returned probe-specific fields.
func TestSplitResultRecord(t *testing.T) {
	t.Parallel()

	t.Run("IPRecord", func(t *testing.T) {
		t.Parallel()

		tgt, fields, err := SplitResultRecord(
			[]string{"1.2.3.4/32", "443", "/a", "1", "10ms", "3"},
			"TEST", 2,
		)
		if err != nil {
			t.Fatalf("SplitResultRecord() error = %v", err)
		}
		if got, want := tgt.Addr(), netip.MustParseAddr("1.2.3.4"); got != want {
			t.Fatalf("target Addr() = %v, want %v", got, want)
		}
		if got, want := tgt.Port(), uint16(443); got != want {
			t.Fatalf("target Port() = %d, want %d", got, want)
		}
		if len(fields) == 0 || fields[0] != "10ms" || fields[1] != "3" {
			t.Fatalf("fields = %v, want [10ms 3]", fields)
		}
	})

	t.Run("DomainRecord", func(t *testing.T) {
		t.Parallel()

		tgt, _, err := SplitResultRecord(
			[]string{"example.com", "8443", "/q", "1", "10ms"},
			"TEST", 1,
		)
		if err != nil {
			t.Fatalf("SplitResultRecord() error = %v", err)
		}
		if !tgt.IsDomain() || tgt.Domain() != "example.com" {
			t.Fatalf("target = %+v, want domain example.com", tgt)
		}
	})

	t.Run("ShortRecord", func(t *testing.T) {
		t.Parallel()

		_, _, err := SplitResultRecord([]string{"1.2.3.4/32", "0", "", "1"}, "TEST", 2)
		if err == nil {
			t.Fatal("expected error for short record, got nil")
		}
	})

	t.Run("CIDRRejected", func(t *testing.T) {
		t.Parallel()

		_, _, err := SplitResultRecord(
			[]string{"10.0.0.0/24", "0", "", "1", "10ms"},
			"TEST", 1,
		)
		if !errors.Is(err, target.ErrNotSingle) {
			t.Fatalf("SplitResultRecord() error = %v, want ErrNotSingle", err)
		}
	})
}
