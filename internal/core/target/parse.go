package target

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/MohsenBg/bgscan/internal/core/fileutil"
	"github.com/MohsenBg/bgscan/internal/core/netutil"
)

// csvConfig is the format every target list is read and written with.
var csvConfig = fileutil.CSVConfig{
	Comma:            ',',
	HasHeader:        false,
	FieldsPerRecord:  -1,
	LazyQuotes:       true,
	TrimLeadingSpace: true,
}

// ParseRecord parses one stored target list row, which always has four
// fields: value, port, requestURI, and enable.
func ParseRecord(rec []string) (Row, error) {
	if len(rec) < 4 {
		return Row{}, fmt.Errorf("invalid record length: expected at least 4 fields, got %d", len(rec))
	}

	raw := strings.TrimSpace(rec[0])
	if raw == "" {
		return Row{}, fmt.Errorf("empty target")
	}

	var row Row
	if ip, ok := netutil.ParseIPOrCIDR(raw); ok {
		row = NewIPRow(ip, 0, true)
	} else {
		if err := netutil.ValidateDomain(raw); err != nil {
			return Row{}, fmt.Errorf("invalid domain %q: %w", raw, err)
		}

		domain, err := netutil.NormalizeHostWithSuffix(raw)
		if err != nil {
			return Row{}, fmt.Errorf("normalize domain %q: %w", raw, err)
		}

		row = NewDomainRow(strings.ToLower(domain), true)
	}

	port, ok := netutil.ParsePort(strings.TrimSpace(rec[1]))
	if !ok {
		return Row{}, fmt.Errorf("invalid port %q", rec[1])
	}
	row.Port = port

	row.RequestURI = netutil.NormalizePath(rec[2])
	if err := netutil.ValidatePath(row.RequestURI); err != nil {
		return Row{}, fmt.Errorf("invalid path %q: %w", rec[2], err)
	}

	enable, ok := parseEnable(strings.TrimSpace(rec[3]))
	if !ok {
		return Row{}, fmt.Errorf("invalid enable value %q", rec[3])
	}
	row.Enable = enable == 1

	return row, nil
}

// ParseTargetRecord parses the leading target cells of one stored result
// record into a probe Target. IP records must be single addresses.
func ParseTargetRecord(rec []string) (Target, error) {
	row, err := ParseRecord(rec)
	if err != nil {
		return Target{}, err
	}
	return row.ToTarget()
}

// ParseCSVInputRecord parses a user-supplied row.
//
// Stored target lists use ParseRecord and always carry four columns. Import is
// more forgiving because people paste plain IPs and older exports:
//
//	value               -> value,0,,1
//	value,enable        -> value,0,,enable
//	value,port,enable   -> value,port,,enable
//	value,port,uri,enable
func ParseCSVInputRecord(rec []string) (Row, error) {
	switch len(rec) {
	case 1:
		return ParseRecord([]string{rec[0], "", "", "1"})
	case 2:
		return ParseRecord([]string{rec[0], "", "", rec[1]})
	case 3:
		return ParseRecord([]string{rec[0], rec[1], "", rec[2]})
	case 4:
		return ParseRecord(rec)
	default:
		return Row{}, fmt.Errorf("invalid record length: expected 1 to 4 fields, got %d", len(rec))
	}
}

// parseEnable requires an integer; anything but 1 means disabled.
func parseEnable(raw string) (int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	enable, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	return enable, true
}

func parseTXTLine(line string) (Row, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Row{}, fmt.Errorf("empty line")
	}

	if ip, port, hasPort, err := netutil.ParseIPOrCIDRPort(line); err == nil {
		var p uint16
		if hasPort {
			p = port
		}
		return Row{IP: ip, Port: p, Kind: KindIP, Enable: true}, nil
	}

	raw := line
	if !netutil.HasScheme(raw) {
		raw = "https://" + raw
	}
	u, err := netutil.NormalizeURL(raw)
	if err != nil {
		return Row{}, err
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return Row{}, fmt.Errorf("userinfo, query and fragment are not allowed: %q", line)
	}

	var port uint16
	if s := u.Port(); s != "" {
		n, err := strconv.ParseUint(s, 10, 16)
		if err != nil || n == 0 {
			return Row{}, fmt.Errorf("invalid port %q", s)
		}
		port = uint16(n)
	}

	path := netutil.NormalizePath(u.EscapedPath())
	if path == "/" {
		path = ""
	}
	if err := netutil.ValidatePath(path); err != nil {
		return Row{}, err
	}

	host := u.Hostname()
	if addr, err := netip.ParseAddr(host); err == nil {
		bits := 32
		if addr.Is6() {
			bits = 128
		}
		return Row{
			IP:         netip.PrefixFrom(addr, bits),
			Port:       port,
			RequestURI: path,
			Kind:       KindIP,
			Enable:     true,
		}, nil
	}

	if err := netutil.ValidateDomain(host); err != nil {
		return Row{}, err
	}
	return Row{
		Port:       port,
		RequestURI: path,
		Domain:     host,
		Kind:       KindDomain,
		Enable:     true,
	}, nil
}
