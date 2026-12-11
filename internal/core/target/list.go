package target

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/fileutil"
)

// Relative directories below the application base path, one per kind.
const (
	IPListDir     = "targets/ips"
	DomainListDir = "targets/domains"
)

// ListInfo is metadata about one target list file.
type ListInfo struct {
	Kind       Kind
	Name       string
	Path       string
	Size       int64
	ModifiedAt time.Time
}

// Store resolves target list files below one base directory.
type Store struct {
	baseDir func() (string, error)
}

// NewStore returns a Store rooted at base.
func NewStore(base string) *Store {
	return &Store{baseDir: func() (string, error) { return base, nil }}
}

func newDefaultStore() *Store {
	return &Store{baseDir: fileutil.BasePath}
}

var defaultStore = newDefaultStore()

func (s *Store) dirFor(kind Kind) (string, error) {
	var rel string
	switch kind {
	case KindIP:
		rel = IPListDir
	case KindDomain:
		rel = DomainListDir
	default:
		return "", fmt.Errorf("%w: %v", ErrUnsupportedKind, kind)
	}

	base, err := s.baseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, rel), nil
}

// Lists returns all CSV target files, newest first. A missing directory is
// treated as empty so a fresh install does not fail before the first import.
func (s *Store) Lists() ([]ListInfo, error) {
	var out []ListInfo

	for _, kind := range []Kind{KindIP, KindDomain} {
		dir, err := s.dirFor(kind)
		if err != nil {
			return nil, err
		}

		files, err := fileutil.ListFiles(dir, func(name string, _ os.FileInfo) bool {
			return fileutil.HasExt(name, ".csv")
		})
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}

		for _, f := range files {
			out = append(out, ListInfo{
				Kind:       kind,
				Name:       fileutil.StripExt(f.Name),
				Path:       f.Path,
				Size:       f.Info.Size(),
				ModifiedAt: f.Info.ModTime(),
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].ModifiedAt.After(out[j].ModifiedAt)
	})

	return out, nil
}

// validateListName rejects anything that isn't a plain file name, so a list
// name can never escape its target directory.
func validateListName(name string) error {
	if strings.TrimSpace(name) == "" || name == "." || name == ".." ||
		name != filepath.Base(name) ||
		strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("invalid target list name %q", name)
	}
	return nil
}

// csvName appends .csv unless it's already there.
func csvName(name string) string {
	if !fileutil.HasExt(name, ".csv") {
		return name + ".csv"
	}
	return name
}

// Info returns metadata for a target list file.
// Accepts an absolute path, a filename ("mylist.csv"), or a bare name ("mylist").
func (s *Store) Info(name string, kind Kind) (ListInfo, error) {
	dir, err := s.dirFor(kind)
	if err != nil {
		return ListInfo{}, err
	}

	fullPath := name
	if !filepath.IsAbs(name) {
		if err := validateListName(name); err != nil {
			return ListInfo{}, err
		}
		fullPath = filepath.Join(dir, csvName(name))
	}

	info, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return ListInfo{}, fmt.Errorf("%s list file not found: %s: %w", kind, name, ErrListNotFound)
		}
		return ListInfo{}, fmt.Errorf("stat file: %w", err)
	}

	if !info.Mode().IsRegular() {
		return ListInfo{}, fmt.Errorf("not a regular file: %s", fullPath)
	}

	return ListInfo{
		Kind:       kind,
		Name:       fileutil.StripExt(filepath.Base(fullPath)),
		Path:       fullPath,
		Size:       info.Size(),
		ModifiedAt: info.ModTime(),
	}, nil
}

// Path resolves a target list name to its absolute file path.
func (s *Store) Path(name string, kind Kind) (string, error) {
	dir, err := s.dirFor(kind)
	if err != nil {
		return "", err
	}

	if err := validateListName(name); err != nil {
		return "", err
	}

	return filepath.Join(dir, csvName(name)), nil
}

// Exists reports whether a target list file exists.
func (s *Store) Exists(name string, kind Kind) bool {
	p, err := s.Path(name, kind)
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// Package-level helpers use the default store rooted at fileutil.BasePath.

// Lists returns all CSV target files, newest first.
func Lists() ([]ListInfo, error) { return defaultStore.Lists() }

// Info returns metadata for a target list file.
func Info(name string, kind Kind) (ListInfo, error) { return defaultStore.Info(name, kind) }

// Path resolves a target list name to its absolute file path.
func Path(name string, kind Kind) (string, error) { return defaultStore.Path(name, kind) }

// Exists reports whether a target list file exists.
func Exists(name string, kind Kind) bool { return defaultStore.Exists(name, kind) }
