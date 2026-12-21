package resolveprobe

import (
	"fmt"
	"strconv"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
)

const Name = "DNSResolver"

// Schema defines the output format and parsing logic for DNS resolver probe results.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "dns_resolver",
	Parser:    parseResolverResult,
}

// ResolverResult represents the outcome of a single DNS resolver probe.
type ResolverResult struct {
	probe.BaseResult
	RecordType string
	Tries      int
	Rcode      uint16
	DPIChecked bool
}

// ToRecord serializes the result into a string slice for tabular output.
// The target comes first, in value,port,uri,enable form; the measurements
// follow.
func (r ResolverResult) ToRecord() []string {
	dpi := "skipped"
	if r.DPIChecked {
		dpi = "passed"
	}

	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		r.RecordType,
		strconv.Itoa(r.Tries),
		strconv.FormatUint(uint64(r.Rcode), 10),
		dpi,
	)
}

func parseResolverResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 5)
	if err != nil {
		return nil, err
	}

	latency, err := time.ParseDuration(fields[0])
	if err != nil {
		return nil, fmt.Errorf("parse latency: %w", err)
	}

	tries, err := strconv.Atoi(fields[2])
	if err != nil {
		return nil, fmt.Errorf("parse tries: %w", err)
	}

	rcode, err := strconv.ParseUint(fields[3], 10, 16)
	if err != nil {
		return nil, fmt.Errorf("parse rcode: %w", err)
	}

	return ResolverResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: max(time.Millisecond, latency.Round(time.Millisecond)),
		},
		RecordType: fields[1],
		Tries:      max(1, tries),
		Rcode:      uint16(rcode),
		DPIChecked: fields[4] == "passed",
	}, nil
}
