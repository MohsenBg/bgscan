package engine

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
	"github.com/MohsenBg/bgscan/internal/logger"
)

type fakeResolver struct {
	mu    sync.Mutex
	addrs map[string][]netip.Addr
	err   error
	calls int
	hosts []string
}

func (f *fakeResolver) LookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls++
	f.hosts = append(f.hosts, host)
	if f.err != nil {
		return nil, f.err
	}
	return f.addrs[host], nil
}

func (f *fakeResolver) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// resolveProbe is a Probe with a configurable capability set for gate tests.
type resolveProbe struct {
	kinds probe.Kindset
}

func (resolveProbe) Init(context.Context) error  { return nil }
func (resolveProbe) Close() error                { return nil }
func (resolveProbe) Schema() result.ResultSchema { return result.ResultSchema{} }
func (p resolveProbe) Kinds() probe.Kindset      { return p.kinds }
func (resolveProbe) Run(context.Context, target.Target) (result.Result, error) {
	return nil, nil
}

func newGatePipeline(resolver Resolver) *pipeline {
	return &pipeline{ctx: context.Background(), resolver: resolver}
}

func newGateExecutor(kinds probe.Kindset) *stageExecutor {
	return &stageExecutor{stage: StageConfig{Probe: resolveProbe{kinds: kinds}}}
}

