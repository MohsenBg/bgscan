package target

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", filepath.Dir(path), err)
	}

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q): %v", path, err)
	}
}

func mustSetModTime(t *testing.T, path string, modTime time.Time) {
	t.Helper()

	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatalf("Chtimes(%q): %v", path, err)
	}
}

// setBaseDir points the default store at a temp dir and returns that dir.
func setBaseDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	old := defaultStore
	defaultStore = NewStore(dir)

	t.Cleanup(func() {
		defaultStore = old
	})

	return dir
}

func targetDir(base string, kind Kind) string {
	switch kind {
	case KindDomain:
		return filepath.Join(base, DomainListDir)
	default:
		return filepath.Join(base, IPListDir)
	}
}

// TestPath: a bare list name resolves into the right directory for its kind.
func TestPath(t *testing.T) {
	base := setBaseDir(t)

	tests := []struct {
		name string
		kind Kind
		want string
	}{
		{"IP", KindIP, filepath.Join(base, IPListDir, "mylist.csv")},
		{"Domain", KindDomain, filepath.Join(base, DomainListDir, "mylist.csv")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Path("mylist", tt.kind)
			if err != nil {
				t.Fatalf("Path() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("Path() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestExists: Exists reports true only for lists on disk.
func TestExists(t *testing.T) {
	base := setBaseDir(t)

	ipPath := filepath.Join(base, IPListDir, "mylist.csv")
	mustWriteFile(t, ipPath, "1.1.1.1,0,,1\n")

	if !Exists("mylist", KindIP) {
		t.Fatalf("Exists(%q, IP) = false, want true", "mylist")
	}
	if !Exists("mylist.csv", KindIP) {
		t.Fatalf("Exists(%q, IP) = false, want true", "mylist.csv")
	}
	if Exists("mylist", KindDomain) {
		t.Fatalf("Exists(%q, Domain) = true, want false", "mylist")
	}
	if Exists("missing", KindIP) {
		t.Fatalf("Exists(%q, IP) = true, want false", "missing")
	}
}

// TestInfo_ByName: file info loads from a bare list name.
func TestInfo_ByName(t *testing.T) {
	base := setBaseDir(t)

	p := filepath.Join(base, IPListDir, "alpha.csv")
	mustWriteFile(t, p, "1.1.1.1,0,,1\n")

	info, err := Info("alpha", KindIP)
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	if info.Kind != KindIP {
		t.Fatalf("Kind = %v, want %v", info.Kind, KindIP)
	}
	if info.Name != "alpha" {
		t.Fatalf("Name = %q, want %q", info.Name, "alpha")
	}
	if info.Path != p {
		t.Fatalf("Path = %q, want %q", info.Path, p)
	}
	if info.Size == 0 {
		t.Fatalf("Size = 0, want > 0")
	}
}

// TestInfo_DomainByName: file info loads for a domain list from a bare name.
func TestInfo_DomainByName(t *testing.T) {
	base := setBaseDir(t)

	p := filepath.Join(base, DomainListDir, "example.csv")
	mustWriteFile(t, p, "example.com,0,,1\n")

	info, err := Info("example", KindDomain)
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	if info.Kind != KindDomain {
		t.Fatalf("Kind = %v, want %v", info.Kind, KindDomain)
	}
	if info.Path != p {
		t.Fatalf("Path = %q, want %q", info.Path, p)
	}
}

// TestInfo_ByFilenameWithExt: file info loads from a name that already ends in .csv.
func TestInfo_ByFilenameWithExt(t *testing.T) {
	base := setBaseDir(t)

	p := filepath.Join(base, IPListDir, "beta.csv")
	mustWriteFile(t, p, "2.2.2.2,0,,0\n")

	info, err := Info("beta.csv", KindIP)
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	if info.Name != "beta" {
		t.Fatalf("Name = %q, want %q", info.Name, "beta")
	}
	if info.Path != p {
		t.Fatalf("Path = %q, want %q", info.Path, p)
	}
}

// TestInfo_ByAbsolutePath: file info loads from an absolute path.
func TestInfo_ByAbsolutePath(t *testing.T) {
	base := setBaseDir(t)

	p := filepath.Join(base, "abs.csv")
	mustWriteFile(t, p, "3.3.3.3,0,,1\n")

	info, err := Info(p, KindIP)
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	if info.Name != "abs" {
		t.Fatalf("Name = %q, want %q", info.Name, "abs")
	}
	if info.Path != p {
		t.Fatalf("Path = %q, want %q", info.Path, p)
	}
}

// TestInfo_NotFound: a missing list returns an error that wraps ErrListNotFound.
func TestInfo_NotFound(t *testing.T) {
	setBaseDir(t)

	_, err := Info("missing", KindIP)
	if !errors.Is(err, ErrListNotFound) {
		t.Fatalf("Info() error = %v, want ErrListNotFound", err)
	}
}

// TestInfo_NotRegularFile: a directory in place of a list file is rejected.
func TestInfo_NotRegularFile(t *testing.T) {
	base := setBaseDir(t)

	dirPath := filepath.Join(base, IPListDir, "dir.csv")
	if err := os.MkdirAll(dirPath, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", dirPath, err)
	}

	_, err := Info("dir", KindIP)
	if err == nil {
		t.Fatal("expected error for non-regular file, got nil")
	}
}

// TestLists_SortsNewestFirstAndFiltersCSV: Lists returns CSV lists only, newest first.
func TestLists_SortsNewestFirstAndFiltersCSV(t *testing.T) {
	base := setBaseDir(t)

	oldTime := time.Now().Add(-2 * time.Hour)
	midTime := time.Now().Add(-1 * time.Hour)
	newTime := time.Now()

	ipOld := filepath.Join(base, IPListDir, "old.csv")
	domainMid := filepath.Join(base, DomainListDir, "mid.csv")
	domainNew := filepath.Join(base, DomainListDir, "new.csv")
	ignore := filepath.Join(base, IPListDir, "ignore.txt")

	mustWriteFile(t, ipOld, "1.1.1.1,0,,1\n")
	mustWriteFile(t, domainMid, "mid.example,0,,1\n")
	mustWriteFile(t, domainNew, "new.example,0,,1\n")
	mustWriteFile(t, ignore, "x\n")

	mustSetModTime(t, ipOld, oldTime)
	mustSetModTime(t, domainMid, midTime)
	mustSetModTime(t, domainNew, newTime)

	got, err := Lists()
	if err != nil {
		t.Fatalf("Lists() error = %v", err)
	}

	want := []struct {
		name string
		kind Kind
	}{
		{"new", KindDomain},
		{"mid", KindDomain},
		{"old", KindIP},
	}

	if len(got) != len(want) {
		t.Fatalf("len(Lists()) = %d, want %d", len(got), len(want))
	}

	for i, w := range want {
		if got[i].Name != w.name || got[i].Kind != w.kind {
			t.Fatalf("got[%d] = (%q, %v), want (%q, %v)", i, got[i].Name, got[i].Kind, w.name, w.kind)
		}
		if filepath.Ext(got[i].Path) != ".csv" {
			t.Fatalf("unexpected non-csv path returned: %q", got[i].Path)
		}
	}
}

// TestLists_MissingDirectories: Lists returns an empty result when no list directory exists.
func TestLists_MissingDirectories(t *testing.T) {
	setBaseDir(t)

	got, err := Lists()
	if err != nil {
		t.Fatalf("Lists() error = %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("Lists() len = %d, want 0", len(got))
	}
}

// TestPathRejectsInvalidNames: names with path separators or parent parts are rejected.
func TestPathRejectsInvalidNames(t *testing.T) {
	setBaseDir(t)

	invalid := []string{"", "   ", ".", "..", "../x", "../../etc/passwd", "a/b", `a\b`}

	for _, kind := range []Kind{KindIP, KindDomain} {
		for _, name := range invalid {
			path, err := Path(name, kind)
			if err == nil {
				t.Errorf("Path(%q, %v) = %q, want error", name, kind, path)
				continue
			}

			if !strings.Contains(err.Error(), "invalid target list name") {
				t.Errorf("Path(%q, %v) error = %v, want invalid target list name", name, kind, err)
			}

			if _, err := Info(name, kind); err == nil {
				t.Errorf("Info(%q, %v) should fail", name, kind)
			}
		}
	}
}

// TestPathAcceptsValidNames: plain list names are accepted.
func TestPathAcceptsValidNames(t *testing.T) {
	base := setBaseDir(t)

	valid := map[string]string{
		"mylist":     "mylist.csv",
		"mylist.csv": "mylist.csv",
		"MY.CSV":     "MY.CSV",
	}

	for _, kind := range []Kind{KindIP, KindDomain} {
		for name, file := range valid {
			path, err := Path(name, kind)
			if err != nil {
				t.Fatalf("Path(%q, %v) error = %v", name, kind, err)
			}

			want := filepath.Join(targetDir(base, kind), file)
			if path != want {
				t.Errorf("Path(%q, %v) = %q, want %q", name, kind, path, want)
			}
		}
	}
}

// TestInfoAcceptsAbsolutePath: an absolute path bypasses list name checks.
func TestInfoAcceptsAbsolutePath(t *testing.T) {
	base := setBaseDir(t)

	abs := filepath.Join(base, "absolute.csv")
	if err := os.WriteFile(abs, []byte("10.0.0.0/8,0,,1\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}

	info, err := Info(abs, KindDomain)
	if err != nil {
		t.Fatalf("Info(%q) error = %v", abs, err)
	}

	if info.Path != abs {
		t.Errorf("Path = %q, want %q", info.Path, abs)
	}
	if info.Kind != KindDomain {
		t.Errorf("Kind = %v, want %v", info.Kind, KindDomain)
	}
}
