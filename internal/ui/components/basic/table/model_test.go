package table

import (
	"testing"

	"github.com/MohsenBg/bgscan/internal/logger"
	"github.com/MohsenBg/bgscan/internal/ui/shared/ui"
	"github.com/MohsenBg/bgscan/internal/ui/theme"
)

func newTestModel(rows []Row) *Model {
	settings := ui.DefaultUISettings()
	env := ui.NewSession(settings, *logger.Discard(), *logger.Discard()).Env()
	env.Theme = theme.BGScanDark

	return New(env,
		WithColumns([]ColumnDef{
			{Title: "Name", Width: 20},
			{Title: "Score", Width: 10, ColumnType: ColumnDuration},
		}),
		WithRows(rows),
	)
}

// TestSelectedSourceIndexSurvivesSort checks that the load-order index still
// points at the selected row after sorting, so callers holding a parallel
// item slice resolve the right item.
func TestSelectedSourceIndexSurvivesSort(t *testing.T) {
	m := newTestModel([]Row{
		{"c", "300ms"},
		{"a", "100ms"},
		{"b", "200ms"},
	})

	m.SetSort(1, true)
	m.GotoTop()

	row, ok := m.SelectedRow()
	if !ok {
		t.Fatal("SelectedRow() = false, want true")
	}
	if row[0] != "a" {
		t.Fatalf("first visible row = %q, want \"a\"", row[0])
	}

	// "a" was the second source row.
	if got := m.SelectedSourceIndex(); got != 1 {
		t.Fatalf("SelectedSourceIndex() = %d, want 1", got)
	}
}

// TestSelectedSourceIndexUnsorted checks that in load order the source index
// matches the visible one.
func TestSelectedSourceIndexUnsorted(t *testing.T) {
	m := newTestModel([]Row{
		{"c", "300ms"},
		{"a", "100ms"},
	})

	if got := m.SelectedSourceIndex(); got != 0 {
		t.Fatalf("SelectedSourceIndex() = %d, want 0", got)
	}
}

// TestSortStaysWithinColumns checks that sort cycling never selects an index
// past the last column when there are fewer columns than rows.
func TestSortStaysWithinColumns(t *testing.T) {
	m := newTestModel([]Row{
		{"a", "1ms"},
		{"b", "2ms"},
		{"c", "3ms"},
	})

	for i := 0; i < 6; i++ {
		m.cycleSortColumnLocked()
		if col, _ := m.SortState(); col >= 2 {
			t.Fatalf("sort column = %d, want < 2 (column count)", col)
		}
	}
}
