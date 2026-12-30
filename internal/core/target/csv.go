package target

import (
	"fmt"
	"strings"

	"github.com/MohsenBg/bgscan/internal/core/fileutil"
)

// WriteCSV writes a stream of Row values to a CSV file.
// The provided callback receives a writer function that writes a single row.
func WriteCSV(path string, fn func(func(Row) error) error) error {
	return fileutil.StreamWriteCSV(path, csvConfig, func(write func([]string) error) error {
		return fn(func(item Row) error {
			return write(item.EncodeCSV())
		})
	})
}

// ReadCSV streams canonical rows along with their raw disk byte offset
// position. A row that fails to parse is an error: stored lists must be valid.
func ReadCSV(path string, fn func(Row, int64) error) error {
	return fileutil.StreamCSVWithOffset(path, csvConfig, func(rec []string, offset int64) error {
		row, err := ParseRecord(rec)
		if err != nil {
			return fmt.Errorf("parse target row at offset %d: %w", offset, err)
		}
		return fn(row, offset)
	})
}

// ReadImportCSV streams a user-supplied import list, accepting the older
// column counts. A row that does not parse stops the import with its line.
func ReadImportCSV(path string, fn func(Row, int64) error) error {
	return fileutil.StreamCSVWithOffsetStrict(path, csvConfig, func(rec []string, offset, line int64) error {
		row, err := ParseCSVInputRecord(rec)
		if err != nil {
			return fmt.Errorf("line %d: %q: %w", line, strings.Join(rec, ","), err)
		}
		return fn(row, offset)
	})
}

func ReadImportTXT(path string, fn func(Row, int64) error) error {
	lineNo := 0
	return fileutil.StreamTXTWithOffset(path, func(line string, offset int64) error {
		lineNo++
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			return nil
		}
		row, err := parseTXTLine(line)
		if err != nil {
			return fmt.Errorf("line %d: %q: %w", lineNo, line, err)
		}
		return fn(row, offset)
	})
}
