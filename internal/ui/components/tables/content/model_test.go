package content

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/MohsenBg/bgscan/internal/core"
	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/dnsttprobe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/httpprobe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/icmpprobe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/masterdnsprobe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/resolveprobe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/slipstreamprobe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/stormdnsprobe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/tcpprobe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/thefeedprobe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/vaydnsprobe"
	"github.com/MohsenBg/bgscan/internal/core/scanner/probe/xrayprobe"
	"github.com/MohsenBg/bgscan/internal/core/speedtest"
	"github.com/MohsenBg/bgscan/internal/core/target"
	"github.com/MohsenBg/bgscan/internal/ui/components/basic/table"
	"github.com/MohsenBg/bgscan/internal/ui/shared/ui"
	"github.com/MohsenBg/bgscan/internal/ui/theme"
)

// zeroResults maps each schema name to a zero value of its result type. The
// test below enumerates schemas from the registry, so a newly registered probe
// that is missing here fails rather than silently skipping coverage.
var zeroResults = map[string]result.Result{
	icmpprobe.Name:       icmpprobe.ICMPResult{},
	tcpprobe.Name:        tcpprobe.TCPResult{},
	httpprobe.Name:       httpprobe.HTTPResult{},
	resolveprobe.Name:    resolveprobe.ResolverResult{},
	dnsttprobe.Name:      dnsttprobe.DNSTTResult{},
	slipstreamprobe.Name: slipstreamprobe.SlipstreamResult{},
	masterdnsprobe.Name:  masterdnsprobe.MasterDNSResult{},
	stormdnsprobe.Name:   stormdnsprobe.StormDNSResult{},
	xrayprobe.Name:       xrayprobe.XrayResult{},
	thefeedprobe.Name:    thefeedprobe.TheFeedResult{},
	vaydnsprobe.Name:     vaydnsprobe.VayDNSResult{},
}

// TestColumnsMatchRecord walks every schema registered with the core and
// checks that columnsForResult declares exactly as many columns as
// rowForResult emits cells. A disagreement silently drops values from the
// view, and an unhandled schema fails when the user opens that tab.
func TestColumnsMatchRecord(t *testing.T) {
	if err := core.Init(); err != nil {
		t.Fatalf("core.Init(): %v", err)
	}

	schemas := result.DefaultRegistry.All()
	if len(schemas) == 0 {
		t.Fatal("no schemas registered")
	}

	for _, schema := range schemas {
		t.Run(schema.Name, func(t *testing.T) {
			res, ok := zeroResults[schema.Name]
			if !ok {
				t.Fatalf("add a zero result for schema %q to zeroResults", schema.Name)
			}

			cols, err := columnsForResult(schema)
			if err != nil {
				t.Fatalf("columnsForResult(%s): %v", schema.Name, err)
			}

			row, err := rowForResult(res)
			if err != nil {
				t.Fatalf("rowForResult(%s): %v", schema.Name, err)
			}

			if len(row) != len(cols) {
				t.Fatalf("%s: row has %d cells but %d columns", schema.Name, len(row), len(cols))
			}

			if got := cols[0].ColumnType; got != table.ColumnHost {
				t.Fatalf("%s: first column type = %v, want ColumnHost", schema.Name, got)
			}
		})
	}
}

// TestColorRowApplies checks that the model actually colors metric cells.
// A nil cols slice silently skips coloring, so this guards that wiring.
func TestColorRowApplies(t *testing.T) {
	cols := []table.ColumnDef{
		{Title: "Target", Width: 40, ColumnType: table.ColumnHost},
		{Title: "Latency", Width: 15, ColumnType: table.ColumnDuration},
	}

	m := &Model{
		cols:   cols,
		schema: result.ResultSchema{Name: "ICMP"},
		env:    &ui.Env{Theme: theme.Theme{Success: lipgloss.Color("#00D787")}},
	}

	row := m.colorRow([]string{"1.2.3.4", "20ms"})
	if row[1] == "20ms" {
		t.Fatal("latency cell was not colored")
	}
	if row[0] != "1.2.3.4" {
		t.Fatalf("host cell changed: %q", row[0])
	}
}

// TestRowForResult_XraySkipped checks zero Xray speeds render as skipped
// only in the UI row, while the result record keeps 0 bps.
func TestRowForResult_XraySkipped(t *testing.T) {
	t.Parallel()

	res := xrayprobe.XrayResult{
		BaseResult: probe.BaseResult{
			Target: target.NewIPTarget(
				netip.MustParseAddr("1.2.3.4"), 0, "",
			),
			Latency: 10 * time.Millisecond,
		},
		Download: 50 * speedtest.Mbps,
	}

	row, err := rowForResult(res)
	if err != nil {
		t.Fatalf("rowForResult() error = %v", err)
	}
	if row[2] != "50.00 Mbps" {
		t.Fatalf("download cell = %q, want 50.00 Mbps", row[2])
	}
	if row[3] != "skipped" {
		t.Fatalf("upload cell = %q, want skipped", row[3])
	}

	rec := res.ToRecord()
	if rec[5] != "50.00 Mbps" || rec[6] != "0 bps" {
		t.Fatalf("record speeds = %q/%q, want 50.00 Mbps/0 bps", rec[5], rec[6])
	}
}

// TestResolveBandwidthSkipped checks skipped Xray speeds stay plain.
func TestResolveBandwidthSkipped(t *testing.T) {
	t.Parallel()

	if got := Resolve("Xray", table.ColumnBandwidth, "skipped"); got != TierPlain {
		t.Fatalf("Resolve(skipped) = %v, want TierPlain", got)
	}
	if got := Resolve("Xray", table.ColumnBandwidth, "0 bps"); got != TierFail {
		t.Fatalf("Resolve(0 bps) = %v, want TierFail", got)
	}
}

// TestKeepRowBackground checks that a colored cell ends with SGR 39
// instead of a full reset, so a selected row keeps its background after
// the colored cell.
func TestKeepRowBackground(t *testing.T) {
	v := lipgloss.NewStyle().Foreground(lipgloss.Color("#00D787")).Render("25.31ms")

	kept := keepRowBackground(v)
	if strings.HasSuffix(kept, ansi.ResetStyle) || strings.HasSuffix(kept, "\x1b[0m") {
		t.Fatalf("trailing full reset must be gone: %q", kept)
	}
	if !strings.HasSuffix(kept, "\x1b[39m") {
		t.Fatalf("want SGR 39 (default fg) tail: %q", kept)
	}

	// Inside a selected-row wrapper the background must survive the colored
	// cell: exactly one reset remains, at the very end of the row.
	outer := lipgloss.NewStyle().
		Background(lipgloss.Color("#303030")).
		Render("pre" + kept + "post")

	resets := strings.Count(outer, ansi.ResetStyle) + strings.Count(outer, "\x1b[0m")
	if resets != 1 {
		t.Fatalf("row contains %d resets, want exactly 1 at the end: %q", resets, outer)
	}
	if !strings.Contains(outer, ansi.ResetStyle+"\x1b[39m") {
		// 39 restores default fg mid-cell; the wrapper reset lands last.
		if !strings.HasSuffix(outer, ansi.ResetStyle) {
			t.Fatalf("final reset must terminate the row: %q", outer)
		}
	}
}
