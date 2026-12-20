package slipstreamprobe

import (
	"fmt"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
)

const Name = "Slipstream"

// Schema defines the output format and parsing logic for Slipstream probe results.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "slipstream",
	Parser:    parseSlipstreamResult,
}

// SlipstreamResult represents the outcome of a single Slipstream tunnel probe.
type SlipstreamResult struct {
	probe.BaseResult
	AuthMethod        dns.AuthMethod        // How the tunnel authenticates.
	ResolverProxyType dns.ResolverProxyType // Proxy type used to reach the resolver.
}

// ToRecord serializes the result into a string slice for tabular output.
// The target comes first, in value,port,uri,enable form; the measurements
// follow.
func (r SlipstreamResult) ToRecord() []string {
	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		string(r.AuthMethod),
		string(r.ResolverProxyType),
	)
}

// parseSlipstreamResult reconstructs a SlipstreamResult from a string slice.
func parseSlipstreamResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 3)
	if err != nil {
		return nil, err
	}

	latencyRaw, authRaw, proxyRaw := fields[0], fields[1], fields[2]

	latency, err := time.ParseDuration(latencyRaw)
	if err != nil {
		return nil, fmt.Errorf("parse latency: %w", err)
	}

	return SlipstreamResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: latency,
		},
		AuthMethod:        dns.ParseAuthMethod(authRaw),
		ResolverProxyType: dns.ParseResolverProxyType(proxyRaw),
	}, nil
}
