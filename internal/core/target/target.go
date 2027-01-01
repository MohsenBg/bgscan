package target

import (
	"fmt"
	"net/netip"
	"strconv"
)

// Target is the input to a probe: one single-address IP target or one
// domain target. It carries no CIDR range and no list-only state.
type Target struct {
	addr   netip.Addr // dial address; valid for KindIP or a resolved domain
	domain string     // original domain when kind == KindDomain
	uri    string
	port   uint16
	kind   Kind
}

// NewIPTarget builds a Target for a single IP address.
func NewIPTarget(ip netip.Addr, port uint16, uri string) Target {
	return Target{addr: ip, uri: uri, port: port, kind: KindIP}
}

// NewDomainTarget builds a Target for a domain name. addr stays invalid
// until the domain is resolved with WithAddr.
func NewDomainTarget(domain string, port uint16, uri string) Target {
	return Target{domain: domain, uri: uri, port: port, kind: KindDomain}
}

// ToTarget converts a single-address or domain row into a probe Target.
// CIDR rows are rejected: they must be expanded before probing.
func (e Row) ToTarget() (Target, error) {
	switch e.Kind {
	case KindIP:
		if !e.IsSingle() {
			return Target{}, fmt.Errorf("ip row %q is not a single address: %w", e.IP, ErrNotSingle)
		}
		return NewIPTarget(e.IP.Addr(), e.Port, e.RequestURI), nil
	case KindDomain:
		return NewDomainTarget(e.Domain, e.Port, e.RequestURI), nil
	default:
		return Target{}, fmt.Errorf("%w: %d", ErrUnsupportedKind, e.Kind)
	}
}

// IsIP reports whether the target came from an IP row.
func (t Target) IsIP() bool { return t.kind == KindIP }

// IsDomain reports whether the target came from a domain row.
func (t Target) IsDomain() bool { return t.kind == KindDomain }

// Kind returns the target's origin kind, KindIP or KindDomain.
func (t Target) Kind() Kind { return t.kind }

// IsResolved reports whether an IP target was resolved from a domain name.
func (t Target) IsResolved() bool { return t.kind == KindIP && t.Domain() != "" }

// Addr returns the dialable address. The zero Addr (invalid) means the
// target is a domain that has not been resolved yet.
func (t Target) Addr() netip.Addr { return t.addr }

// Domain returns the original domain name: the domain for a domain target,
// the source domain for a resolved IP target, or "" for a direct IP target.
func (t Target) Domain() string { return t.domain }

// URI returns the request URI column.
func (t Target) URI() string { return t.uri }

// Port returns the port column.
func (t Target) Port() uint16 { return t.port }

// WithAddr returns a copy of the target with addr set. It is used when
// a resolution or probe supplies the address of a domain target.
func (t Target) WithAddr(addr netip.Addr) Target {
	t.addr = addr
	return t
}

// WithDomain returns a copy of the target with its source domain set.
func (t Target) WithDomain(domain string) Target {
	t.domain = domain
	return t
}

// WithPort returns a copy of the target with port set, recording the port
// that was actually probed.
func (t Target) WithPort(port uint16) Target {
	t.port = port
	return t
}

// HostName returns the bare identity host: the domain for a domain target,
// or the address string for an IP target. It never includes port or URI.
func (t Target) HostName() string {
	if t.kind == KindDomain {
		return t.domain
	}
	return t.addr.String()
}

// DialHost returns the host to dial: the address when one is known, so a
// resolved domain dials its address, otherwise the domain name.
func (t Target) DialHost() string {
	if t.addr.IsValid() {
		return t.addr.String()
	}
	return t.domain
}

// Value returns the host part as written in a target list: the domain name
// for a domain target, or the /32 or /128 address string for an IP target.
func (t Target) Value() string {
	if t.kind == KindDomain {
		return t.domain
	}
	return netip.PrefixFrom(t.addr, t.addr.BitLen()).String()
}

// Key is the dedup identity, matching Row.Key for single-address rows.
func (t Target) Key() string {
	return t.Value() + ":" +
		strconv.FormatUint(uint64(t.port), 10) + ":" + t.uri
}

// EncodeCSV renders the target as the four result columns. Probes run only
// on enabled targets, so the enable cell is always "1".
func (t Target) EncodeCSV() []string {
	return []string{
		t.Value(),
		strconv.FormatUint(uint64(t.port), 10),
		t.uri,
		"1",
	}
}
