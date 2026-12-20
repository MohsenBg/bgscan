package vaydnsprobe

import (
	"fmt"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
)

const Name = "VayDNS"

// Schema defines the database layout and parsing rules for VayDNS probe outcomes.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "vaydns",
	Parser:    parseVayDNSResult,
}

// VayDNSResult holds the outcome of a single VayDNS tunnel probe.
//
// Latency measures only the proxy validation phase, from the first byte sent
// through the tunnel until a valid response is received. It excludes the initial
// tunnel startup overhead to reflect sustained tunnel performance.
type VayDNSResult struct {
	probe.BaseResult
	Transport         dns.ResolverType      // Underlying DNS transport used for the tunnel (e.g., UDP, DoH, DoT).
	AuthMethod        dns.AuthMethod        // How the tunnel authenticates.
	ResolverProxyType dns.ResolverProxyType // Proxy type used to reach the resolver.
}

// ToRecord converts the VayDNSResult into a slice of strings for storage.
// The target comes first, in value,port,uri,enable form; the measurements
// follow.
func (r VayDNSResult) ToRecord() []string {
	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		string(r.Transport),
		string(r.AuthMethod),
		string(r.ResolverProxyType),
	)
}

func parseVayDNSResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 4)
	if err != nil {
		return nil, err
	}

	latency, err := time.ParseDuration(fields[0])
	if err != nil {
		return nil, fmt.Errorf("parse latency: %w", err)
	}

	return VayDNSResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: latency,
		},
		Transport:         dns.ParseResolverType(fields[1]),
		AuthMethod:        dns.ParseAuthMethod(fields[2]),
		ResolverProxyType: dns.ParseResolverProxyType(fields[3]),
	}, nil
}
