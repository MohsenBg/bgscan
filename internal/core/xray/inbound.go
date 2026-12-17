package xray

import "github.com/MohsenBg/bgscan/internal/core/netutil"

// getInbound builds the localhost SOCKS inbound used for probing.
func getInbound(port uint16) Inbound {
	return Inbound{
		Tag:      "socks-inbound",
		Listen:   netutil.LoopbackHost,
		Port:     port,
		Protocol: ProtocolSocks,
		Settings: SocksSettings{
			Auth: SocksAuthNone,
			IP:   netutil.LoopbackHost,
		},
	}
}
