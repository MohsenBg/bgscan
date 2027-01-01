package icmpprobe

import (
	"fmt"
	"strconv"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
)

const Name = "ICMP"

// Schema defines the result schema for ICMP probes.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "icmp",
	Parser:    parseICMPResult,
}

// ICMPResult holds the outcome of a single ICMP echo probe.
type ICMPResult struct {
	probe.BaseResult
	// ResolvedFrom holds the source domain for a resolved IP target,
	// empty for direct IP targets.
	ResolvedFrom string
	Tries        int
	Mode         string // "raw" or "udp"
}

// ToRecord converts the result into a slice of strings for serialization.
func (r ICMPResult) ToRecord() []string {
	resolvedFrom := r.ResolvedFrom
	if resolvedFrom == "" {
		resolvedFrom = "-"
	}

	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		resolvedFrom,
		strconv.Itoa(max(1, r.Tries)),
		r.Mode,
	)
}

func parseICMPResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 4)
	if err != nil {
		return nil, err
	}

	latency, err := time.ParseDuration(fields[0])
	if err != nil {
		return nil, fmt.Errorf("parse latency: %w", err)
	}

	resolvedFrom := ""
	if fields[1] != "-" && fields[1] != "" {
		resolvedFrom = fields[1]
	}

	tries, err := strconv.Atoi(fields[2])
	if err != nil {
		return nil, fmt.Errorf("parse tries: %w", err)
	}

	return ICMPResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: max(time.Millisecond, latency.Round(time.Millisecond)),
		},
		ResolvedFrom: resolvedFrom,
		Tries:        max(1, tries),
		Mode:         fields[3],
	}, nil
}

// Host returns the target's display host: host name, optional port, and URI.
func (r ICMPResult) Host() string {
	host := r.Target.HostName()
	return host + r.Target.URI()
}
