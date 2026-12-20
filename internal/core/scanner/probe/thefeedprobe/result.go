package thefeedprobe

import (
	"fmt"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
)

const Name = "TheFeed"

// Schema defines the database layout and parsing rules for TheFeed probe
// outcomes.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "thefeed",
	Parser:    parseTheFeedResult,
}

// TheFeedResult holds the outcome of a single TheFeed resolver probe.
//
// Latency measures only the DNS exchange: from the query send until the
// encrypted TXT response is decrypted successfully.
type TheFeedResult struct {
	probe.BaseResult
	Domain    string
	QueryMode string
}

// ToRecord converts the TheFeedResult into a slice of strings for serialization.
// The target comes first, in value,port,uri,enable form; the measurements
// follow.
func (r TheFeedResult) ToRecord() []string {
	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		r.Domain,
		r.QueryMode,
	)
}

func parseTheFeedResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 3)
	if err != nil {
		return nil, err
	}

	latencyRaw, domain, mode := fields[0], fields[1], fields[2]

	latency, err := time.ParseDuration(latencyRaw)
	if err != nil {
		return nil, fmt.Errorf("parse latency: %w", err)
	}

	return TheFeedResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: latency,
		},
		Domain:    domain,
		QueryMode: mode,
	}, nil
}
