// Package scantype is the menu that lets the user pick a scan type.
// When the user picks a type, the package builds the scanner for it and
// opens the scanner screen. Some types first open a picker for an Xray
// template or a DNS tunnel config.
package scantype

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/MohsenBg/bgscan/internal/core/dns"
	"github.com/MohsenBg/bgscan/internal/core/scanner"
	"github.com/MohsenBg/bgscan/internal/core/xray"
	"github.com/MohsenBg/bgscan/internal/ui/components/basic/menu"
	"github.com/MohsenBg/bgscan/internal/ui/components/basic/notice"
	scannerUi "github.com/MohsenBg/bgscan/internal/ui/components/scanner"
	"github.com/MohsenBg/bgscan/internal/ui/components/tables/dnstun"
	"github.com/MohsenBg/bgscan/internal/ui/components/tables/outbounds"
	"github.com/MohsenBg/bgscan/internal/ui/shared/ui"
)

// ScanType selects the scan mode.
type ScanType uint8

const (
	// ICMPScan is the ICMP ping scan.
	ICMPScan ScanType = iota
	// TCPScan is the TCP port scan.
	TCPScan
	// HTTPScan is the HTTP reachability scan.
	HTTPScan
	// XRAYScan is the scan that tests Xray outbounds.
	XRAYScan
	// DNSResolveScan is the scan that resolves targets with DNS.
	DNSResolveScan
	// DNSTun is the scan that runs through a DNS tunnel.
	DNSTun
)

// String returns the display name of the scan type.
// String returns "ScanType(n)" for a value outside the known types.
func (s ScanType) String() string {
	switch s {
	case ICMPScan:
		return "ICMP"
	case TCPScan:
		return "TCP"
	case HTTPScan:
		return "HTTP"
	case XRAYScan:
		return "Xray"
	case DNSResolveScan:
		return "DNS resolve"
	case DNSTun:
		return "DNS tunneling"
	default:
		return fmt.Sprintf("ScanType(%d)", uint8(s))
	}
}

// Model is the scan type selection screen.
type Model struct {
	id           ui.ComponentID
	name         string
	session      *ui.Session
	input        string
	xrayTemplate string
	dnsTunCfg    *dns.DNSTunConfigFile
	menu         ui.Component
	closeScanner bool
	scanner      scanner.Scanner
}

// New creates the scan type selector for the given session.
// The input argument is the scan target source passed to the scanner.
func New(session *ui.Session, input string) *Model {
	m := &Model{
		id:           ui.NewComponentID(),
		name:         "Scan Menu",
		session:      session,
		input:        input,
		closeScanner: true,
	}

	m.menu = menu.New([]menu.MenuItem{
		menu.NewMenuItem("◉", "ICMP Scan", "i", m.open(ICMPScan)).WithDescription("Ping sweep to find live hosts"),
		menu.NewMenuItem("→", "TCP Scan", "t", m.open(TCPScan)).WithDescription("Probe ports on the selected IPs"),
		menu.NewMenuItem("◌", "HTTP Scan", "h", m.open(HTTPScan)).WithDescription("Check HTTP reachability of each IP"),
		menu.NewMenuItem("◇", "Xray Scan", "x", m.openXrayTemplates()).WithDescription("Test outbounds against Xray templates"),
		menu.NewMenuItem("?", "DNS Resolve", "r", m.open(DNSResolveScan)).WithDescription("Resolve IPs through configured resolvers"),
		menu.NewMenuItem("≈", "DNS Tunneling", "d", m.openDNSTunConfig()).WithDescription("Scan through a DNS tunneling client"),
	}, "Select Scan Type", session.Env())
	return m
}

// Init starts the inner menu and returns its first command.
func (m *Model) Init() tea.Cmd { return m.menu.Init() }

// ID returns the unique identifier of the component.
func (m *Model) ID() ui.ComponentID { return m.id }

// Name returns the display name of the component.
func (m *Model) Name() string { return m.name }

// Mode returns the key mode the component uses while it is active.
func (m *Model) Mode() ui.KeyMode { return ui.KeyModeNormal }

// OnClose closes the active scanner if this menu opened it.
func (m *Model) OnClose() tea.Cmd {
	if m.closeScanner && m.scanner != nil {
		err := m.scanner.Close()
		if err != nil {
			return notice.NewNoticeCmd(m.session.Env(), "Failed to close scanner", err.Error(), notice.NOTICE_ERROR)
		}
	}
	return nil
}

func (m *Model) open(mode ScanType) tea.Cmd {
	return func() tea.Msg {
		m.session.Env().Log.Info("Starting %s scan", mode)

		scn, err := m.createScanner(mode, m.input)
		if err != nil {
			m.session.Env().Log.Error("Failed to create %s scanner: %v", mode, err)
			return m.errorCmd("scanner error", err.Error())()
		}
		
		scnUi, err := scannerUi.New(m.session, scn)
		if err != nil {
			m.session.Env().Log.Error("Failed to create %s scanner ui: %v", mode, err)
			return m.errorCmd("scanner error", err.Error())()
		}
		
	    // The scanner screen owns the scanner after the handoff, so
		// OnClose must not close it.
		m.closeScanner = false
			
		return ui.OpenComponentCmd(scnUi)()
	}
}

