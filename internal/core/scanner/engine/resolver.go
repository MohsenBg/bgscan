package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"

	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// errTargetKindNotAccepted is logged when a stage's probe cannot accept a
// target and no resolution path applies.
var errTargetKindNotAccepted = errors.New("probe does not accept target")

// Resolver turns a domain name into its IP addresses.
type Resolver interface {
	LookupIP(ctx context.Context, host string) ([]netip.Addr, error)
}

// systemResolver is the default Resolver, backed by the host resolver.
type systemResolver struct{}

func (systemResolver) LookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", host, err)
	}

	out := ipAddrsToAddrs(ips)
	if len(out) == 0 {
		return nil, fmt.Errorf("resolve %q: no addresses", host)
	}
	return out, nil
}

// ipAddrsToAddrs normalizes a resolver result: drops invalid entries, unmaps
// IPv4-in-IPv6 addresses, and removes duplicates while preserving order.
func ipAddrsToAddrs(ips []net.IPAddr) []netip.Addr {
	seen := make(map[netip.Addr]struct{}, len(ips))
	out := make([]netip.Addr, 0, len(ips))

	for _, ip := range ips {
		addr, ok := netip.AddrFromSlice(ip.IP)
		if !ok {
			continue
		}
		addr = addr.Unmap()
		if _, dup := seen[addr]; dup {
			continue
		}
		seen[addr] = struct{}{}
		out = append(out, addr)
	}

	return out
}

// prepareTargets applies the stage's probe capability to one target. An
// accepted target passes through unchanged. When an IP-only probe receives an
// unresolved domain, the domain is resolved and the returned target keeps the
// original domain with Addr set. Targets the probe cannot handle are logged
// and dropped.
func (p *pipeline) prepareTargets(
	ctx context.Context,
	exec *stageExecutor,
	t target.Target,
) []target.Target {
	kinds := exec.stage.Probe.Kinds()
	if probe.Accepts(kinds, t) {
		return []target.Target{t}
	}

	if t.IsDomain() && !t.IsResolved() && kinds.IP() {
		addrs, err := p.resolver.LookupIP(ctx, t.Domain())
		if err == nil && len(addrs) == 0 {
			err = fmt.Errorf("resolve %q: no addresses", t.Domain())
		}
		if err != nil {
			exec.logIPError(t, err)
			exec.processed.Add(1)
			return nil
		}

		// Single-address resolution for now: keep the input target and the
		// result identity 1:1. Fan-out to every address needs result keys
		// to include the resolved address.
		return []target.Target{t.WithAddr(addrs[0])}
	}

	exec.logIPError(t, fmt.Errorf("%w: %s", errTargetKindNotAccepted, t.Kind()))
	exec.processed.Add(1)
	return nil
}

// prepareInput returns a channel of targets accepted by the stage, resolving
// unresolved domains when the probe requires addresses.
func (p *pipeline) prepareInput(
	exec *stageExecutor,
	in <-chan target.Target,
) <-chan target.Target {
	out := make(chan target.Target, max(exec.workerCount()*2, 1))

	go func() {
		defer close(out)

		for {
			select {
			case <-p.ctx.Done():
				return
			case t, ok := <-in:
				if !ok {
					return
				}

				for _, prepared := range p.prepareTargets(p.ctx, exec, t) {
					select {
					case out <- prepared:
					case <-p.ctx.Done():
						return
					}
				}
			}
		}
	}()

	return out
}
