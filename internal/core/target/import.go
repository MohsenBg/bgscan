package target

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MohsenBg/bgscan/internal/core/fileutil"
)

// ImportOptions tunes how Import deduplicates a list.
type ImportOptions struct {
	// MaxMapFileSize is the size threshold below which the in-memory map
	// strategy is used. Bigger files fall back to sort + stream on disk.
	MaxMapFileSize int64
	// MaxInMemoryEntries caps the dedup map size. Zero means unlimited.
	MaxInMemoryEntries uint64
}

// DefaultImportOptions returns the default import settings.
func DefaultImportOptions() ImportOptions {
	return ImportOptions{
		MaxMapFileSize:     100_000_000,
		MaxInMemoryEntries: 0,
	}
}

// ImportResult reports how many rows of each kind were imported.
type ImportResult struct {
	IPs     uint64
	Domains uint64
}

type pendingImport struct {
	tmp string
	dst string
}

// Import reads a mixed target list from srcPath and splits it into
// targets/ips/<name>.csv and targets/domains/<name>.csv. Each kind is
// deduplicated separately, and a file is only written when that kind has at
// least one row. Existing files are never overwritten.
func (s *Store) Import(ctx context.Context, srcPath, name string, option ImportOptions) (ImportResult, error) {
	var result ImportResult

	if err := ctx.Err(); err != nil {
		return result, fmt.Errorf("context cancelled: %w", err)
	}

	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		return result, fmt.Errorf("stat %q: %w", srcPath, err)
	}
	if srcInfo.IsDir() {
		return result, fmt.Errorf("%q is a directory", srcPath)
	}

	ipDst, err := s.Path(name, KindIP)
	if err != nil {
		return result, err
	}
	domainDst, err := s.Path(name, KindDomain)
	if err != nil {
		return result, err
	}

	if s.Exists(name, KindIP) || s.Exists(name, KindDomain) {
		return result, fmt.Errorf("target list %q already exists", name)
	}

	ipTmp, err := createTempFile(filepath.Dir(ipDst), ".bgscan-split-ip-*")
	if err != nil {
		return result, err
	}
	defer func() { _ = fileutil.RemoveFile(ipTmp) }()

	domainTmp, err := createTempFile(filepath.Dir(domainDst), ".bgscan-split-domain-*")
	if err != nil {
		return result, err
	}
	defer func() { _ = fileutil.RemoveFile(domainTmp) }()

	var split ImportResult
	if err := splitSource(ctx, srcPath, ipTmp, domainTmp, &split); err != nil {
		return result, fmt.Errorf("split list: %w", err)
	}

	if split.IPs == 0 && split.Domains == 0 {
		return result, fmt.Errorf("no valid targets in %q", srcPath)
	}

	var pending []pendingImport
	cleanup := func() {
		for _, p := range pending {
			_ = fileutil.RemoveFile(p.tmp)
		}
	}

	// Deduplicate into temp files in the destination directory first, then
	// rename both. A failure on the domain side therefore cannot leave a
	// half-finished IP import behind.
	if split.IPs > 0 {
		tmp, count, err := dedupeToTemp(ctx, ipTmp, ipDst, option)
		if err != nil {
			cleanup()
			return result, fmt.Errorf("import IP targets: %w", err)
		}
		result.IPs = count
		pending = append(pending, pendingImport{tmp: tmp, dst: ipDst})
	}

	if split.Domains > 0 {
		tmp, count, err := dedupeToTemp(ctx, domainTmp, domainDst, option)
		if err != nil {
			cleanup()
			return result, fmt.Errorf("import domain targets: %w", err)
		}
		result.Domains = count
		pending = append(pending, pendingImport{tmp: tmp, dst: domainDst})
	}

	if err := publish(pending); err != nil {
		cleanup()
		return result, err
	}

	return result, nil
}

// Import reads a mixed target list and splits it into IP and domain lists
// using the default store.
func Import(ctx context.Context, srcPath, name string, option ImportOptions) (ImportResult, error) {
	return defaultStore.Import(ctx, srcPath, name, option)
}

// splitSource reads the import file once, masks IP prefixes, and writes IP
// and domain rows to their separate temp files.
func splitSource(ctx context.Context, srcPath, ipTmp, domainTmp string, split *ImportResult) error {
	read := ReadImportCSV
	if strings.EqualFold(filepath.Ext(srcPath), ".txt") {
		read = ReadImportTXT
	}
	return WriteCSV(ipTmp, func(writeIP func(Row) error) error {
		return WriteCSV(domainTmp, func(writeDomain func(Row) error) error {
			return read(srcPath, func(row Row, _ int64) error {
				if err := ctx.Err(); err != nil {
					return fmt.Errorf("context cancelled: %w", err)
				}

				switch row.Kind {
				case KindIP:
					row.IP = row.IP.Masked()
					split.IPs++
					return writeIP(row)
				case KindDomain:
					split.Domains++
					return writeDomain(row)
				default:
					return nil
				}
			})
		})
	})
}

