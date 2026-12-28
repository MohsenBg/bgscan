package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/MohsenBg/bgscan/internal/logger"
)

// HTTPScanMode selects how the HTTP probe builds each request.
type HTTPScanMode string

const (
	HTTPScanModeDirect HTTPScanMode = "direct" // direct probes each target's own host and path.
	HTTPScanModeCDN    HTTPScanMode = "cdn"    // cdn scans target IPs with the configured Host and SNI.
)

// ParseHTTPScanMode converts a raw scan-mode string into an HTTPScanMode.
// An empty value means the default mode (cdn).
func ParseHTTPScanMode(s string) (HTTPScanMode, error) {
	mode := HTTPScanMode(strings.ToLower(strings.TrimSpace(s)))

	switch mode {
	case "":
		return HTTPScanModeCDN, nil
	case HTTPScanModeCDN, HTTPScanModeDirect:
		return mode, nil
	default:
		return "", fmt.Errorf(
			"invalid HTTP scan mode %q: want %q or %q",
			s,
			HTTPScanModeCDN,
			HTTPScanModeDirect,
		)
	}
}

// HTTPConfig defines configuration for HTTP probing and TLS validation.
type HTTPConfig struct {
	Workers             int          `toml:"workers" comment:"Concurrent HTTP workers. Range: 1-1000."`
	ScanMode            HTTPScanMode `toml:"scan_mode" comment:"HTTP scan mode: cdn (target IP + configured Host/SNI) or direct (each target as written)."`
	Host                string       `toml:"host" comment:"Fixed Host header and default SNI used in cdn scan mode."`
	ServerName          string       `toml:"server_name" comment:"TLS SNI override. Empty = use Host when applicable."`
	Port                int          `toml:"port" comment:"Default HTTP port. Used when dynamic port is disabled or the target has no port."`
	DynamicPort         bool         `toml:"dynamic_port" comment:"Use the target's port when available; otherwise fall back to the configured Port."`
	Protocol            string       `toml:"protocol" comment:"Protocol: http or https."`
	Version             string       `toml:"version" comment:"HTTP version: h1, h2, h1,h2, h3."`
	Fingerprint         string       `toml:"fingerprint" comment:"uTLS fingerprint. Empty = standard crypto/tls."`
	TLSValidation       bool         `toml:"tls_validation" comment:"Validate TLS certificates."`
	MinTLSVersion       string       `toml:"min_tls_version" comment:"Minimum TLS version."`
	MaxTLSVersion       string       `toml:"max_tls_version" comment:"Maximum TLS version."`
	Timeout             DurationMS   `toml:"timeout" comment:"Maximum HTTP response wait, in ms."`
	OutputPrefix        string       `toml:"output_prefix" comment:"Filename prefix for result files."`
	AcceptedStatusCodes []int        `toml:"accepted_status_codes" comment:"HTTP status codes to accept. Empty = accept all."`
}

// DefaultHTTPConfig returns the default HTTP settings for the detected
// platform and resource tier. When the defaults table has no entry
// for the detected platform or tier, it logs a warning and falls
// back to the Desktop platform or the Mid tier.
func DefaultHTTPConfig(log *logger.Logger) HTTPConfig {
	platform := DetectPlatform()
	tier := SelectTier(CheckResources())

	tiers, ok := httpDefaults[platform]
	if !ok {
		log.Warn("bgscan: no HTTP defaults for platform %q, falling back to %q", platform, Desktop)
		platform = Desktop
		tiers = httpDefaults[platform]
	}

	cfg, ok := tiers[tier]
	if !ok {
		log.Warn("bgscan: no HTTP defaults for platform %q tier %q, falling back to %q", platform, tier, Mid)
		cfg = tiers[Mid]
	}

	return cfg
}

// httpBase holds fields shared across every platform and tier.
// Only Workers and Timeout vary by platform and tier for HTTP probing.
func httpBase() HTTPConfig {
	return HTTPConfig{
		Host:                "www.cloudflare.com",
		ScanMode:            HTTPScanModeCDN,
		Port:                443,
		Protocol:            "https",
		Version:             "h1,h2",
		TLSValidation:       true,
		MinTLSVersion:       "tls1.1",
		MaxTLSVersion:       "tls1.3",
		OutputPrefix:        "http_",
		AcceptedStatusCodes: []int{},
	}
}

var httpDefaults = map[Platform]map[Tier]HTTPConfig{
	Server: {
		Low:  withHTTP(httpBase(), 50, 4*time.Second),
		Mid:  withHTTP(httpBase(), 200, 3*time.Second),
		High: withHTTP(httpBase(), 500, 2*time.Second),
	},
	Desktop: {
		Low:  withHTTP(httpBase(), 20, 4*time.Second),
		Mid:  withHTTP(httpBase(), 50, 4*time.Second),
		High: withHTTP(httpBase(), 100, 3*time.Second),
	},
	Android: {
		Low:  withHTTP(httpBase(), 5, 5*time.Second),
		Mid:  withHTTP(httpBase(), 15, 5*time.Second),
		High: withHTTP(httpBase(), 30, 4*time.Second),
	},
}

// withHTTP returns a copy of base with Workers and Timeout overridden.
func withHTTP(base HTTPConfig, workers int, timeout time.Duration) HTTPConfig {
	base.Workers = workers
	base.Timeout = NewDurationMS(timeout)
	return base
}
