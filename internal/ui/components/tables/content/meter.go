package content

import (
	"image/color"
	"strings"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/speedtest"
	"github.com/MohsenBg/bgscan/internal/ui/components/basic/table"
	"github.com/MohsenBg/bgscan/internal/ui/theme"
)

// Tier represents a metric quality level.
type Tier uint8

const (
	// TierPlain leaves unrecognized cells at their default color.
	TierPlain Tier = iota
	// TierFail represents missing or invalid measurements.
	TierFail
	// TierExcellent represents values in the best band for the probe.
	TierExcellent
	// TierGood represents values in the second band for the probe.
	TierGood
	// TierFair represents values in the third band for the probe.
	TierFair
	// TierPoor represents values in the fourth band for the probe.
	TierPoor
	// TierOver represents values beyond the configured quality bounds.
	TierOver
)

// Resolve returns the quality tier for a metric cell. It returns
// TierPlain for non-metric columns and for unknown probes.
func Resolve(schema string, ctype table.ColumnType, cell string) Tier {
	schema = strings.ToLower(schema)

	switch ctype {
	case table.ColumnDuration:
		return resolveDuration(schema, cell)
	case table.ColumnBandwidth:
		return resolveBandwidth(schema, cell)
	default:
		return TierPlain
	}
}

func resolveDuration(schema, cell string) Tier {
	bands, ok := latency[strings.ToLower(schema)]
	if !ok {
		return TierPlain
	}

	d, ok := table.CellDuration(cell)
	if !ok {
		return TierFail
	}

	switch {
	case d <= bands[0]:
		return TierExcellent
	case d <= bands[1]:
		return TierGood
	case d <= bands[2]:
		return TierFair
	case d <= bands[3]:
		return TierPoor
	default:
		return TierOver
	}
}

func resolveBandwidth(schema, cell string) Tier {
	bands, ok := bandwidth[strings.ToLower(schema)]
	if !ok {
		return TierPlain
	}
	if strings.EqualFold(strings.TrimSpace(cell), "skipped") {
		return TierPlain
	}

	v, err := speedtest.ParseBitsPerSec(cell)
	if err != nil || v == 0 {
		return TierFail
	}

	switch {
	case v >= bands[0]:
		return TierExcellent
	case v >= bands[1]:
		return TierGood
	case v >= bands[2]:
		return TierFair
	case v >= bands[3]:
		return TierPoor
	default:
		return TierOver
	}
}

// latency defines inclusive upper bounds for each quality tier:
// {excellent, good, fair, poor}. Values are tuned for real-world,
// often congested or filtered networks rather than ideal links.
var latency = map[string][4]time.Duration{
	"icmp":        {60 * time.Millisecond, 120 * time.Millisecond, 250 * time.Millisecond, 600 * time.Millisecond},
	"tcp":         {100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond, 1000 * time.Millisecond},
	"dnsresolver": {100 * time.Millisecond, 200 * time.Millisecond, 500 * time.Millisecond, 1200 * time.Millisecond},
	"http":        {500 * time.Millisecond, 1200 * time.Millisecond, 2500 * time.Millisecond, 5000 * time.Millisecond},
	"vaydns":      {2000 * time.Millisecond, 4000 * time.Millisecond, 6000 * time.Millisecond, 8000 * time.Millisecond},
	"dnstt":       {2000 * time.Millisecond, 4000 * time.Millisecond, 6000 * time.Millisecond, 8000 * time.Millisecond},
	"stormdns":    {2000 * time.Millisecond, 4000 * time.Millisecond, 6000 * time.Millisecond, 8000 * time.Millisecond},
	"masterdns":   {2000 * time.Millisecond, 4000 * time.Millisecond, 6000 * time.Millisecond, 8000 * time.Millisecond},
	"slipstream":  {2000 * time.Millisecond, 4000 * time.Millisecond, 6000 * time.Millisecond, 8000 * time.Millisecond},
	"thefeed":     {400 * time.Millisecond, 1000 * time.Millisecond, 2000 * time.Millisecond, 4500 * time.Millisecond},
	"xray":        {1000 * time.Millisecond, 2500 * time.Millisecond, 5000 * time.Millisecond, 9000 * time.Millisecond},
}

// bandwidth defines descending minimum throughput thresholds:
// {excellent, good, fair, poor}. Keys are lowercased, matching the
// schema name after Resolve normalizes it.
var bandwidth = map[string][4]speedtest.BitsPerSec{
	// Download and upload through the proxied connection.
	"xray": {10 * speedtest.Mbps, 4 * speedtest.Mbps, 1 * speedtest.Mbps, 250 * speedtest.Kbps},
}

func fallback(c, alt color.Color) color.Color {
	if c != nil {
		return c
	}

	return alt
}

func (tier Tier) tierColor(theme *theme.Theme) color.Color {
	switch tier {
	case TierFail:
		return theme.Muted
	case TierExcellent:
		return fallback(theme.TierExcellent, theme.Success)
	case TierGood:
		return fallback(theme.TierGood, theme.Secondary)
	case TierFair:
		return fallback(theme.TierFair, theme.Warning)
	case TierPoor:
		return fallback(theme.TierPoor, theme.Orange)
	case TierOver:
		return theme.Error
	default:
		return nil
	}
}
