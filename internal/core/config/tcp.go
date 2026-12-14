package config

import (
	"time"

	"github.com/MohsenBg/bgscan/internal/logger"
)

// TCPConfig defines configuration for TCP probing.
type TCPConfig struct {
	Workers        int        `toml:"workers" comment:"Concurrent TCP workers. Range: 1-5000. Higher = faster but more CPU/network."`
	Port           int        `toml:"port" comment:"TCP port to probe. Range: 1-65535. Common: 80 (HTTP), 443 (HTTPS), 22 (SSH)."`
	OutputPrefix   string     `toml:"output_prefix" comment:"Filename prefix for result files."`
	Timeout        DurationMS `toml:"timeout" comment:"Max wait for TCP handshake, in ms. Range: 100-30000. Lower = faster but may miss slow targets."`
	Tries          uint16     `toml:"tries" comment:"Retry attempts per target. Range: 1-10. Only retries on timeout, not on connection refused."`
	DynamicPort    bool       `toml:"dynamic_port" comment:"Use the target port when available; otherwise fall back to the configured Port."`
	ResolveDomains bool       `toml:"resolve_domains" comment:"Resolve domain targets to IP addresses before TCP scanning."`
}

// DefaultTCPConfig returns the default TCP settings for the detected
// platform and resource tier. When the defaults table has no entry
// for the detected platform or tier, it logs a warning and falls
// back to the Desktop platform or the Mid tier.
func DefaultTCPConfig(log *logger.Logger) TCPConfig {
	platform := DetectPlatform()
	tier := SelectTier(CheckResources())

	tiers, ok := tcpDefaults[platform]
	if !ok {
		log.Warn("bgscan: no TCP defaults for platform %q, falling back to %q", platform, Desktop)
		platform = Desktop
		tiers = tcpDefaults[platform]
	}

	cfg, ok := tiers[tier]
	if !ok {
		log.Warn("bgscan: no TCP defaults for platform %q tier %q, falling back to %q", platform, tier, Mid)
		cfg = tiers[Mid]
	}

	cfg.ResolveDomains = true
	return cfg
}

var tcpDefaults = map[Platform]map[Tier]TCPConfig{
	Server: {
		Low:  TCPConfig{Workers: 100, Port: 443, Timeout: NewDurationMS(2 * time.Second), Tries: 1, OutputPrefix: "tcp_"},
		Mid:  TCPConfig{Workers: 400, Port: 443, Timeout: NewDurationMS(2 * time.Second), Tries: 1, OutputPrefix: "tcp_"},
		High: TCPConfig{Workers: 1000, Port: 443, Timeout: NewDurationMS(1500 * time.Millisecond), Tries: 1, OutputPrefix: "tcp_"},
	},
	Desktop: {
		Low:  TCPConfig{Workers: 30, Port: 443, Timeout: NewDurationMS(2 * time.Second), Tries: 1, OutputPrefix: "tcp_"},
		Mid:  TCPConfig{Workers: 200, Port: 443, Timeout: NewDurationMS(2 * time.Second), Tries: 1, OutputPrefix: "tcp_"},
		High: TCPConfig{Workers: 400, Port: 443, Timeout: NewDurationMS(2 * time.Second), Tries: 1, OutputPrefix: "tcp_"},
	},
	Android: {
		Low:  TCPConfig{Workers: 20, Port: 443, Timeout: NewDurationMS(3 * time.Second), Tries: 1, OutputPrefix: "tcp_"},
		Mid:  TCPConfig{Workers: 100, Port: 443, Timeout: NewDurationMS(3 * time.Second), Tries: 1, OutputPrefix: "tcp_"},
		High: TCPConfig{Workers: 150, Port: 443, Timeout: NewDurationMS(2500 * time.Millisecond), Tries: 1, OutputPrefix: "tcp_"},
	},
}
