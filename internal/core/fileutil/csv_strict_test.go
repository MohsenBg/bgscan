package fileutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStreamCSVStrict_AbortsOnBadRow covers stream csvstrict aborts on bad row.
func TestStreamCSVStrict_AbortsOnBadRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "strict.csv")

	if err := os.WriteFile(path, []byte("a,b\n\"unclosed,1\n"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	var rows int

	err := StreamCSVStrict(path, CSVConfig{}, func(rec []string, line int64) error {
		rows++
		return nil
	})
	if err == nil {
		t.Fatal("expected a parse error, got nil")
	}
	if rows != 1 {
		t.Fatalf("rows before error = %d, want 1", rows)
	}
}

// TestStreamCSVStrict_ReportsPhysicalLine covers stream csvstrict reports physical line.
func TestStreamCSVStrict_ReportsPhysicalLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "strict.csv")

	content := "value,port\nok,1\n\"bad\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	err := StreamCSVStrict(path, CSVConfig{HasHeader: true}, func(rec []string, line int64) error {
		return nil
	})
	if err == nil {
		t.Fatal("expected a parse error, got nil")
	}
	if !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("error = %q, want a line 3 reference", err)
	}
}

// TestStreamCSVStrict_SkipsBlankLines covers stream csvstrict skips blank lines.
func TestStreamCSVStrict_SkipsBlankLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "strict.csv")

	content := "a,b\n\nc,d\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	var rows int
	var lastLine int64

	err := StreamCSVStrict(path, CSVConfig{}, func(rec []string, line int64) error {
		rows++
		lastLine = line
		return nil
	})
	if err != nil {
		t.Fatalf("StreamCSVStrict: %v", err)
	}
	if rows != 2 {
		t.Fatalf("rows = %d, want 2", rows)
	}
	if lastLine != 2 {
		t.Fatalf("last record line = %d, want 2", lastLine)
	}
}

// TestStreamCSVWithOffset_HonorsHeader covers stream csvwith offset honors header.
func TestStreamCSVWithOffset_HonorsHeader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indexed.csv")

	content := "value,port\n1.1.1.1,80\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	var records [][]string
	var offsets []int64

	err := StreamCSVWithOffset(path, CSVConfig{HasHeader: true}, func(rec []string, offset int64) error {
		records = append(records, rec)
		offsets = append(offsets, offset)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamCSVWithOffset: %v", err)
	}

	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	if got := strings.Join(records[0], ","); got != "1.1.1.1,80" {
		t.Fatalf("record = %q, want %q", got, "1.1.1.1,80")
	}

	wantOffset := int64(len("value,port\n"))
	if offsets[0] != wantOffset {
		t.Fatalf("offset = %d, want %d", offsets[0], wantOffset)
	}
}

// TestStreamCSVWithOffsetStrict_ReportsMalformedLine checks the strict reader
// stops at the first malformed CSV line and reports its physical line.
func TestStreamCSVWithOffsetStrict_ReportsMalformedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "strict-offset.csv")

	content := "# comment\n1.1.1.1,0,,1\n\n\"bad\n2.2.2.2,0,,1\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	var lines []int64
	var offsets []int64
	err := StreamCSVWithOffsetStrict(path, CSVConfig{}, func(rec []string, offset, line int64) error {
		lines = append(lines, line)
		offsets = append(offsets, offset)
		return nil
	})
	if err == nil {
		t.Fatal("StreamCSVWithOffsetStrict() error = nil, want line error")
	}
	if !strings.Contains(err.Error(), "line 4") {
		t.Fatalf("error = %q, want line 4", err)
	}
	if len(lines) != 1 || lines[0] != 2 {
		t.Fatalf("handled lines = %v, want [2]", lines)
	}
	if want := int64(len("# comment\n")); offsets[0] != want {
		t.Fatalf("offset = %d, want %d", offsets[0], want)
	}
}

// TestStreamCSVWithOffsetStrict_PassesLineNumbers checks skipped comment and
// blank lines do not hide the physical line of later records.
func TestStreamCSVWithOffsetStrict_PassesLineNumbers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lines.csv")

	if err := os.WriteFile(path, []byte("# c\na,b\n\nc,d\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var lines []int64
	err := StreamCSVWithOffsetStrict(path, CSVConfig{}, func(_ []string, _, line int64) error {
		lines = append(lines, line)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamCSVWithOffsetStrict: %v", err)
	}
	if len(lines) != 2 || lines[0] != 2 || lines[1] != 4 {
		t.Fatalf("lines = %v, want [2 4]", lines)
	}
}
