package validate

import (
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/config"
)

// TestHTTPConfig checks ValidateHTTP and NormalizeHTTP on valid and invalid HTTP configs.
func TestHTTPConfig(t *testing.T) {
	def := config.DefaultHTTPConfig(nil)

	makeValidHTTP := func() config.HTTPConfig {
		return config.HTTPConfig{
			Workers:             100,
			ScanMode:            config.HTTPScanModeCDN,
			Host:                "example.com",
			ServerName:          "example.com",
			Port:                443,
			Protocol:            "https",
			Timeout:             config.NewDurationMS(5 * time.Second),
			Version:             "http2",
			MinTLSVersion:       "tls1.2",
			MaxTLSVersion:       "tls1.3",
			OutputPrefix:        "http-scan",
			AcceptedStatusCodes: []int{200, 301, 302},
		}
	}

	tests := []struct {
		name          string
		mutateCfg     func(*config.HTTPConfig)
		wantErrKeys   []Field
		wantWarnCount int
		checkFixed    func(t *testing.T, cfg *config.HTTPConfig)
	}{
		{
			name:          "valid config",
			mutateCfg:     func(c *config.HTTPConfig) {},
			wantErrKeys:   nil,
			wantWarnCount: 0,
			checkFixed:    func(t *testing.T, c *config.HTTPConfig) {},
		},
		{
			name: "Workers too low",
			mutateCfg: func(c *config.HTTPConfig) {
				c.Workers = MinHTTPWorkers - 1
			},
			wantErrKeys:   []Field{FieldWorkers},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.HTTPConfig) {
				if c.Workers != def.Workers {
					t.Errorf("Workers = %d, want %d", c.Workers, def.Workers)
				}
			},
		},
		{
			name: "Workers too high",
			mutateCfg: func(c *config.HTTPConfig) {
				c.Workers = MaxHTTPWorkers + 1
			},
			wantErrKeys:   []Field{FieldWorkers},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.HTTPConfig) {
				if c.Workers != def.Workers {
					t.Errorf("Workers = %d, want %d", c.Workers, def.Workers)
				}
			},
		},
		{
			name: "ScanMode invalid",
			mutateCfg: func(c *config.HTTPConfig) {
				c.ScanMode = "invalid"
			},
			wantErrKeys:   []Field{FieldScanMode},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.HTTPConfig) {
				if c.ScanMode != def.ScanMode {
					t.Errorf("ScanMode = %q, want %q", c.ScanMode, def.ScanMode)
				}
			},
		},
		{
			name: "Port invalid",
			mutateCfg: func(c *config.HTTPConfig) {
				c.Port = MaxHTTPPort + 1
			},
			wantErrKeys:   []Field{FieldPort},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.HTTPConfig) {
				if c.Port != def.Port {
					t.Errorf("Port = %d, want %d", c.Port, def.Port)
				}
			},
		},
		{
			name: "Host and ServerName invalid",
			mutateCfg: func(c *config.HTTPConfig) {
				c.Host = "invalid_host!"
				c.ServerName = "invalid_sni:123"
			},
			wantErrKeys:   []Field{FieldHost, FieldServerName},
			wantWarnCount: 2,
			checkFixed: func(t *testing.T, c *config.HTTPConfig) {
				if c.Host != def.Host {
					t.Errorf("Host = %q, want %q", c.Host, def.Host)
				}

				if c.ServerName != def.ServerName {
					t.Errorf("ServerName = %q, want %q", c.ServerName, def.ServerName)
				}
			},
		},
		{
			name: "Protocol and Version invalid",
			mutateCfg: func(c *config.HTTPConfig) {
				c.Protocol = "ftp"
				c.Version = "http4"
			},
			wantErrKeys:   []Field{FieldProtocol, FieldVersion},
			wantWarnCount: 2,
			checkFixed: func(t *testing.T, c *config.HTTPConfig) {
				if c.Protocol != def.Protocol {
					t.Errorf("Protocol = %q, want %q", c.Protocol, def.Protocol)
				}

				if c.Version != def.Version {
					t.Errorf("Version = %q, want %q", c.Version, def.Version)
				}
			},
		},
		{
			name: "Timeout too high",
			mutateCfg: func(c *config.HTTPConfig) {
				c.Timeout = config.NewDurationMS(MaxHTTPTimeout + time.Second)
			},
			wantErrKeys:   []Field{FieldTimeout},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.HTTPConfig) {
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
			name: "TLS versions invalid",
			mutateCfg: func(c *config.HTTPConfig) {
				c.MinTLSVersion = "min-tls-invalid"
				c.MaxTLSVersion = "max-tls-invalid"
			},
			wantErrKeys:   []Field{FieldMinTLSVersion, FieldMaxTLSVersion},
			wantWarnCount: 2,
			checkFixed: func(t *testing.T, c *config.HTTPConfig) {
				if c.MinTLSVersion != def.MinTLSVersion {
					t.Errorf(
						"MinTLSVersion = %q, want %q",
						c.MinTLSVersion,
						def.MinTLSVersion,
					)
				}

				if c.MaxTLSVersion != def.MaxTLSVersion {
					t.Errorf(
						"MaxTLSVersion = %q, want %q",
						c.MaxTLSVersion,
						def.MaxTLSVersion,
					)
				}
			},
		},
		{
			name: "TLS Version order invalid",
			mutateCfg: func(c *config.HTTPConfig) {
				c.MinTLSVersion = "tls1.3"
				c.MaxTLSVersion = "tls1.0"
			},
			wantErrKeys:   []Field{FieldMinTLSVersion, FieldMaxTLSVersion},
			wantWarnCount: 1,
			checkFixed: func(t *testing.T, c *config.HTTPConfig) {
				if c.MinTLSVersion != def.MinTLSVersion {
					t.Errorf(
						"MinTLSVersion = %q, want %q",
						c.MinTLSVersion,
						def.MinTLSVersion,
					)
				}

				if c.MaxTLSVersion != def.MaxTLSVersion {
					t.Errorf(
						"MaxTLSVersion = %q, want %q",
						c.MaxTLSVersion,
						def.MaxTLSVersion,
					)
				}
			},
		},
		{
			name: "OutputPrefix and AcceptedStatusCodes invalid",
			mutateCfg: func(c *config.HTTPConfig) {
				c.OutputPrefix = ""
				c.AcceptedStatusCodes = []int{999}
			},
			wantErrKeys:   []Field{FieldOutputPrefix, FieldAcceptedStatusCodes},
			wantWarnCount: 2,
			checkFixed: func(t *testing.T, c *config.HTTPConfig) {
				if c.OutputPrefix != def.OutputPrefix {
					t.Errorf(
						"OutputPrefix = %q, want %q",
						c.OutputPrefix,
						def.OutputPrefix,
					)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := makeValidHTTP()
			tt.mutateCfg(&cfg)

			errs := ValidateHTTP(cfg)

			if len(errs) != len(tt.wantErrKeys) {
				t.Errorf(
					"ValidateHTTP() returned %d errors, want %d. Errors: %v",
					len(errs),
					len(tt.wantErrKeys),
					errs,
				)
			}

			for _, key := range tt.wantErrKeys {
				if _, ok := errs[key]; !ok {
					t.Errorf(
						"ValidateHTTP() missing expected error for key %q",
						key,
					)
				}
			}

			cfg = makeValidHTTP()
			tt.mutateCfg(&cfg)

			warns := NormalizeHTTP(&cfg)

			if len(warns) != tt.wantWarnCount {
				t.Errorf(
					"NormalizeHTTP() returned %d warnings, want %d. Warnings: %v",
					len(warns),
					tt.wantWarnCount,
					warns,
				)
			}

			tt.checkFixed(t, &cfg)
		})
	}
}
