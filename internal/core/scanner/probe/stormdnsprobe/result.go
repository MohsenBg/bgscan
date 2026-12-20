package stormdnsprobe

import (
	"errors"
	"fmt"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

func joinConfigErrors(errs map[dns.Field]error) error {
	var joined error
	for field, err := range errs {
		joined = errors.Join(joined, fmt.Errorf("%s: %w", field, err))
	}
	return joined
}

const Name = "StormDNS"

// Schema defines the database layout and parsing rules for StormDNS
// probe outcomes.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "stormdns",
	Parser:    parseStormDNSResult,
}

// StormDNSResult holds the outcome of a single StormDNS tunnel probe.
//
// Latency measures only the proxy validation phase, excluding tunnel
// startup overhead, to reflect sustained tunnel performance.
type StormDNSResult struct {
	probe.BaseResult
	QueryType string        // Tunnel DNS query type: TXT, NS, CNAME or ROTATE.
	Enc       dns.EncMethod // Data encryption method of the tunnel.
}

// KeyType returns target.KindIP, the only kind Run accepts.
func (r StormDNSResult) KeyType() target.Kind {
	return target.KindIP
}

// ToRecord converts the result into a slice of strings for storage.
// The target comes first, in value, port, uri, enable form; the
// measurements follow.
func (r StormDNSResult) ToRecord() []string {
	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		normalizeQueryType(r.QueryType),
		r.Enc.String(),
	)
}

func parseStormDNSResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 3)
	if err != nil {
		return nil, err
	}

	latencyRaw, queryRaw, encRaw := fields[0], fields[1], fields[2]

	latency, err := time.ParseDuration(latencyRaw)
	if err != nil {
		return nil, fmt.Errorf("parse latency: %w", err)
	}

	return StormDNSResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: latency,
		},
		QueryType: normalizeQueryType(queryRaw),
		Enc:       dns.ParseEncMethod(encRaw),
	}, nil
}
