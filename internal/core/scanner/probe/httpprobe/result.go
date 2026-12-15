package httpprobe

import (
	"fmt"
	"strconv"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
)

const Name = "HTTP"

// Schema defines the output format and parsing logic for HTTP probe results.
var Schema = result.ResultSchema{
	Name:      Name,
	Directory: "http",
	Parser:    parseHTTPResult,
}

// HTTPResult represents the outcome of a single HTTP probe.
type HTTPResult struct {
	probe.BaseResult
	StatusCode  int    // 0 if the request failed before a response was received.
	HTTPVersion string // e.g., "HTTP/1.1" or "HTTP/2.0".
	UseTLS      bool   // True if the connection was established over TLS.
}

// ToRecord serializes the result into a string slice for tabular output.
// The target comes first, in value,port,uri,enable form; the measurements
// follow. Failed requests (StatusCode 0) render as "-" for status and TLS.
func (r HTTPResult) ToRecord() []string {
	status := "-"
	useTLS := "-"
	if r.StatusCode != 0 {
		status = strconv.Itoa(r.StatusCode)
		useTLS = strconv.FormatBool(r.UseTLS)
	}

	return append(r.Target.EncodeCSV(),
		result.FormatDuration(r.Latency),
		status,
		r.HTTPVersion,
		useTLS,
	)
}

// parseHTTPResult reconstructs an HTTPResult from a string slice.
func parseHTTPResult(record []string) (result.Result, error) {
	t, fields, err := probe.SplitResultRecord(record, Name, 4)
	if err != nil {
		return nil, err
	}

	latency, err := time.ParseDuration(fields[0])
	if err != nil {
		return nil, fmt.Errorf("parse latency: %w", err)
	}

	// Failed requests are written as "-" for both status and TLS.
	statusCode := 0
	if fields[1] != "-" {
		statusCode, err = strconv.Atoi(fields[1])
		if err != nil {
			return nil, fmt.Errorf("parse status code: %w", err)
		}
	}

	useTLS := false
	if fields[3] != "-" {
		useTLS, err = strconv.ParseBool(fields[3])
		if err != nil {
			return nil, fmt.Errorf("parse TLS: %w", err)
		}
	}

	return HTTPResult{
		BaseResult: probe.BaseResult{
			Target:  t,
			Latency: max(time.Millisecond, latency.Round(time.Millisecond)),
		},
		StatusCode:  statusCode,
		HTTPVersion: fields[2],
		UseTLS:      useTLS,
	}, nil
}
