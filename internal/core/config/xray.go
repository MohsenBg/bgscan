package config

import (
	"time"

	"github.com/MohsenBg/bgscan/internal/logger"
)

// XrayConfig defines configuration for Xray connectivity testing.
type XrayConfig struct {
	Workers              int              `toml:"workers" comment:"Concurrent Xray test workers. Range: 1-500. Higher = faster but more bandwidth."`
	ConnectivityTestType ConnectivityTest `toml:"connectivity_test_type" comment:"Test type: 0=connectivity only, 1=download, 2=upload, 3=both."`
	DownloadSpeed        int              `toml:"download_speed" comment:"Target download speed in Kbps. Range: 0-100000. Used when test type includes download."`
	UploadSpeed          int              `toml:"upload_speed" comment:"Target upload speed in Kbps. Range: 0-100000. Used when test type includes upload."`
	Timeout              DurationMS       `toml:"timeout" comment:"Max wait for latency test, in ms. Range: 100-60000."`
	SpeedTestTimeout     DurationMS       `toml:"speed_test_timeout" comment:"Max wait for download/upload speed test, in ms. Also determines bytes requested: timeout_s * speed_kbps * 1000 / 8. Range: 100-60000."`
	OutputPrefix         string           `toml:"output_prefix" comment:"Filename prefix for result files."`
	PreScanType          string           `toml:"pre_scan_type" comment:"Pre-scan test before Xray: tcp, icmp, http, or none (skip pre-scan)."`
	MaxConcurrentDials   int              `toml:"max_concurrent_dials" comment:"Max concurrent outbound dials process-wide. 0 = unlimited. Range: 0-10000."`
	DialMaxAttempts      int              `toml:"dial_max_attempts" comment:"Dial attempts per outbound dispatch. Range: 1-10."`
	DynamicPort          bool             `toml:"dynamic_port" comment:"Use the target's port when available; otherwise fall back to the outbound template's port."`
}

// DefaultXrayConfig returns the default Xray settings for the detected
// platform and resource tier. When the defaults table has no entry
// for the detected platform or tier, it logs a warning and falls
// back to the Desktop platform or the Mid tier.
func DefaultXrayConfig(log *logger.Logger) XrayConfig {
	platform := DetectPlatform()
	tier := SelectTier(CheckResources())

	tiers, ok := xrayDefaults[platform]
	if !ok {
		log.Warn("bgscan: no Xray defaults for platform %q, falling back to %q", platform, Desktop)
		platform = Desktop
		tiers = xrayDefaults[platform]
	}

	cfg, ok := tiers[tier]
	if !ok {
		log.Warn("bgscan: no Xray defaults for platform %q tier %q, falling back to %q", platform, tier, Mid)
		cfg = tiers[Mid]
	}

	return cfg
}

// xrayBase holds fields shared across every platform/tier.
func xrayBase() XrayConfig {
	return XrayConfig{
		ConnectivityTestType: Both,
		OutputPrefix:         "xray_",
		PreScanType:          "tcp",
		DynamicPort:          false,
	}
}

var xrayDefaults = map[Platform]map[Tier]XrayConfig{
	Server: {
		Low:  withXray(xrayBase(), 16, 50, 25, 2*time.Second, 6*time.Second, 128, 2),
		Mid:  withXray(xrayBase(), 32, 100, 50, 2*time.Second, 6*time.Second, 256, 3),
		High: withXray(xrayBase(), 64, 200, 100, 2*time.Second, 5*time.Second, 512, 3),
	},
	Desktop: {
		Low:  withXray(xrayBase(), 8, 50, 25, 3*time.Second, 6*time.Second, 64, 2),
		Mid:  withXray(xrayBase(), 16, 100, 50, 2*time.Second, 6*time.Second, 128, 3),
		High: withXray(xrayBase(), 32, 150, 75, 2*time.Second, 5*time.Second, 256, 3),
	},
	Android: {
		Low:  withXray(xrayBase(), 4, 20, 10, 3*time.Second, 6*time.Second, 32, 2),
		Mid:  withXray(xrayBase(), 8, 50, 25, 2*time.Second, 6*time.Second, 64, 3),
		High: withXray(xrayBase(), 16, 80, 40, 2*time.Second, 6*time.Second, 128, 3),
	},
}

func withXray(
	base XrayConfig,
	workers, downloadSpeed, uploadSpeed int,
	timeout, speedTestTimeout time.Duration,
	maxConcurrentDials, dialMaxAttempts int,
) XrayConfig {
	base.Workers = workers
	base.DownloadSpeed = downloadSpeed
	base.UploadSpeed = uploadSpeed
	base.Timeout = NewDurationMS(timeout)
	base.SpeedTestTimeout = NewDurationMS(speedTestTimeout)
	base.MaxConcurrentDials = maxConcurrentDials
	base.DialMaxAttempts = dialMaxAttempts
	return base
}
