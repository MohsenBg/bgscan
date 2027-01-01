package validate

import (
	"fmt"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/config"
)

var allowedPreScanTypes = []string{
	"tcp",
	"icmp",
	"none",
	"http",
}

// Xray validation limits. NormalizeXray replaces values outside
// these bounds with defaults.
const (
	MinXrayWorkers = 1
	MaxXrayWorkers = 500

	MinXrayDownloadSpeed = 0
	MaxXrayDownloadSpeed = 100000

	MinXrayUploadSpeed = 0
	MaxXrayUploadSpeed = 100000

	MinXrayMaxConcurrentDials = 0
	MaxXrayMaxConcurrentDials = 10000

	MinXrayDialMaxAttempts = 1
	MaxXrayDialMaxAttempts = 10

	MinXraySpeedTestConcurrency = 1
	MaxXraySpeedTestConcurrency = 16

	MinXraySpeedTestSizeKB = 1
	MaxXraySpeedTestSizeKB = 262144

	MinXrayWarmUpSkipKB = 0
	MaxXrayWarmUpSkipKB = 262143
)

const (
	MinXrayTimeout                   = 100 * time.Millisecond
	MaxXrayTimeout                   = 60 * time.Second
	MinXrayUploadTimeout             = 4 * time.Second
	MinXraySpeedTestMinSlopeDuration = 100 * time.Millisecond
	MaxXraySpeedTestMinSlopeDuration = 5 * time.Second
)

// ValidateXray strictly validates an XrayConfig and returns errors by field name.
func ValidateXray(cfg config.XrayConfig) map[Field]error {
	errs := map[Field]error{}

	if err := checkInt(
		"Workers",
		cfg.Workers,
		MinXrayWorkers,
		MaxXrayWorkers,
	); err != nil {
		errs[FieldWorkers] = err
	}

	if !cfg.ConnectivityTestType.IsValid() {
		errs[FieldConnectivityTestType] = errInvalidConnectivityTest()
	}

	if err := checkInt(
		"MinDownloadSpeed",
		cfg.MinDownloadSpeed,
		MinXrayDownloadSpeed,
		MaxXrayDownloadSpeed,
	); err != nil {
		errs[FieldMinDownloadSpeed] = err
	}

	if err := checkInt(
		"MinUploadSpeed",
		cfg.MinUploadSpeed,
		MinXrayUploadSpeed,
		MaxXrayUploadSpeed,
	); err != nil {
		errs[FieldMinUploadSpeed] = err
	}

	if err := checkDuration(
		"Timeout",
		cfg.Timeout.Duration(),
		MinXrayTimeout,
		MaxXrayTimeout,
	); err != nil {
		errs[FieldTimeout] = err
	}

	if err := checkInt(
		"SpeedTestDownloadSize",
		cfg.SpeedTestDownloadSize,
		MinXraySpeedTestSizeKB,
		MaxXraySpeedTestSizeKB,
	); err != nil {
		errs[FieldSpeedTestDownloadSize] = err
	}

	if err := checkInt(
		"SpeedTestUploadSize",
		cfg.SpeedTestUploadSize,
		MinXraySpeedTestSizeKB,
		MaxXraySpeedTestSizeKB,
	); err != nil {
		errs[FieldSpeedTestUploadSize] = err
	}

	if err := checkInt(
		"WarmUpSkip",
		cfg.WarmUpSkip,
		MinXrayWarmUpSkipKB,
		MaxXrayWarmUpSkipKB,
	); err != nil {
		errs[FieldWarmUpSkip] = err
	}

	if err := checkDuration(
		"SpeedTestMinSlopeDuration",
		cfg.SpeedTestMinSlopeDuration.Duration(),
		MinXraySpeedTestMinSlopeDuration,
		MaxXraySpeedTestMinSlopeDuration,
	); err != nil {
		errs[FieldSpeedTestMinSlopeDuration] = err
	}

	if err := checkDuration(
		"SpeedTestDownloadTimeout",
		cfg.SpeedTestDownloadTimeout.Duration(),
		MinXrayTimeout,
		MaxXrayTimeout,
	); err != nil {
		errs[FieldSpeedTestDownloadTimeout] = err
	}

	if err := checkDuration(
		"SpeedTestUploadTimeout",
		cfg.SpeedTestUploadTimeout.Duration(),
		MinXrayUploadTimeout,
		MaxXrayTimeout,
	); err != nil {
		errs[FieldSpeedTestUploadTimeout] = err
	}

	if err := checkInt(
		"SpeedTestConcurrency",
		cfg.SpeedTestConcurrency,
		MinXraySpeedTestConcurrency,
		MaxXraySpeedTestConcurrency,
	); err != nil {
		errs[FieldSpeedTestConcurrency] = err
	}

	if _, ok := errs[FieldSpeedTestDownloadSize]; !ok {
		if _, ok := errs[FieldWarmUpSkip]; !ok &&
			cfg.SpeedTestDownloadSize < cfg.WarmUpSkip+64 {
			errs[FieldSpeedTestDownloadSize] = fmt.Errorf(
				"must be at least WarmUpSkip + 64 KB",
			)
		}
	}

	if _, ok := errs[FieldSpeedTestDownloadTimeout]; !ok {
		if _, ok := errs[FieldSpeedTestMinSlopeDuration]; !ok &&
			cfg.SpeedTestDownloadTimeout.Duration() <=
				cfg.SpeedTestMinSlopeDuration.Duration() {
			errs[FieldSpeedTestDownloadTimeout] = fmt.Errorf(
				"must be greater than SpeedTestMinSlopeDuration",
			)
		}
	}

	if _, ok := errs[FieldSpeedTestUploadTimeout]; !ok {
		if _, ok := errs[FieldSpeedTestMinSlopeDuration]; !ok &&
			cfg.SpeedTestUploadTimeout.Duration() <=
				cfg.SpeedTestMinSlopeDuration.Duration() {
			errs[FieldSpeedTestUploadTimeout] = fmt.Errorf(
				"must be greater than SpeedTestMinSlopeDuration",
			)
		}
	}

	if err := checkEnum(
		"PreScanType",
		cfg.PreScanType,
		allowedPreScanTypes,
	); err != nil {
		errs[FieldPreScanType] = err
	}

	if err := checkPrefix(
		"OutputPrefix",
		cfg.OutputPrefix,
	); err != nil {
		errs[FieldOutputPrefix] = err
	}

	if err := checkInt(
		"MaxConcurrentDials",
		cfg.MaxConcurrentDials,
		MinXrayMaxConcurrentDials,
		MaxXrayMaxConcurrentDials,
	); err != nil {
		errs[FieldMaxConcurrentDials] = err
	}

	if err := checkInt(
		"DialMaxAttempts",
		cfg.DialMaxAttempts,
		MinXrayDialMaxAttempts,
		MaxXrayDialMaxAttempts,
	); err != nil {
		errs[FieldDialMaxAttempts] = err
	}

	return errs
}

