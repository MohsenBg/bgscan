package tcpprobe

import (
	"fmt"
	"strconv"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
)

const Name = "TCP"

// Schema defines the output format and parsing logic for TCP probe results.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "tcp",
	Parser:    parseTCPResult,
}

// TCPResult represents the outcome of a single TCP handshake probe.
type TCPResult struct {
	probe.BaseResult
	// ResolvedFrom holds the address a domain target resolved to, empty for
	// direct IP targets or unresolved domains.
	ResolvedFrom string
	Tries        int // Number of connection attempts made.
}

// ToRecord serializes the result into a string slice for tabular output.
// The target comes first, in value,port,uri,enable form; the measurements
// follow. ResolvedFrom renders as "-" when empty, and tries defaults to 1.
func (r TCPResult) ToRecord() []string {
	resolvedFrom := r.ResolvedFrom
	if resolvedFrom == "" {
		resolvedFrom = "-"
	}

	tries := 1
	if r.Tries != 0 {
		tries = r.Tries
	}

	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		resolvedFrom,
		strconv.Itoa(tries),
	)
}

func parseTCPResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 3)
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

	return TCPResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: max(time.Millisecond, latency.Round(time.Millisecond)),
		},
		ResolvedFrom: resolvedFrom,
		Tries:        max(1, tries),
	}, nil
}

// Host returns the target's display host: host name, optional port, and URI.
func (r TCPResult) Host() string {
	host := r.Target.HostName()
	return host + r.Target.URI()
}
