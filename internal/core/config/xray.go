package config

import (
	"time"

	"github.com/MohsenBg/bgscan/internal/logger"
)

// XrayConfig defines configuration for Xray connectivity testing.
type XrayConfig struct {
	Workers                   int              `toml:"workers" comment:"Concurrent Xray test workers. Range: 1-500. Higher = faster but more bandwidth."`
	ConnectivityTestType      ConnectivityTest `toml:"connectivity_test_type" comment:"Test type: 0=connectivity only, 1=download, 2=upload, 3=both."`
	MinDownloadSpeed          int              `toml:"min_download_speed" comment:"Minimum download speed in Kbps required to pass. 0 disables the check."`
	MinUploadSpeed            int              `toml:"min_upload_speed" comment:"Minimum upload speed in Kbps required to pass. 0 disables the check."`
	Timeout                   DurationMS       `toml:"timeout" comment:"Max wait for latency test, in ms. Range: 100-60000."`
	SpeedTestDownloadSize     int              `toml:"speed_test_download_size" comment:"Download speed-test size ceiling in KB. Range: 1-262144."`
	SpeedTestUploadSize       int              `toml:"speed_test_upload_size" comment:"Upload speed-test size in KB. Range: 1-262144."`
	WarmUpSkip                int              `toml:"warm_up_skip" comment:"Download bytes ignored before the slope clock starts, in KB. Range: 0-262143."`
	SpeedTestMinSlopeDuration DurationMS       `toml:"speed_test_min_slope_duration" comment:"Minimum speed-test measurement window, in ms. Range: 100-5000."`
	SpeedTestDownloadTimeout  DurationMS       `toml:"speed_test_download_timeout" comment:"Max time for a download speed test, in ms. Range: 100-60000."`
	SpeedTestUploadTimeout    DurationMS       `toml:"speed_test_upload_timeout" comment:"Max time for an upload speed test, in ms. Range: 100-60000."`
	SpeedTestConcurrency      int              `toml:"speed_test_concurrency" comment:"Max speed tests (download/upload) running at once across workers. Range: 1-16."`
	OutputPrefix              string           `toml:"output_prefix" comment:"Filename prefix for result files."`
	PreScanType               string           `toml:"pre_scan_type" comment:"Pre-scan test before Xray: tcp, icmp, http, or none (skip pre-scan)."`
	MaxConcurrentDials        int              `toml:"max_concurrent_dials" comment:"Max concurrent outbound dials process-wide. 0 = unlimited. Range: 0-10000."`
	DialMaxAttempts           int              `toml:"dial_max_attempts" comment:"Dial attempts per outbound dispatch. Range: 1-10."`
	DynamicPort               bool             `toml:"dynamic_port" comment:"Use the target's port when available; otherwise fall back to the outbound template's port."`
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
		ConnectivityTestType:      Both,
		OutputPrefix:              "xray_",
		PreScanType:               "tcp",
		DynamicPort:               false,
		SpeedTestDownloadSize:     512,
		SpeedTestUploadSize:       256,
		WarmUpSkip:                128,
		SpeedTestMinSlopeDuration: NewDurationMS(300 * time.Millisecond),
		SpeedTestDownloadTimeout:  NewDurationMS(10 * time.Second),
		SpeedTestUploadTimeout:    NewDurationMS(10 * time.Second),
		SpeedTestConcurrency:      2,
	}
}

var xrayDefaults = map[Platform]map[Tier]XrayConfig{
	Server: {
		Low:  withXray(xrayBase(), 16, 50, 25, 2*time.Second, 128, 2),
		Mid:  withXray(xrayBase(), 32, 100, 50, 2*time.Second, 256, 3),
		High: withXray(xrayBase(), 64, 200, 100, 2*time.Second, 512, 3),
	},
	Desktop: {
		Low:  withXray(xrayBase(), 8, 50, 25, 3*time.Second, 64, 2),
		Mid:  withXray(xrayBase(), 16, 100, 50, 2*time.Second, 128, 3),
		High: withXray(xrayBase(), 32, 150, 75, 2*time.Second, 256, 3),
	},
	Android: {
		Low:  withXray(xrayBase(), 4, 20, 10, 3*time.Second, 32, 2),
		Mid:  withXray(xrayBase(), 8, 50, 25, 2*time.Second, 64, 3),
		High: withXray(xrayBase(), 16, 80, 40, 2*time.Second, 128, 3),
	},
}

func withXray(
	base XrayConfig,
	workers, minDownloadSpeed, minUploadSpeed int,
	timeout time.Duration,
	maxConcurrentDials, dialMaxAttempts int,
) XrayConfig {
	base.Workers = workers
	base.MinDownloadSpeed = minDownloadSpeed
	base.MinUploadSpeed = minUploadSpeed
	base.Timeout = NewDurationMS(timeout)
	base.MaxConcurrentDials = maxConcurrentDials
	base.DialMaxAttempts = dialMaxAttempts
	return base
}
