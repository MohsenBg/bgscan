package validate

import (
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/config"
)

// TestXrayConfig checks ValidateXray and NormalizeXray on valid and invalid Xray configs.
func TestXrayConfig(t *testing.T) {
	def := config.DefaultXrayConfig(nil)

	tests := []struct {
		name          string
		mutateCfg     func(*config.XrayConfig)
		wantErrKeys   []Field
		wantWarnCount int
		checkFixed    func(t *testing.T, cfg *config.XrayConfig)
	}{
		{
			name:          "valid config",
			mutateCfg:     func(c *config.XrayConfig) {},
			wantErrKeys:   nil,
			wantWarnCount: 0,
			checkFixed:    func(t *testing.T, c *config.XrayConfig) {},
		},
		{
			name: "Workers too low",
			mutateCfg: func(c *config.XrayConfig) {
				c.Workers = MinXrayWorkers - 1
			},
			wantErrKeys:   []Field{FieldWorkers},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.Workers != def.Workers {
					t.Errorf("Workers = %d, want %d", c.Workers, def.Workers)
				}
			},
		},
		{
			name: "Workers too high",
			mutateCfg: func(c *config.XrayConfig) {
				c.Workers = MaxXrayWorkers + 1
			},
			wantErrKeys:   []Field{FieldWorkers},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.Workers != def.Workers {
					t.Errorf("Workers = %d, want %d", c.Workers, def.Workers)
				}
			},
		},
		{
			name: "ConnectivityTestType invalid",
			mutateCfg: func(c *config.XrayConfig) {
				c.ConnectivityTestType = 99
			},
			wantErrKeys:   []Field{FieldConnectivityTestType},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.ConnectivityTestType != def.ConnectivityTestType {
					t.Errorf(
						"ConnectivityTestType = %d, want %d",
						c.ConnectivityTestType,
						def.ConnectivityTestType,
					)
				}
			},
		},
		{
			name: "MinDownloadSpeed too low",
			mutateCfg: func(c *config.XrayConfig) {
				c.MinDownloadSpeed = MinXrayDownloadSpeed - 1
			},
			wantErrKeys:   []Field{FieldMinDownloadSpeed},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.MinDownloadSpeed != def.MinDownloadSpeed {
					t.Errorf("MinDownloadSpeed = %d, want %d", c.MinDownloadSpeed, def.MinDownloadSpeed)
				}
			},
		},
		{
			name: "MinDownloadSpeed too high",
			mutateCfg: func(c *config.XrayConfig) {
				c.MinDownloadSpeed = MaxXrayDownloadSpeed + 1
			},
			wantErrKeys:   []Field{FieldMinDownloadSpeed},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.MinDownloadSpeed != def.MinDownloadSpeed {
					t.Errorf("MinDownloadSpeed = %d, want %d", c.MinDownloadSpeed, def.MinDownloadSpeed)
				}
			},
		},
		{
			name: "MinUploadSpeed too low",
			mutateCfg: func(c *config.XrayConfig) {
				c.MinUploadSpeed = MinXrayUploadSpeed - 1
			},
			wantErrKeys:   []Field{FieldMinUploadSpeed},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.MinUploadSpeed != def.MinUploadSpeed {
					t.Errorf("MinUploadSpeed = %d, want %d", c.MinUploadSpeed, def.MinUploadSpeed)
				}
			},
		},
		{
			name: "MinUploadSpeed too high",
			mutateCfg: func(c *config.XrayConfig) {
				c.MinUploadSpeed = MaxXrayUploadSpeed + 1
			},
			wantErrKeys:   []Field{FieldMinUploadSpeed},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.MinUploadSpeed != def.MinUploadSpeed {
					t.Errorf("MinUploadSpeed = %d, want %d", c.MinUploadSpeed, def.MinUploadSpeed)
				}
			},
		},
		{
			name: "Timeout too low",
			mutateCfg: func(c *config.XrayConfig) {
				c.Timeout = config.NewDurationMS(MinXrayTimeout - 2*time.Millisecond)
			},
			wantErrKeys:   []Field{FieldTimeout},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.Timeout.Duration() != def.Timeout.Duration() {
					t.Errorf(
						"Timeout = %v, want %v",
						c.Timeout.Duration(),
						def.Timeout.Duration(),
					)
				}
			},
		},
		{
			name: "Timeout too high",
			mutateCfg: func(c *config.XrayConfig) {
				c.Timeout = config.NewDurationMS(MaxXrayTimeout + time.Second)
			},
			wantErrKeys:   []Field{FieldTimeout},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.Timeout.Duration() != def.Timeout.Duration() {
					t.Errorf(
						"Timeout = %v, want %v",
						c.Timeout.Duration(),
						def.Timeout.Duration(),
					)
				}
			},
		},
		{
			name: "PreScanType invalid",
			mutateCfg: func(c *config.XrayConfig) {
				c.PreScanType = "invalid"
			},
			wantErrKeys:   []Field{FieldPreScanType},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.PreScanType != def.PreScanType {
					t.Errorf(
						"PreScanType = %q, want %q",
						c.PreScanType,
						def.PreScanType,
					)
				}
			},
		},
		{
			name: "OutputPrefix empty",
			mutateCfg: func(c *config.XrayConfig) {
				c.OutputPrefix = ""
			},
			wantErrKeys:   []Field{FieldOutputPrefix},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.OutputPrefix != def.OutputPrefix {
					t.Errorf(
						"OutputPrefix = %q, want %q",
						c.OutputPrefix,
						def.OutputPrefix,
					)
				}
			},
		},
		{
			name: "MaxConcurrentDials too low",
			mutateCfg: func(c *config.XrayConfig) {
				c.MaxConcurrentDials = MinXrayMaxConcurrentDials - 1
			},
			wantErrKeys:   []Field{FieldMaxConcurrentDials},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.MaxConcurrentDials != def.MaxConcurrentDials {
					t.Errorf("MaxConcurrentDials = %d, want %d", c.MaxConcurrentDials, def.MaxConcurrentDials)
				}
			},
		},
		{
			name: "MaxConcurrentDials too high",
			mutateCfg: func(c *config.XrayConfig) {
				c.MaxConcurrentDials = MaxXrayMaxConcurrentDials + 1
			},
			wantErrKeys:   []Field{FieldMaxConcurrentDials},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.MaxConcurrentDials != def.MaxConcurrentDials {
					t.Errorf("MaxConcurrentDials = %d, want %d", c.MaxConcurrentDials, def.MaxConcurrentDials)
				}
			},
		},
		{
			name: "DialMaxAttempts too low",
			mutateCfg: func(c *config.XrayConfig) {
				c.DialMaxAttempts = MinXrayDialMaxAttempts - 1
			},
			wantErrKeys:   []Field{FieldDialMaxAttempts},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.DialMaxAttempts != def.DialMaxAttempts {
					t.Errorf("DialMaxAttempts = %d, want %d", c.DialMaxAttempts, def.DialMaxAttempts)
				}
			},
		},
		{
			name: "MaxConcurrentDials zero means unlimited",
			mutateCfg: func(c *config.XrayConfig) {
				c.MaxConcurrentDials = 0
			},
			wantErrKeys:   nil,
			wantWarnCount: 0,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.MaxConcurrentDials != 0 {
					t.Errorf("MaxConcurrentDials = %d, want 0", c.MaxConcurrentDials)
				}
			},
		},
		{
			name: "DialMaxAttempts too high",
			mutateCfg: func(c *config.XrayConfig) {
				c.DialMaxAttempts = MaxXrayDialMaxAttempts + 1
			},
			wantErrKeys:   []Field{FieldDialMaxAttempts},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.DialMaxAttempts != def.DialMaxAttempts {
					t.Errorf("DialMaxAttempts = %d, want %d", c.DialMaxAttempts, def.DialMaxAttempts)
				}
			},
		},
		{
			name: "SpeedTestConcurrency too low",
			mutateCfg: func(c *config.XrayConfig) {
				c.SpeedTestConcurrency = MinXraySpeedTestConcurrency - 1
			},
			wantErrKeys:   []Field{FieldSpeedTestConcurrency},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.SpeedTestConcurrency != def.SpeedTestConcurrency {
					t.Errorf("SpeedTestConcurrency = %d, want %d", c.SpeedTestConcurrency, def.SpeedTestConcurrency)
				}
			},
		},
		{
			name: "SpeedTestConcurrency too high",
			mutateCfg: func(c *config.XrayConfig) {
				c.SpeedTestConcurrency = MaxXraySpeedTestConcurrency + 1
			},
			wantErrKeys:   []Field{FieldSpeedTestConcurrency},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.SpeedTestConcurrency != def.SpeedTestConcurrency {
					t.Errorf("SpeedTestConcurrency = %d, want %d", c.SpeedTestConcurrency, def.SpeedTestConcurrency)
				}
			},
		},
		{
			name: "SpeedTestDownloadSize too low",
			mutateCfg: func(c *config.XrayConfig) {
				c.SpeedTestDownloadSize = MinXraySpeedTestSizeKB - 1
			},
			wantErrKeys:   []Field{FieldSpeedTestDownloadSize},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.SpeedTestDownloadSize != def.SpeedTestDownloadSize {
					t.Errorf("SpeedTestDownloadSize = %d, want %d", c.SpeedTestDownloadSize, def.SpeedTestDownloadSize)
				}
			},
		},
		{
			name: "SpeedTestUploadSize too high",
			mutateCfg: func(c *config.XrayConfig) {
				c.SpeedTestUploadSize = MaxXraySpeedTestSizeKB + 1
			},
			wantErrKeys:   []Field{FieldSpeedTestUploadSize},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.SpeedTestUploadSize != def.SpeedTestUploadSize {
					t.Errorf("SpeedTestUploadSize = %d, want %d", c.SpeedTestUploadSize, def.SpeedTestUploadSize)
				}
			},
		},
		{
			name: "SpeedTestDownloadSize too close to slope skip",
			mutateCfg: func(c *config.XrayConfig) {
				c.WarmUpSkip = 0
				c.SpeedTestDownloadSize = 63
			},
			wantErrKeys:   []Field{FieldSpeedTestDownloadSize},
			wantWarnCount: 0,
			checkFixed:    func(t *testing.T, c *config.XrayConfig) {},
		},
		{
			name: "SpeedTestUploadTimeout too low",
			mutateCfg: func(c *config.XrayConfig) {
				c.SpeedTestUploadTimeout = config.NewDurationMS(MinXrayUploadTimeout - 2*time.Millisecond)
			},
			wantErrKeys:   []Field{FieldSpeedTestUploadTimeout},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.SpeedTestUploadTimeout != def.SpeedTestUploadTimeout {
					t.Errorf(
						"SpeedTestUploadTimeout = %v, want %v",
						c.SpeedTestUploadTimeout,
						def.SpeedTestUploadTimeout,
					)
				}
			},
		},
		{
			name: "SpeedTestUploadTimeout too high",
			mutateCfg: func(c *config.XrayConfig) {
				c.SpeedTestUploadTimeout = config.NewDurationMS(MaxXrayTimeout + time.Second)
			},
			wantErrKeys:   []Field{FieldSpeedTestUploadTimeout},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.XrayConfig) {
				if c.SpeedTestUploadTimeout != def.SpeedTestUploadTimeout {
					t.Errorf(
						"SpeedTestUploadTimeout = %v, want %v",
						c.SpeedTestUploadTimeout,
						def.SpeedTestUploadTimeout,
					)
				}
			},
		},
		{
			name: "SpeedTestUploadTimeout at minimum",
			mutateCfg: func(c *config.XrayConfig) {
				c.SpeedTestUploadTimeout = config.NewDurationMS(MinXrayUploadTimeout)
			},
			wantErrKeys:   nil,
			wantWarnCount: 0,
			checkFixed:    func(t *testing.T, c *config.XrayConfig) {},
		},
		{
			name: "SpeedTestDownloadTimeout not above min slope duration",
			mutateCfg: func(c *config.XrayConfig) {
				c.SpeedTestDownloadTimeout = c.SpeedTestMinSlopeDuration
			},
			wantErrKeys:   []Field{FieldSpeedTestDownloadTimeout},
			wantWarnCount: 0,
			checkFixed:    func(t *testing.T, c *config.XrayConfig) {},
		},
		{
			name: "SpeedTestUploadTimeout not above min slope duration",
			mutateCfg: func(c *config.XrayConfig) {
				c.SpeedTestMinSlopeDuration = config.NewDurationMS(MaxXraySpeedTestMinSlopeDuration)
				c.SpeedTestUploadTimeout = config.NewDurationMS(MinXrayUploadTimeout)
			},
			wantErrKeys:   []Field{FieldSpeedTestUploadTimeout},
			wantWarnCount: 0,
			checkFixed:    func(t *testing.T, c *config.XrayConfig) {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := def
			tt.mutateCfg(&cfg)

			errs := ValidateXray(cfg)

			if len(errs) != len(tt.wantErrKeys) {
				t.Errorf(
					"ValidateXray() returned %d errors, want %d. Errors: %v",
					len(errs),
					len(tt.wantErrKeys),
					errs,
				)
			}

			for _, key := range tt.wantErrKeys {
				if _, ok := errs[key]; !ok {
					t.Errorf(
						"ValidateXray() missing expected error for key %q",
						key,
					)
				}
			}

			cfg = def
			tt.mutateCfg(&cfg)

			warns := NormalizeXray(&cfg)

			if len(warns) != tt.wantWarnCount {
				t.Errorf(
					"NormalizeXray() returned %d warnings, want %d. Warnings: %v",
					len(warns),
					tt.wantWarnCount,
					warns,
				)
			}

			tt.checkFixed(t, &cfg)
		})
	}
}