// TestIPAddrsToAddrs checks normalization, dedup, unmap, and invalid entries.
func TestIPAddrsToAddrs(t *testing.T) {
	t.Parallel()

	got := ipAddrsToAddrs([]net.IPAddr{
		{IP: net.ParseIP("1.2.3.4")},
		{IP: net.ParseIP("::ffff:1.2.3.4")}, // same address as 1.2.3.4 after unmap
		{IP: net.ParseIP("2001:db8::1")},
		{IP: net.ParseIP("1.2.3.4")},
		{IP: nil},
	})

	want := []netip.Addr{
		netip.MustParseAddr("1.2.3.4"),
		netip.MustParseAddr("2001:db8::1"),
	}

	if len(got) != len(want) {
		t.Fatalf("ipAddrsToAddrs() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ipAddrsToAddrs()[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

// TestPrepareTargets_IPOnlyProbe checks IP targets pass and unresolved
// domains fan out into resolved IP targets that keep the source domain.
func TestPrepareTargets_IPOnlyProbe(t *testing.T) {
	t.Parallel()

	wantAddrs := []netip.Addr{
		netip.MustParseAddr("93.184.216.34"),
		netip.MustParseAddr("2606:2800:220:1:248:1893:25c8:1946"),
	}
	resolver := &fakeResolver{addrs: map[string][]netip.Addr{
		"example.com": wantAddrs,
	}}
	p := newGatePipeline(resolver)
	exec := newGateExecutor(probe.AcceptIP)

	ipTarget := target.NewIPTarget(netip.MustParseAddr("1.2.3.4"), 443, "/a")
	got := p.prepareTargets(p.ctx, exec, ipTarget)
	if len(got) != 1 || got[0] != ipTarget {
		t.Fatalf("IP target = %v, want unchanged", got)
	}
	if resolver.callCount() != 0 {
		t.Fatal("resolver called for an IP target")
	}

	domainTarget := target.NewDomainTarget("example.com", 443, "/a")
	got = p.prepareTargets(p.ctx, exec, domainTarget)
	if len(got) != len(wantAddrs) {
		t.Fatalf("resolved targets = %d, want %d", len(got), len(wantAddrs))
	}
	for i, wantAddr := range wantAddrs {
		if !got[i].IsIP() || !got[i].IsResolved() || got[i].IsDomain() {
			t.Fatalf("resolved target %d: IsIP=%v IsResolved=%v IsDomain=%v, want true/true/false",
				i, got[i].IsIP(), got[i].IsResolved(), got[i].IsDomain())
		}
		if got[i].Addr() != wantAddr {
			t.Fatalf("target %d Addr() = %v, want %v", i, got[i].Addr(), wantAddr)
		}
		if got[i].Domain() != "example.com" {
			t.Fatalf("target %d Domain() = %q, want example.com", i, got[i].Domain())
		}
		if got[i].Port() != 443 || got[i].URI() != "/a" {
			t.Fatalf("target %d port/URI = %d/%q, want 443/%q", i, got[i].Port(), got[i].URI(), "/a")
		}
	}
	if resolver.callCount() != 1 || resolver.hosts[0] != "example.com" {
		t.Fatalf("resolver calls = %d hosts=%v, want 1/example.com", resolver.callCount(), resolver.hosts)
	}
}

// TestPrepareTargets_ResolveError checks failures are logged, counted, and
// dropped without stopping the stage.
func TestPrepareTargets_ResolveError(t *testing.T) {
	t.Parallel()

	resolver := &fakeResolver{err: errors.New("dns failure")}
	p := newGatePipeline(resolver)
	exec := newGateExecutor(probe.AcceptIP)

	got := p.prepareTargets(p.ctx, exec, target.NewDomainTarget("bad.example", 0, ""))
	if got != nil {
		t.Fatalf("prepareTargets() = %v, want nil on resolve error", got)
	}
	if exec.processed.Load() != 1 {
		t.Fatalf("processed = %d, want 1", exec.processed.Load())
	}
	if exec.errs.snapshot().Other != 1 {
		t.Fatalf("Other errors = %d, want 1", exec.errs.snapshot().Other)
	}
}

// TestPrepareTargets_EmptyResolveResult checks an empty address list is
// treated like a resolution failure.
func TestPrepareTargets_EmptyResolveResult(t *testing.T) {
	t.Parallel()

	resolver := &fakeResolver{addrs: map[string][]netip.Addr{}}
	p := newGatePipeline(resolver)
	exec := newGateExecutor(probe.AcceptIP)

	if got := p.prepareTargets(p.ctx, exec, target.NewDomainTarget("empty.example", 0, "")); got != nil {
		t.Fatalf("prepareTargets() = %v, want nil", got)
	}
	if exec.processed.Load() != 1 || exec.errs.snapshot().Other != 1 {
		t.Fatalf("processed=%d other=%d, want 1/1",
			exec.processed.Load(), exec.errs.snapshot().Other)
	}
}

// TestPrepareTargets_DomainProbeRejectsIP checks a domain-only probe drops IP
// targets without calling the resolver.
func TestPrepareTargets_DomainProbeRejectsIP(t *testing.T) {
	t.Parallel()

	resolver := &fakeResolver{}
	p := newGatePipeline(resolver)
	exec := newGateExecutor(probe.AcceptDomain)

	if got := p.prepareTargets(p.ctx, exec, target.NewIPTarget(netip.MustParseAddr("1.2.3.4"), 0, "")); got != nil {
		t.Fatalf("prepareTargets() = %v, want nil", got)
	}
	if resolver.callCount() != 0 {
		t.Fatal("resolver called for a rejected IP target")
	}
	if exec.processed.Load() != 1 || exec.errs.snapshot().Other != 1 {
		t.Fatalf("processed=%d other=%d, want 1/1",
			exec.processed.Load(), exec.errs.snapshot().Other)
	}
}

// TestPrepareTargets_BothKindsPasses checks a probe accepting both kinds gets
// domains untouched and never triggers resolution.
func TestPrepareTargets_BothKindsPasses(t *testing.T) {
	t.Parallel()

	resolver := &fakeResolver{}
	p := newGatePipeline(resolver)
	exec := newGateExecutor(probe.AcceptIP | probe.AcceptDomain)

	domainTarget := target.NewDomainTarget("example.com", 0, "")
	got := p.prepareTargets(p.ctx, exec, domainTarget)
	if len(got) != 1 || got[0] != domainTarget {
		t.Fatalf("prepareTargets() = %v, want unchanged domain", got)
	}
	if resolver.callCount() != 0 {
		t.Fatal("resolver called for a probe accepting domains")
	}
}

// TestPrepareInputFiltersAndResolves checks the streaming wrapper resolves
// domains and closes its output channel.
func TestPrepareInputFiltersAndResolves(t *testing.T) {
	t.Parallel()

	resolver := &fakeResolver{addrs: map[string][]netip.Addr{
		"example.com": {netip.MustParseAddr("93.184.216.34")},
	}}
	p := newGatePipeline(resolver)
	exec := newGateExecutor(probe.AcceptIP)

	in := make(chan target.Target, 2)
	in <- target.NewIPTarget(netip.MustParseAddr("1.2.3.4"), 0, "")
	in <- target.NewDomainTarget("example.com", 0, "")
	close(in)

	out := p.prepareInput(exec, in)

	var got []target.Target
	for tgt := range out {
		got = append(got, tgt)
	}

	if len(got) != 2 {
		t.Fatalf("prepared targets = %d, want 2", len(got))
	}
	if got[0].Addr() != netip.MustParseAddr("1.2.3.4") || got[0].IsResolved() {
		t.Fatalf("first target = %+v, want plain IP target", got[0])
	}
	if !got[1].IsIP() || !got[1].IsResolved() ||
		got[1].Addr() != netip.MustParseAddr("93.184.216.34") ||
		got[1].Domain() != "example.com" {
		t.Fatalf("second target = %+v, want resolved IP from example.com", got[1])
	}
}

// TestRunScanWithChain_StreamingResolvesDomains checks the streaming pipeline
// wiring: an IP-only probe gets a resolved target for a domain input row.
func TestRunScanWithChain_StreamingResolvesDomains(t *testing.T) {
	t.Parallel()

	domainPath := writeDomainFile(t, "example.com")
	resolver := &fakeResolver{addrs: map[string][]netip.Addr{
		"example.com": {netip.MustParseAddr("93.184.216.34")},
	}}

	prb := &mockProbe{}
	seen := make(chan target.Target, 2)
	prb.onRun = func(tgt target.Target) { seen <- tgt }

	err := RunScanWithChain(context.Background(), domainPath, ChainConfig{
		Mode:     ModeStreaming,
		Log:      logger.Discard(),
		Resolver: resolver,
		Stages: []StageConfig{
			{Workers: 1, Probe: prb, Writer: &mockWriter{}},
		},
	})
	if err != nil {
		t.Fatalf("RunScanWithChain() error = %v", err)
	}

	select {
	case tgt := <-seen:
		if !tgt.IsIP() || !tgt.IsResolved() || tgt.Addr() != netip.MustParseAddr("93.184.216.34") {
			t.Fatalf("probe got %+v, want resolved IP target", tgt)
		}
		if tgt.Domain() != "example.com" {
			t.Fatalf("probe target domain = %q, want example.com", tgt.Domain())
		}
	case <-time.After(time.Second):
		t.Fatal("probe was not called")
	}

	if resolver.callCount() != 1 {
		t.Fatalf("resolver calls = %d, want 1", resolver.callCount())
	}
}

func writeDomainFile(t *testing.T, domain string) string {
	t.Helper()

	path := t.TempDir() + "/domains.csv"
	if err := os.WriteFile(path, []byte(domain+",0,,1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
