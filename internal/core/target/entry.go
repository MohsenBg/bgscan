package target

import (
	"net/netip"
	"strconv"
)

// RowFieldCount is the number of cells Row.EncodeCSV writes, and so the
// number of leading cells a result record spends on its target.
const RowFieldCount = 4

// Row is one parsed row of a target list.
//
// Canonical CSV form: value,port,requestURI,enable
// Port 0 means "use the scan settings"; requestURI is empty or starts with "/".
type Row struct {
	IP         netip.Prefix
	Domain     string
	RequestURI string
	Port       uint16
	Kind       Kind
	Enable     bool
}

// NewIPRow builds an IP row with the given enable state.
func NewIPRow(ip netip.Prefix, port uint16, enable bool) Row {
	return Row{Kind: KindIP, IP: ip, Port: port, Enable: enable}
}

// NewDomainRow builds a domain row with the given enable state.
func NewDomainRow(domain string, enable bool) Row {
	return Row{Kind: KindDomain, Domain: domain, Enable: enable}
}

// Value is the host part: prefix string for IPs, name for domains.
//
// The URI is a separate column, so it must not leak in here
func (r Row) Value() string {
	switch r.Kind {
	case KindDomain:
		return r.Domain
	case KindIP:
		return r.IP.String()
	default:
		return ""
	}
}

// Key is the dedup identity: same host, port and URI means same target.
func (r Row) Key() string {
	return r.Value() + ":" +
		strconv.FormatUint(uint64(r.Port), 10) + ":" + r.RequestURI
}

// IsSingle reports whether the row is exactly one address (/32 or /128).
func (r Row) IsSingle() bool {
	return r.Kind == KindIP && r.IP.Bits() == r.IP.Addr().BitLen()
}

// EncodeCSV renders the row as value,port,requestURI,enable.
func (r Row) EncodeCSV() []string {
	enable := "0"
	if r.Enable {
		enable = "1"
	}
	return []string{
		r.Value(),
		strconv.FormatUint(uint64(r.Port), 10),
		r.RequestURI,
		enable,
	}
}
