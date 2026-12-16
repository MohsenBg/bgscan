package xrayprobe

import (
	"fmt"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/speedtest"
)

const Name = "Xray"

// Schema defines the output format and parsing logic for Xray probe results.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "xray",
	Parser:    parseXrayResult,
}

// XrayResult holds the outcome of a single Xray probe.
// Download and Upload are zero when the corresponding test mode is disabled.
type XrayResult struct {
	probe.BaseResult
	Download speedtest.BitsPerSec
	Upload   speedtest.BitsPerSec
}

// ToRecord serializes the result into a string slice for tabular output.
// The target comes first, in value,port,uri,enable form; the measurements
// follow.
func (r XrayResult) ToRecord() []string {
	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		r.Download.String(),
		r.Upload.String(),
	)
}

// Score calculates a weighted performance metric where lower latency and
// higher throughput yield a higher score.
//
// Weights:
//   - Latency:  0.1 (inverted as 1000/ms, minimum 1ms)
//   - Download: 0.6 (in Mbps)
//   - Upload:   0.3 (in Mbps)
//
// If a test mode is disabled, its speed is zero and contributes nothing,
// causing ConnectivityOnly results to sort purely by latency.
func (r XrayResult) Score() float64 {
	latencyScore := 1000.0 / float64(max(1, r.Latency.Milliseconds()))
	downloadScore := float64(r.Download) / float64(speedtest.Mbps)
	uploadScore := float64(r.Upload) / float64(speedtest.Mbps)

	return latencyScore*0.1 + downloadScore*0.6 + uploadScore*0.3
}

// parseXrayResult reconstructs an XrayResult from a string slice.
// It enforces a minimum latency of 1ms and silently defaults download/upload
// speeds to zero if parsing fails.
func parseXrayResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 3)
	if err != nil {
		return nil, err
	}

	latency, err := time.ParseDuration(fields[0])
	if err != nil {
		return nil, fmt.Errorf("parse latency: %w", err)
	}

	// Speeds are optional (zero when the test mode is disabled), so a
	// value that fails to parse defaults to zero instead of failing
	// the whole record.
	download, _ := speedtest.ParseBitsPerSec(fields[1])
	upload, _ := speedtest.ParseBitsPerSec(fields[2])

	return XrayResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: max(time.Millisecond, latency.Round(time.Millisecond)),
		},
		Download: download,
		Upload:   upload,
	}, nil
}
