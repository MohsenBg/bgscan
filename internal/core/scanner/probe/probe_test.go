package probe

import (
	"context"
	"net/netip"
	"testing"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// TestKindset checks the IP/Domain queries on capability bitmasks.
func TestKindset(t *testing.T) {
	t.Parallel()

	ipOnly := AcceptIP
	if !ipOnly.IP() || ipOnly.Domain() {
		t.Fatalf("AcceptIP.IP()=%v Domain()=%v, want true/false", ipOnly.IP(), ipOnly.Domain())
	}

	both := AcceptIP | AcceptDomain
	if !both.IP() || !both.Domain() {
		t.Fatalf("both.IP()=%v Domain()=%v, want true/true", both.IP(), both.Domain())
	}

	var none Kindset
	if none.IP() || none.Domain() {
		t.Fatalf("zero Kindset.IP()=%v Domain()=%v, want false/false", none.IP(), none.Domain())
	}
}

// TestAccepts checks acceptance across IP, unresolved-domain, and
// resolved-domain targets.
func TestAccepts(t *testing.T) {
	t.Parallel()

	ipTarget := target.NewIPTarget(netip.MustParseAddr("1.2.3.4"), 0, "")
	domainTarget := target.NewDomainTarget("example.com", 0, "")
	resolvedTarget := domainTarget.WithAddr(netip.MustParseAddr("93.184.216.34"))

	tests := []struct {
		name  string
		kinds Kindset
		tgt   target.Target
		want  bool
	}{
		{"IPOnly/IP", AcceptIP, ipTarget, true},
		{"IPOnly/UnresolvedDomain", AcceptIP, domainTarget, false},
		{"IPOnly/ResolvedDomain", AcceptIP, resolvedTarget, true},
		{"DomainOnly/IP", AcceptDomain, ipTarget, false},
		{"DomainOnly/UnresolvedDomain", AcceptDomain, domainTarget, true},
		{"DomainOnly/ResolvedDomain", AcceptDomain, resolvedTarget, true},
		{"Both/IP", AcceptIP | AcceptDomain, ipTarget, true},
		{"Both/UnresolvedDomain", AcceptIP | AcceptDomain, domainTarget, true},
		{"Both/ResolvedDomain", AcceptIP | AcceptDomain, resolvedTarget, true},
		{"None/IP", 0, ipTarget, false},
		{"None/UnresolvedDomain", 0, domainTarget, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Accepts(tt.kinds, tt.tgt); got != tt.want {
				t.Fatalf("Accepts(%v, %v) = %v, want %v", tt.kinds, tt.tgt, got, tt.want)
			}
		})
	}
}

// TestProbeInterfaceShape is a compile-time reminder that Probe is not generic.
var _ Probe = (*shapeCheck)(nil)

type shapeCheck struct{}

func (shapeCheck) Init(context.Context) error { return nil }
func (shapeCheck) Kinds() Kindset             { return AcceptIP }
func (shapeCheck) Run(context.Context, target.Target) (result.Result, error) {
	return nil, nil
}
func (shapeCheck) Schema() result.ResultSchema { return result.ResultSchema{} }
func (shapeCheck) Close() error                { return nil }