func (m *Model) openXrayTemplates() tea.Cmd {
	return ui.OpenComponentCmd(
		outbounds.New(m.session, func(xof *xray.OutboundFile) tea.Cmd {
			m.xrayTemplate = xof.Name
			return m.open(XRAYScan)
		}),
	)
}

func (m *Model) openDNSTunConfig() tea.Cmd {
	return ui.OpenComponentCmd(
		dnstun.New(m.session, "select dns tunneling config", func(dof *dns.DNSTunConfigFile) tea.Cmd {
			m.dnsTunCfg = dof
			return m.open(DNSTun)
		}),
	)
}

func (m *Model) createScanner(mode ScanType, input string) (scanner.Scanner, error) {
	ctx := context.Background()

	coreLog := m.session.CoreLog()
	scn, err := scanner.NewScanner(ctx, input, scanner.WithConfig(*m.session.Config), scanner.WithLog(&coreLog))
	if err != nil {
		return nil, err
	}

	switch mode {
	case XRAYScan:
		return m.buildXrayScanner(ctx, scn)

	case DNSResolveScan:
		return m.buildResolveScanner(ctx, scn)

	case DNSTun:
		return m.buildDNSTunScanner(ctx, scn)

	default:
		stage, err := m.buildStage(ctx, scn, mode)
		if err != nil {
			_ = scn.Close()
			return nil, err
		}

		err = scn.AddStage(stage)
		if err != nil {
			return nil, err
		}
		return scn, nil
	}
}

func (m *Model) buildStage(ctx context.Context, scn scanner.Scanner, mode ScanType) (scanner.StageConfig, error) {
	switch mode {
	case TCPScan:
		return scn.BuildTCPStage(ctx)
	case ICMPScan:
		return scn.BuildICMPStage(ctx)
	case HTTPScan:
		return scn.BuildHTTPStage(ctx)
	default:
		return scanner.StageConfig{}, fmt.Errorf("unsupported scan type: %d", mode)
	}
}

func (m *Model) buildResolveScanner(ctx context.Context, scn scanner.Scanner) (scanner.Scanner, error) {
	stage, err := scn.BuildResolveStage(ctx)
	if err != nil {
		_ = scn.Close()
		return nil, err
	}

	err = scn.AddStage(stage)
	if err != nil {
		return nil, err
	}

	return scn, nil
}

func (m *Model) buildXrayScanner(ctx context.Context, scn scanner.Scanner) (scanner.Scanner, error) {
	stages, err := scn.BuildXrayStage(ctx, m.xrayTemplate)
	if err != nil {
		_ = scn.Close()
		return nil, fmt.Errorf("xray stage failed: %w", err)
	}

	for _, stage := range stages {
		err = scn.AddStage(stage)
		if err != nil {
			return nil, err
		}
	}
	return scn, nil
}

func (m *Model) buildDNSTunScanner(ctx context.Context, scn scanner.Scanner) (scanner.Scanner, error) {
	var stages []scanner.StageConfig

	switch m.dnsTunCfg.Protocol {
	case dns.DNSTunProtocolDNSTT:
		stage, err := scn.BuildDNSTTStage(ctx, m.dnsTunCfg.Name)
		if err != nil {
			return nil, fmt.Errorf("build DNSTT stage: %w", err)
		}

		stages = append(stages, stage...)

	case dns.DNSTunProtocolVayDNS:
		stage, err := scn.BuildVayDNSStage(ctx, m.dnsTunCfg.Name)
		if err != nil {
			return nil, fmt.Errorf("build VayDNS stage: %w", err)
		}

		stages = append(stages, stage...)

	case dns.DNSTunProtocolSlipstream:
		stage, err := scn.BuildSlipStreamStage(ctx, m.dnsTunCfg.Name)
		if err != nil {
			return nil, fmt.Errorf("build Slipstream stage: %w", err)
		}

		stages = append(stages, stage...)

	case dns.DNSTunProtocolTheFeed:
		stage, err := scn.BuildTheFeedStage(ctx, m.dnsTunCfg.Name)
		if err != nil {
			return nil, fmt.Errorf("build TheFeed stage: %w", err)
		}

		stages = append(stages, stage...)

	case dns.DNSTunProtocolMasterDNS:
		stage, err := scn.BuildMasterDNSStage(ctx, m.dnsTunCfg.Name)
		if err != nil {
			return nil, fmt.Errorf("build MasterDNS stage: %w", err)
		}

		stages = append(stages, stage...)

	case dns.DNSTunProtocolStormDNS:
		stage, err := scn.BuildStormDNSStage(ctx, m.dnsTunCfg.Name)
		if err != nil {
			return nil, fmt.Errorf("build StormDNS stage: %w", err)
		}

		stages = append(stages, stage...)

	default:
		return nil, fmt.Errorf(
			"unsupported DNS tunnel protocol: %q",
			m.dnsTunCfg.Protocol,
		)
	}

	for _, stage := range stages {
		err := scn.AddStage(stage)
		if err != nil {
			return nil, err
		}
	}

	return scn, nil
}

func (m *Model) errorCmd(title, message string) tea.Cmd {
	return notice.NewNoticeCmd(m.session.Env(), title, message, notice.NOTICE_ERROR)
}
