package speedtest

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Unit multipliers, in bits per second.
const (
	Bps  BitsPerSec = 1
	Kbps BitsPerSec = 1e3
	Mbps BitsPerSec = 1e6
	Gbps BitsPerSec = 1e9
)

// BitsPerSec represents a network throughput measurement in bits per second.
type BitsPerSec uint64

// Uint64 returns the raw bits-per-second value.
func (b BitsPerSec) Uint64() uint64 {
	return uint64(b)
}

// String formats the speed with the largest unit that keeps the
// value at or above 1, or in plain bps below 1 Kbps.
func (b BitsPerSec) String() string {
	switch {
	case b >= Gbps:
		return fmt.Sprintf("%.2f Gbps", float64(b)/float64(Gbps))
	case b >= Mbps:
		return fmt.Sprintf("%.2f Mbps", float64(b)/float64(Mbps))
	case b >= Kbps:
		return fmt.Sprintf("%.2f Kbps", float64(b)/float64(Kbps))
	default:
		return fmt.Sprintf("%d bps", uint64(b))
	}
}

// SpeedResult holds the outcome of a single speed measurement.
type SpeedResult struct {
	Speed BitsPerSec

	// Bytes is total bytes transferred, the data cost. On error it is
	// the partial diagnostic count and Speed is zero.
	Bytes uint64

	// MinSpeed is the configured minimum the speed was checked against.
	MinSpeed BitsPerSec

	// Window is the timed duration: the slope window for download, the
	// whole request for upload.
	Window time.Duration
}

// String returns the measured speed in human readable form.
func (r SpeedResult) String() string {
	return r.Speed.String()
}

// BelowMinimum reports whether the measured speed is below the configured
// minimum. Always false when MinSpeed is zero.
func (r SpeedResult) BelowMinimum() bool {
	return r.MinSpeed > 0 && r.Speed < r.MinSpeed
}

// bitsPerSec converts a byte count transferred over a duration to BitsPerSec.
// Returns 0 for non-positive inputs rather than panicking.
func bitsPerSec(bytes uint64, seconds float64) BitsPerSec {
	if bytes == 0 || seconds <= 0 {
		return 0
	}
	raw := float64(bytes) * 8 / seconds
	if raw >= math.MaxUint64 {
		return BitsPerSec(math.MaxUint64)
	}
	return BitsPerSec(uint64(raw))
}

// ParseBitsPerSec parses strings like:
//
//	"123 bps"
//	"1 Kbps"
//	"12.5 Mbps"
//	"2 Gbps"
//
// Units are case-insensitive and optional surrounding whitespace is ignored.
// Fractional bps truncates toward zero.
func ParseBitsPerSec(s string) (BitsPerSec, error) {
	s = strings.ToLower(strings.TrimSpace(s))

	// Order matters: longer suffixes must be checked before shorter ones.
	var multiplier BitsPerSec
	switch {
	case strings.HasSuffix(s, "gbps"):
		multiplier = Gbps
		s = strings.TrimSuffix(s, "gbps")
	case strings.HasSuffix(s, "mbps"):
		multiplier = Mbps
		s = strings.TrimSuffix(s, "mbps")
	case strings.HasSuffix(s, "kbps"):
		multiplier = Kbps
		s = strings.TrimSuffix(s, "kbps")
	case strings.HasSuffix(s, "bps"):
		multiplier = Bps
		s = strings.TrimSuffix(s, "bps")
	default:
		return 0, fmt.Errorf("speedtest: unknown speed unit")
	}

	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("speedtest: missing speed value")
	}

	// Parse whole bps values as integers first so the full uint64 range
	// (including math.MaxUint64) survives without float64 rounding.
	if multiplier == Bps {
		if value, err := strconv.ParseUint(s, 10, 64); err == nil {
			return BitsPerSec(value), nil
		}
	}

	value, err := strconv.ParseFloat(s, 64)
	if err != nil || value < 0 || math.IsInf(value, 0) || math.IsNaN(value) {
		return 0, fmt.Errorf("speedtest: invalid speed value %q", s)
	}

	result := value * float64(multiplier)
	if result >= float64(math.MaxUint64) {
		return 0, fmt.Errorf("speedtest: speed exceeds uint64 range")
	}

	return BitsPerSec(result), nil
}

