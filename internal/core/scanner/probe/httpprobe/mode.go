package httpprobe

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/MohsenBg/bgscan/internal/core/config"
	"github.com/MohsenBg/bgscan/internal/core/netutil"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// Request is everything that can differ from one target to the next.
// Mode.Build creates one per target; Settings never changes during a scan.
type Request struct {
	URL    string     // full URL to request
	Host   string     // Host header; empty means "use the URL host"
	SNI    string     // TLS server name; empty means "derive from the URL host"
	DialIP netip.Addr // valid: connect to this IP; invalid: normal DNS
	Port   uint16     // port actually probed (recorded in the result)
}

// Mode is the only place where "host mode" and "direct mode" differ: how a
// target turns into a Request.
type Mode interface {
	// Kinds reports which target kinds this mode accepts.
	Kinds() probe.Kindset

	// Build turns a target into a Request, or rejects it.
	Build(t target.Target) (Request, error)
}

// NewMode picks the mode once, at construction time.
func NewMode(cfg config.HTTPConfig, s Settings) (Mode, error) {
	parsed, err := config.ParseHTTPScanMode(string(cfg.ScanMode))
	if err != nil {
		return nil, err
	}

	switch parsed {
	case config.HTTPScanModeCDN:
		return NewHostMode(cfg, s)
	case config.HTTPScanModeDirect:
		return NewDirectMode(cfg, s), nil
	default:
		return nil, fmt.Errorf("unsupported HTTP mode %q", parsed)
	}
}

func parseURL(cfg config.HTTPConfig, s Settings) (*url.URL, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, errors.New("host is empty")
	}

	host, err := netutil.NormalizeHostWithSuffix(cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("normalize host: %w", err)
	}

	u, err := url.Parse(s.scheme() + "://" + host)
	if err != nil {
		return nil, fmt.Errorf("parse URL: %w", err)
	}

	return u, nil
}

// HostMode probes one fixed host through many IPs (CDN scan). The target only
// supplies the address to dial.
type HostMode struct {
	settings Settings
	base     url.URL
	host     string
	sni      string
}

// NewHostMode builds a HostMode from the configured fixed host.
func NewHostMode(cfg config.HTTPConfig, s Settings) (*HostMode, error) {
	host, err := netutil.ExtractTLSServerName(cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("extract host: %w", err)
	}

	sni := cfg.ServerName
	if sni == "" {
		sni = host
	}

	base, err := parseURL(cfg, s)
	if err != nil {
		return nil, fmt.Errorf("parse host: %w", err)
	}

	return &HostMode{
		settings: s,
		host:     host,
		sni:      sni,
		base:     *base,
	}, nil
}

// Kinds returns AcceptIP. Host mode only takes address-bearing targets; a
// resolved domain is accepted because it carries its address.
func (m *HostMode) Kinds() probe.Kindset { return probe.AcceptIP }

// Build returns a Request that dials the target address while asking
// for the fixed host. Unresolved domains are rejected with
// probe.ErrDomainTarget.
func (m *HostMode) Build(t target.Target) (Request, error) {
	if !t.Addr().IsValid() {
		return Request{}, fmt.Errorf("%w: %s", probe.ErrDomainTarget, t.Domain())
	}

	port := m.settings.resolvePort(t)

	u := m.base
	u.Host = net.JoinHostPort(m.host, strconv.Itoa(int(port)))

	return Request{
		URL:    u.String(),
		Host:   m.host,
		SNI:    m.sni,
		DialIP: t.Addr(),
		Port:   port,
	}, nil
}

// DirectMode probes each target as it is: an IP is dialed directly, a domain
// is resolved by the normal dialer.
type DirectMode struct {
	settings Settings
	sni      string
}

// NewDirectMode builds a DirectMode. Only the path comes from config.
func NewDirectMode(cfg config.HTTPConfig, s Settings) *DirectMode {
	// The request path comes from each target, not from config.
	return &DirectMode{
		settings: s,
		sni:      cfg.ServerName,
	}
}

// Kinds returns AcceptIP | AcceptDomain. Direct mode takes an IP or a domain.
func (m *DirectMode) Kinds() probe.Kindset { return probe.AcceptIP | probe.AcceptDomain }

// Build returns a Request for the target as written. An IP target or a
// resolved domain is pinned as the dial address; an unresolved domain has
// none, so the normal dialer resolves it.
func (m *DirectMode) Build(t target.Target) (Request, error) {
	host := t.HostName()

	var dialIP netip.Addr
	if t.Addr().IsValid() {
		dialIP = t.Addr()
	}

	port := m.settings.resolvePort(t)
	u := url.URL{
		Scheme: m.settings.scheme(),
		Host:   net.JoinHostPort(host, strconv.Itoa(int(port))),
		Path:   t.URI(),
	}

	// Host and SNI stay empty: both are derived from the URL host.
	return Request{
		URL:    u.String(),
		DialIP: dialIP,
		Port:   port,
		SNI:    m.sni,
	}, nil
}
