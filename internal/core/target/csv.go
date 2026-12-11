package target

import (
	"fmt"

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
// column counts and skipping rows that do not parse.
func ReadImportCSV(path string, fn func(Row, int64) error) error {
	return fileutil.StreamCSVWithOffset(path, csvConfig, func(rec []string, offset int64) error {
		row, err := ParseInputRecord(rec)
		if err != nil {
			return nil
		}
		return fn(row, offset)
	})
}
