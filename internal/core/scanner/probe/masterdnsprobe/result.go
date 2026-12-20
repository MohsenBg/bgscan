package masterdnsprobe

import (
	"errors"
	"fmt"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
)

func joinConfigErrors(errs map[dns.Field]error) error {
	var joined error
	for field, err := range errs {
		joined = errors.Join(joined, fmt.Errorf("%s: %w", field, err))
	}
	return joined
}

const Name = "MasterDNS"

// Schema defines the database layout and parsing rules for MasterDNS
// probe outcomes.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "masterdns",
	Parser:    parseMasterDNSResult,
}

// MasterDNSResult holds the outcome of a single MasterDNS tunnel probe.
//
// Latency measures only the proxy validation phase, excluding tunnel
// startup overhead, to reflect sustained tunnel performance.
type MasterDNSResult struct {
	probe.BaseResult
	Enc dns.EncMethod // Data encryption method of the tunnel.
}

// ToRecord converts the result into a slice of strings for storage.
// The target comes first, in value, port, uri, enable form; the
// measurements follow.
func (r MasterDNSResult) ToRecord() []string {
	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		r.Enc.String(),
	)
}

func parseMasterDNSResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 2)
	if err != nil {
		return nil, err
	}

	latency, err := time.ParseDuration(fields[0])
	if err != nil {
		return nil, fmt.Errorf("parse latency: %w", err)
	}

	return MasterDNSResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: latency,
		},
		Enc: dns.ParseEncMethod(fields[1]),
	}, nil
}