// LatencyConfig controls a single latency measurement.
type LatencyConfig struct {
	// URL is the HTTP endpoint used for latency measurement.
	// Empty uses GoogleGenerate204HTTP.
	URL string

	// Timeout is the maximum time allowed for the round trip.
	// Zero (or negative) means no timeout is applied.
	Timeout time.Duration

	// MaxLatency causes MeasureLatency to return an error when the
	// measured RTT exceeds this threshold.
	MaxLatency time.Duration
}

// LatencyResult holds the outcome of a single latency measurement.
type LatencyResult struct {
	RTT        time.Duration
	MaxLatency time.Duration
}

// String returns the round trip time in human readable form.
func (r LatencyResult) String() string {
	return r.RTT.String()
}

// AboveMaximum reports whether the round trip time passes the
// configured maximum. It is always false when MaxLatency is zero.
func (r LatencyResult) AboveMaximum() bool {
	return r.MaxLatency > 0 && r.RTT > r.MaxLatency
}

const maxTestSize = 256 << 20 // 256 MB sanity ceiling for one test

// DownloadConfig controls one download measurement: one stream, slope
// rate after WarmUpSkip, stopping at MinSlopeDuration or Size ceiling.
type DownloadConfig struct {
	// Size is the ceiling and request size, in bytes. Default 512 KB.
	// Raise it (with MinSlopeDuration) for measured fast links.
	Size int64

	// WarmUpSkip is bytes ignored before the slope clock starts.
	// Default 128 KB.
	WarmUpSkip int64

	// MinSlopeDuration is the target slope window time. Default 300 ms.
	MinSlopeDuration time.Duration

	// MinSpeed is the minimum valid speed. Zero disables the check.
	// Default 5 Mbps.
	MinSpeed BitsPerSec

	// Timeout is the maximum total time, safety wall. Default 10 seconds.
	Timeout time.Duration
}

func DefaultDownloadConfig() DownloadConfig {
	return DownloadConfig{
		Size:             512 << 10,
		WarmUpSkip:       128 << 10,
		MinSlopeDuration: 300 * time.Millisecond,
		MinSpeed:         5 * Mbps,
		Timeout:          10 * time.Second,
	}
}

func (c DownloadConfig) Validate() error {
	if c.Size <= 0 || c.Size > maxTestSize {
		return fmt.Errorf("speedtest: download Size must be 1 to %d bytes", maxTestSize)
	}
	if c.WarmUpSkip < 0 {
		return fmt.Errorf("speedtest: download WarmUpSkip must not be negative")
	}
	if c.Size-c.WarmUpSkip < 64<<10 {
		return fmt.Errorf("speedtest: download Size must be at least WarmUpSkip + 64 KB")
	}
	if c.MinSlopeDuration < 100*time.Millisecond ||
		c.MinSlopeDuration > 5*time.Second {
		return fmt.Errorf("speedtest: download MinSlopeDuration must be 100ms to 5s")
	}
	if c.Timeout <= c.MinSlopeDuration {
		return fmt.Errorf("speedtest: download Timeout must be bigger than MinSlopeDuration")
	}
	return nil
}

// UploadConfig controls one upload measurement.
type UploadConfig struct {
	// Size is the large POST size, in bytes. Default 256 KB.
	// Raise it for measured fast links.
	Size int64

	// MinSpeed is the minimum valid speed. Zero disables the check.
	// Default 1 Mbps.
	MinSpeed BitsPerSec

	// Timeout is the maximum total time for both POSTs.
	// Default 10 seconds. A timeout before the first POST
	// finishes is a fail with no speed.
	Timeout time.Duration
}

func DefaultUploadConfig() UploadConfig {
	return UploadConfig{
		Size:     256 << 10,
		MinSpeed: 1 * Mbps,
		Timeout:  10 * time.Second,
	}
}

// MinUploadTimeout is the minimum upload timeout accepted by UploadConfig.
const MinUploadTimeout = 4 * time.Second

func (c UploadConfig) Validate() error {
	if c.Size <= 0 || c.Size > maxTestSize {
		return fmt.Errorf("speedtest: upload Size must be 1 to %d bytes", maxTestSize)
	}
	if c.Timeout < MinUploadTimeout {
		return fmt.Errorf("speedtest: upload Timeout must be at least 4s")
	}
	return nil
}