// publish renames every temp file into place, then syncs the directories
// that received a new list.
func publish(pending []pendingImport) error {
	publishedDirs := make(map[string]struct{}, len(pending))

	for _, p := range pending {
		if err := fileutil.ReplaceFile(p.tmp, p.dst); err != nil {
			return fmt.Errorf("publish %q: %w", p.dst, err)
		}
		publishedDirs[filepath.Dir(p.dst)] = struct{}{}
	}

	for dir := range publishedDirs {
		if err := fileutil.SyncDir(dir); err != nil {
			return err
		}
	}

	return nil
}

func createTempFile(dir, pattern string) (string, error) {
	f, path, err := fileutil.CreateTempIn(dir, pattern)
	if err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = fileutil.RemoveFile(path)
		return "", fmt.Errorf("close temp file: %w", err)
	}
	return path, nil
}

// dedupeToTemp writes a deduplicated copy of srcPath into a temporary file
// inside dstPath's directory and returns that path and the row count. The
// caller renames it into place once every kind has been written successfully.
func dedupeToTemp(ctx context.Context, srcPath, dstPath string, option ImportOptions) (string, uint64, error) {
	f, tmpPath, err := fileutil.CreateTempIn(filepath.Dir(dstPath), ".bgscan-import-*")
	if err != nil {
		return "", 0, err
	}
	if err := f.Close(); err != nil {
		_ = fileutil.RemoveFile(tmpPath)
		return "", 0, fmt.Errorf("close temp file: %w", err)
	}

	count, err := importFile(ctx, srcPath, tmpPath, option)
	if err != nil {
		_ = fileutil.RemoveFile(tmpPath)
		return "", 0, err
	}

	if err := os.Chmod(tmpPath, fileutil.DefaultFileMode); err != nil {
		_ = fileutil.RemoveFile(tmpPath)
		return "", 0, fmt.Errorf("chmod temp file: %w", err)
	}

	return tmpPath, count, nil
}

func importFile(ctx context.Context, srcPath, dstPath string, option ImportOptions) (uint64, error) {
	fi, err := os.Stat(srcPath)
	if err != nil {
		return 0, fmt.Errorf("stat %q: %w", srcPath, err)
	}

	if fi.Size() <= option.MaxMapFileSize {
		return importMap(ctx, srcPath, dstPath, option)
	}
	return importDisk(ctx, srcPath, dstPath)
}

// importMap deduplicates with an in-memory map. Fast, but bounded by RAM.
func importMap(ctx context.Context, srcPath, dstPath string, option ImportOptions) (uint64, error) {
	seen := make(map[string]struct{}, estimateMapEntries(srcPath, option.MaxInMemoryEntries))
	var written uint64

	err := WriteCSV(dstPath, func(write func(Row) error) error {
		return ReadCSV(srcPath, func(row Row, _ int64) error {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("context cancelled: %w", err)
			}
			key := row.Key()
			if _, ok := seen[key]; ok {
				return nil
			}
			if option.MaxInMemoryEntries > 0 && uint64(len(seen)) >= option.MaxInMemoryEntries {
				return fmt.Errorf("in-memory entry limit of %d exceeded", option.MaxInMemoryEntries)
			}
			seen[key] = struct{}{}
			if err := write(row); err != nil {
				return err
			}
			written++
			return nil
		})
	})

	return written, err
}

// importDisk sorts the file on disk, then streams it once to drop adjacent
// duplicates. Flat memory regardless of file size.
func importDisk(ctx context.Context, srcPath, dstPath string) (uint64, error) {
	tmpFile, tmpPath, err := fileutil.CreateSystemTempFile("bgscan-sort-")
	if err != nil {
		return 0, fmt.Errorf("create temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = fileutil.RemoveFile(tmpPath)
		return 0, fmt.Errorf("close temp file: %w", err)
	}
	defer func() { _ = fileutil.RemoveFile(tmpPath) }()

	if err := fileutil.SortFile(ctx, srcPath, tmpPath); err != nil {
		return 0, fmt.Errorf("sort file: %w", err)
	}

	var lastKey string // Key() is never empty, so "" is a safe sentinel
	var written uint64

	err = WriteCSV(dstPath, func(write func(Row) error) error {
		return ReadCSV(tmpPath, func(row Row, _ int64) error {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("context cancelled: %w", err)
			}
			key := row.Key()
			if key == lastKey {
				return nil
			}
			lastKey = key
			if err := write(row); err != nil {
				return err
			}
			written++
			return nil
		})
	})

	return written, err
}

// estimateMapEntries guesses a starting capacity for the dedup map.
func estimateMapEntries(path string, max uint64) int {
	const minAvgRowSize = 16
	fi, err := os.Stat(path)
	if err != nil || fi.Size() <= 0 {
		return 0
	}
	n := uint64(fi.Size()) / minAvgRowSize
	if max > 0 && n > max {
		n = max
	}
	const maxInt = uint64(^uint(0) >> 1)
	if n > maxInt {
		n = maxInt
	}
	return int(n)
}