// NormalizeXray replaces invalid XrayConfig fields with defaults and reports each correction.
func NormalizeXray(cfg *config.XrayConfig) []Warning {
	def := config.DefaultXrayConfig(nil)
	var warns []Warning

	fixInt(
		"Workers",
		&cfg.Workers,
		MinXrayWorkers,
		MaxXrayWorkers,
		def.Workers,
		&warns,
	)

	if !cfg.ConnectivityTestType.IsValid() {
		warns = append(warns, Warning{
			Field:  "ConnectivityTestType",
			OldVal: cfg.ConnectivityTestType,
			NewVal: def.ConnectivityTestType,
			Reason: "invalid → default",
		})

		cfg.ConnectivityTestType = def.ConnectivityTestType
	}

	fixInt(
		"MinDownloadSpeed",
		&cfg.MinDownloadSpeed,
		MinXrayDownloadSpeed,
		MaxXrayDownloadSpeed,
		def.MinDownloadSpeed,
		&warns,
	)

	fixInt(
		"MinUploadSpeed",
		&cfg.MinUploadSpeed,
		MinXrayUploadSpeed,
		MaxXrayUploadSpeed,
		def.MinUploadSpeed,
		&warns,
	)

	fixDurationMS(
		"Timeout",
		&cfg.Timeout,
		MinXrayTimeout,
		MaxXrayTimeout,
		def.Timeout,
		&warns,
	)

	fixInt(
		"SpeedTestDownloadSize",
		&cfg.SpeedTestDownloadSize,
		MinXraySpeedTestSizeKB,
		MaxXraySpeedTestSizeKB,
		def.SpeedTestDownloadSize,
		&warns,
	)

	fixInt(
		"SpeedTestUploadSize",
		&cfg.SpeedTestUploadSize,
		MinXraySpeedTestSizeKB,
		MaxXraySpeedTestSizeKB,
		def.SpeedTestUploadSize,
		&warns,
	)

	fixInt(
		"WarmUpSkip",
		&cfg.WarmUpSkip,
		MinXrayWarmUpSkipKB,
		MaxXrayWarmUpSkipKB,
		def.WarmUpSkip,
		&warns,
	)

	fixDurationMS(
		"SpeedTestMinSlopeDuration",
		&cfg.SpeedTestMinSlopeDuration,
		MinXraySpeedTestMinSlopeDuration,
		MaxXraySpeedTestMinSlopeDuration,
		def.SpeedTestMinSlopeDuration,
		&warns,
	)

	fixDurationMS(
		"SpeedTestDownloadTimeout",
		&cfg.SpeedTestDownloadTimeout,
		MinXrayTimeout,
		MaxXrayTimeout,
		def.SpeedTestDownloadTimeout,
		&warns,
	)

	fixDurationMS(
		"SpeedTestUploadTimeout",
		&cfg.SpeedTestUploadTimeout,
		MinXrayUploadTimeout,
		MaxXrayTimeout,
		def.SpeedTestUploadTimeout,
		&warns,
	)

	fixInt(
		"SpeedTestConcurrency",
		&cfg.SpeedTestConcurrency,
		MinXraySpeedTestConcurrency,
		MaxXraySpeedTestConcurrency,
		def.SpeedTestConcurrency,
		&warns,
	)

	fixEnum(
		"PreScanType",
		&cfg.PreScanType,
		allowedPreScanTypes,
		def.PreScanType,
		&warns,
	)

	fixString(
		"OutputPrefix",
		&cfg.OutputPrefix,
		def.OutputPrefix,
		&warns,
	)

	fixInt(
		"MaxConcurrentDials",
		&cfg.MaxConcurrentDials,
		MinXrayMaxConcurrentDials,
		MaxXrayMaxConcurrentDials,
		def.MaxConcurrentDials,
		&warns,
	)

	fixInt(
		"DialMaxAttempts",
		&cfg.DialMaxAttempts,
		MinXrayDialMaxAttempts,
		MaxXrayDialMaxAttempts,
		def.DialMaxAttempts,
		&warns,
	)

	return warns
}

func errInvalidConnectivityTest() error {
	return fmt.Errorf(
		"must be one of: ConnectivityOnly, DownloadSpeedOnly, UploadSpeedOnly, Both",
	)
}
