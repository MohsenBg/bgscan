package target

import (
	"context"
	"math"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mustPrefix(t *testing.T, s string) netip.Prefix {
	t.Helper()

	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			t.Fatalf("parse prefix %q: %v", s, err)
		}
		return p
	}

	addr, err := netip.ParseAddr(s)
	if err != nil {
		t.Fatalf("parse addr %q: %v", s, err)
	}
	return netip.PrefixFrom(addr, addr.BitLen())
}

func writeTestCSV(t *testing.T, path string, rows []string) {
	t.Helper()

	data := strings.Join(rows, "\n")
	if data != "" {
		data += "\n"
	}

	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatalf("write test csv: %v", err)
	}
}

func readAllCSV(t *testing.T, path string) []Row {
	t.Helper()

	var out []Row
	err := ReadCSV(path, func(entry Row, _ int64) error {
		out = append(out, entry)
		return nil
	})
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	return out
}

func mustTargetPath(t *testing.T, name string, kind Kind) string {
	t.Helper()

	path, err := Path(name, kind)
	if err != nil {
		t.Fatalf("Path(%q, %v): %v", name, kind, err)
	}
	return path
}

// TestImport_MapPath_DedupesAndMasks: the in-memory import path drops duplicates and masks prefixes.
func TestImport_MapPath_DedupesAndMasks(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "src.csv")

	writeTestCSV(t, src, []string{
		"10.0.0.1/24,0,,1",
		"10.0.0.0/24,0,,1",
		"1.1.1.1,0,,1",
		"1.1.1.1/32,0,,1",
		"2.2.2.2,0,,0",
	})

	result, err := Import(context.Background(), src, "mylist", ImportOptions{
		MaxMapFileSize:     1 << 20, // force map path for this small file
		MaxInMemoryEntries: 100,
	})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}

	if result.IPs != 3 || result.Domains != 0 {
		t.Fatalf("Import() result = %+v, want 3 IPs and 0 domains", result)
	}

	got := readAllCSV(t, mustTargetPath(t, "mylist", KindIP))
	want := []Row{
		{IP: mustPrefix(t, "10.0.0.0/24"), Enable: true},
		{IP: mustPrefix(t, "1.1.1.1/32"), Enable: true},
		{IP: mustPrefix(t, "2.2.2.2/32"), Enable: false},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Import map mismatch\ngot:  %#v\nwant: %#v", got, want)
	}

	if Exists("mylist", KindDomain) {
		t.Fatal("IP-only import must not create a domain file")
	}
}

// TestImport_DiskPath_DedupesAndSorts: the on-disk import path sorts the file and drops duplicates.
func TestImport_DiskPath_DedupesAndSorts(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "src.csv")

	writeTestCSV(t, src, []string{
		"3.3.3.3,0,,1",
		"1.1.1.1,0,,1",
		"10.0.0.1/24,0,,1",
		"10.0.0.0/24,0,,1",
		"1.1.1.1/32,0,,1",
		"2.2.2.2,0,,0",
	})

	result, err := Import(context.Background(), src, "mylist", ImportOptions{
		MaxMapFileSize: 0, // force disk path
	})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}

	if result.IPs != 4 || result.Domains != 0 {
		t.Fatalf("Import() result = %+v, want 4 IPs and 0 domains", result)
	}

	got := readAllCSV(t, mustTargetPath(t, "mylist", KindIP))
	want := []Row{
		{IP: mustPrefix(t, "1.1.1.1/32"), Enable: true},
		{IP: mustPrefix(t, "10.0.0.0/24"), Enable: true},
		{IP: mustPrefix(t, "2.2.2.2/32"), Enable: false},
		{IP: mustPrefix(t, "3.3.3.3/32"), Enable: true},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Import disk mismatch\ngot:  %#v\nwant: %#v", got, want)
	}
}

// TestImport_DiskPath_DedupesKindPortAndPath: the on-disk path treats kind, port, and path as part of an entry identity.
func TestImport_DiskPath_DedupesKindPortAndPath(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "src.csv")

	writeTestCSV(t, src, []string{
		"example.com,443,/a,1",
		"EXAMPLE.com,443,/a,1",  // same target: case-insensitive domain
		"example.com,443,/b,1",  // different path
		"example.com,8443,/a,1", // different port
		"8.8.8.8,53,,1",
		"8.8.8.8,53,,1",  // exact duplicate
		"8.8.8.8,853,,1", // different port
		"1.1.1.1,0,,1",
	})

	result, err := Import(context.Background(), src, "mixed", ImportOptions{
		MaxMapFileSize: 0, // force disk path
	})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}

	if result.IPs != 3 || result.Domains != 3 {
		t.Fatalf("Import() result = %+v, want 3 IPs and 3 domains", result)
	}

	gotIPs := readAllCSV(t, mustTargetPath(t, "mixed", KindIP))
	wantIPs := []Row{
		{IP: mustPrefix(t, "1.1.1.1/32"), Enable: true},
		{IP: mustPrefix(t, "8.8.8.8/32"), Port: 53, Enable: true},
		{IP: mustPrefix(t, "8.8.8.8/32"), Port: 853, Enable: true},
	}
	if !reflect.DeepEqual(gotIPs, wantIPs) {
		t.Fatalf("Import disk IP mismatch\ngot:  %#v\nwant: %#v", gotIPs, wantIPs)
	}

	gotDomains := readAllCSV(t, mustTargetPath(t, "mixed", KindDomain))
	wantDomains := []Row{
		{Kind: KindDomain, Domain: "example.com", Port: 443, RequestURI: "/a", Enable: true},
		{Kind: KindDomain, Domain: "example.com", Port: 443, RequestURI: "/b", Enable: true},
		{Kind: KindDomain, Domain: "example.com", Port: 8443, RequestURI: "/a", Enable: true},
	}
	if !reflect.DeepEqual(gotDomains, wantDomains) {
		t.Fatalf("Import disk domain mismatch\ngot:  %#v\nwant: %#v", gotDomains, wantDomains)
	}
}

// TestImport_MapPath_RespectsMaxInMemoryEntries: the in-memory path fails once the entry cap is passed.
func TestImport_MapPath_RespectsMaxInMemoryEntries(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "src.csv")

	writeTestCSV(t, src, []string{
		"1.1.1.1,0,,1",
		"2.2.2.2,0,,1",
	})

	_, err := Import(context.Background(), src, "mylist", ImportOptions{
		MaxMapFileSize:     1 << 20,
		MaxInMemoryEntries: 1,
	})
	if err == nil {
		t.Fatal("Import() error = nil, want memory limit error")
	}

	if !strings.Contains(err.Error(), "in-memory entry limit") {
		t.Fatalf("unexpected error: %v", err)
	}

	if Exists("mylist", KindIP) || Exists("mylist", KindDomain) {
		t.Fatal("failed import must not publish a destination file")
	}
}

// TestImport_MapPath_DedupesKindPortAndPath: the in-memory path treats kind, port, and path as part of an entry identity.
func TestImport_MapPath_DedupesKindPortAndPath(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "src.csv")

	writeTestCSV(t, src, []string{
		"example.com,443,/a,1",
		"EXAMPLE.com,443,/a,1",  // same target: case-insensitive domain
		"example.com,443,/b,1",  // different path
		"example.com,8443,/a,1", // different port
		"8.8.8.8,53,,1",
		"8.8.8.8,53,,1",  // exact duplicate
		"8.8.8.8,853,,1", // different port
	})

	result, err := Import(context.Background(), src, "mixed", ImportOptions{
		MaxMapFileSize:     1 << 20,
		MaxInMemoryEntries: 100,
	})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}

	if result.IPs != 2 || result.Domains != 3 {
		t.Fatalf("Import() result = %+v, want 2 IPs and 3 domains", result)
	}

	gotIPs := readAllCSV(t, mustTargetPath(t, "mixed", KindIP))
	wantIPs := []Row{
		{IP: mustPrefix(t, "8.8.8.8/32"), Port: 53, Enable: true},
		{IP: mustPrefix(t, "8.8.8.8/32"), Port: 853, Enable: true},
	}
	if !reflect.DeepEqual(gotIPs, wantIPs) {
		t.Fatalf("Import map IP mismatch\ngot:  %#v\nwant: %#v", gotIPs, wantIPs)
	}

	gotDomains := readAllCSV(t, mustTargetPath(t, "mixed", KindDomain))
	wantDomains := []Row{
		{Kind: KindDomain, Domain: "example.com", Port: 443, RequestURI: "/a", Enable: true},
		{Kind: KindDomain, Domain: "example.com", Port: 443, RequestURI: "/b", Enable: true},
		{Kind: KindDomain, Domain: "example.com", Port: 8443, RequestURI: "/a", Enable: true},
	}
	if !reflect.DeepEqual(gotDomains, wantDomains) {
		t.Fatalf("Import map domain mismatch\ngot:  %#v\nwant: %#v", gotDomains, wantDomains)
	}
}

// TestImport_RejectsExistingTarget: import refuses a name that already has a target list.
func TestImport_RejectsExistingTarget(t *testing.T) {
	for _, existingKind := range []Kind{KindIP, KindDomain} {
		t.Run(existingKind.String(), func(t *testing.T) {
			base := setBaseDir(t)

			existing := filepath.Join(targetDir(base, existingKind), "existing.csv")
			mustWriteFile(t, existing, "1.1.1.1,0,,1\n")

			src := filepath.Join(t.TempDir(), "src.csv")
			writeTestCSV(t, src, []string{"1.1.1.1,0,,1"})

			_, err := Import(context.Background(), src, "existing", DefaultImportOptions())
			if err == nil || !strings.Contains(err.Error(), "already exists") {
				t.Fatalf("Import() error = %v, want already exists", err)
			}

			otherKind := KindDomain
			if existingKind == KindDomain {
				otherKind = KindIP
			}
			if Exists("existing", otherKind) {
				t.Fatalf("Import() must not create the %v file when the %v file exists", otherKind, existingKind)
			}
		})
	}
}

// TestImport_NoValidTargets: import fails when the source has no valid targets.
func TestImport_NoValidTargets(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "src.csv")
	writeTestCSV(t, src, []string{"# no targets here", ""})

	_, err := Import(context.Background(), src, "mylist", DefaultImportOptions())
	if err == nil || !strings.Contains(err.Error(), "no valid targets") {
		t.Fatalf("Import() error = %v, want no valid targets", err)
	}

	if Exists("mylist", KindIP) || Exists("mylist", KindDomain) {
		t.Fatal("invalid import must not create destination files")
	}
}

// TestImport_DomainOnlyDoesNotCreateIPFile: a domain-only import writes no IP list file.
func TestImport_DomainOnlyDoesNotCreateIPFile(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "src.csv")
	writeTestCSV(t, src, []string{"example.com,443,,1"})

	result, err := Import(context.Background(), src, "domains", DefaultImportOptions())
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}

	if result.IPs != 0 || result.Domains != 1 {
		t.Fatalf("Import() result = %+v, want 0 IPs and 1 domain", result)
	}

	if Exists("domains", KindIP) {
		t.Fatal("domain-only import must not create an IP file")
	}
	if !Exists("domains", KindDomain) {
		t.Fatal("domain-only import must create a domain file")
	}
}

// TestCountAll_DomainCountsAsOne: a domain entry counts as exactly one target.
func TestCountAll_DomainCountsAsOne(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "count-domain.csv")

	writeTestCSV(t, path, []string{
		"example.com,0,,1",
		"example.com,443,,1",
		"10.0.0.0/30,0,,1",
	})

	got, err := CountAll(path)
	if err != nil {
		t.Fatalf("CountAll() error = %v", err)
	}

	var want uint64 = 6 // domain + domain + 4 addresses
	if got != want {
		t.Fatalf("CountAll() = %d, want %d", got, want)
	}
}

// TestImport_AcceptsFlexibleInput: import accepts the short row forms that ParseCSVInputRecord allows.
func TestImport_AcceptsFlexibleInput(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "plain.csv")
	writeTestCSV(t, src, []string{
		"1.1.1.1",
		"2.2.2.2,0",
		"example.com",
	})

	result, err := Import(context.Background(), src, "mixed", DefaultImportOptions())
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if result.IPs != 2 || result.Domains != 1 {
		t.Fatalf("Import() result = %+v, want 2 IPs and 1 domain", result)
	}

	gotIPs := readAllCSV(t, mustTargetPath(t, "mixed", KindIP))
	wantIPs := []Row{
		{IP: mustPrefix(t, "1.1.1.1/32"), Enable: true},
		{IP: mustPrefix(t, "2.2.2.2/32"), Enable: false},
	}
	if !reflect.DeepEqual(gotIPs, wantIPs) {
		t.Fatalf("IP import mismatch\ngot:  %#v\nwant: %#v", gotIPs, wantIPs)
	}

	gotDomains := readAllCSV(t, mustTargetPath(t, "mixed", KindDomain))
	wantDomains := []Row{
		{Kind: KindDomain, Domain: "example.com", Enable: true},
	}
	if !reflect.DeepEqual(gotDomains, wantDomains) {
		t.Fatalf("domain import mismatch\ngot:  %#v\nwant: %#v", gotDomains, wantDomains)
	}
}

// TestImport_TXT_Mixed: a plain-text list supports IPs, IPv6 ports, domains,
// URLs, comments, and duplicate removal.
func TestImport_TXT_Mixed(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "src.txt")
	writeTestCSV(t, src, []string{
		"# comment",
		"// comment",
		"1.1.1.1",
		"1.1.1.1",
		"10.0.0.1/24",
		"2001:db8::1",
		"[2001:db8::1]:443",
		"http://1.1.1.2:8080/a",
		"example.com",
		"https://example.com:8443/path",
	})

	result, err := Import(context.Background(), src, "txtmixed", DefaultImportOptions())
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if result.IPs != 5 || result.Domains != 2 {
		t.Fatalf("Import() result = %+v, want 5 IPs and 2 domains", result)
	}

	gotIPs := readAllCSV(t, mustTargetPath(t, "txtmixed", KindIP))
	wantIPs := []Row{
		{IP: mustPrefix(t, "1.1.1.1/32"), Enable: true},
		{IP: mustPrefix(t, "10.0.0.0/24"), Enable: true},
		{IP: mustPrefix(t, "2001:db8::1/128"), Enable: true},
		{IP: mustPrefix(t, "2001:db8::1/128"), Port: 443, Enable: true},
		{IP: mustPrefix(t, "1.1.1.2/32"), Port: 8080, RequestURI: "/a", Enable: true},
	}
	if !reflect.DeepEqual(gotIPs, wantIPs) {
		t.Fatalf("IP import mismatch\ngot:  %#v\nwant: %#v", gotIPs, wantIPs)
	}

	gotDomains := readAllCSV(t, mustTargetPath(t, "txtmixed", KindDomain))
	wantDomains := []Row{
		{Kind: KindDomain, Domain: "example.com", Enable: true},
		{Kind: KindDomain, Domain: "example.com", Port: 8443, RequestURI: "/path", Enable: true},
	}
	if !reflect.DeepEqual(gotDomains, wantDomains) {
		t.Fatalf("domain import mismatch\ngot:  %#v\nwant: %#v", gotDomains, wantDomains)
	}
}

// TestImport_TXT_ReportsInvalidLine: invalid TXT rows fail with their source line.
func TestImport_TXT_ReportsInvalidLine(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "bad.txt")
	writeTestCSV(t, src, []string{
		"# comment",
		"1.1.1.1",
		"bad target",
		"2.2.2.2",
	})

	_, err := Import(context.Background(), src, "bad", DefaultImportOptions())
	if err == nil {
		t.Fatal("Import() error = nil, want line error")
	}
	if !strings.Contains(err.Error(), "line 3") || !strings.Contains(err.Error(), "bad target") {
		t.Fatalf("Import() error = %q, want line 3 and bad target", err)
	}
	if Exists("bad", KindIP) || Exists("bad", KindDomain) {
		t.Fatal("failed import must not publish destination files")
	}
}

// TestImport_CSV_ReportsInvalidLine: invalid CSV rows fail with their source line.
func TestImport_CSV_ReportsInvalidLine(t *testing.T) {
	setBaseDir(t)

	src := filepath.Join(t.TempDir(), "bad.csv")
	writeTestCSV(t, src, []string{
		"# comment",
		"",
		"1.1.1.1,0,,1",
		"not-a-target,0,,1",
		"2.2.2.2,0,,1",
	})

	_, err := Import(context.Background(), src, "badcsv", DefaultImportOptions())
	if err == nil {
		t.Fatal("Import() error = nil, want line error")
	}
	if !strings.Contains(err.Error(), "line 4") || !strings.Contains(err.Error(), "not-a-target") {
		t.Fatalf("Import() error = %q, want line 4 and invalid row", err)
	}
	if Exists("badcsv", KindIP) || Exists("badcsv", KindDomain) {
		t.Fatal("failed import must not publish destination files")
	}
}

// TestLoadAll: LoadAll reads every entry of a list into memory.
func TestLoadAll(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "input.csv")

	writeTestCSV(t, path, []string{
		"1.1.1.1,0,,1",
		"2.2.2.2,0,,0",
		"10.0.0.0/31,0,,1",
	})

	got, err := LoadAll(path)
	if err != nil {
		t.Fatalf("LoadAll() error = %v", err)
	}

	want := []Row{
		{IP: mustPrefix(t, "1.1.1.1/32"), Enable: true},
		{IP: mustPrefix(t, "2.2.2.2/32"), Enable: false},
		{IP: mustPrefix(t, "10.0.0.0/31"), Enable: true},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadAll mismatch\ngot:  %#v\nwant: %#v", got, want)
	}
}

// TestCountAll: CountAll expands prefixes into address counts.
func TestCountAll(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "count.csv")

	writeTestCSV(t, path, []string{
		"1.1.1.1,0,,1",     // 1
		"10.0.0.0/30,0,,1", // 4
		"2.2.2.2,0,,0",     // 1
	})

	got, err := CountAll(path)
	if err != nil {
		t.Fatalf("CountAll() error = %v", err)
	}

	var want uint64 = 6
	if got != want {
		t.Fatalf("CountAll() = %d, want %d", got, want)
	}
}

// TestCountActive: CountActive counts only enabled entries.
func TestCountActive(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "active.csv")

	writeTestCSV(t, path, []string{
		"1.1.1.1,0,,1",     // 1
		"2.2.2.2,0,,0",     // 0
		"10.0.0.0/30,0,,1", // 4
		"10.0.0.8/31,0,,0", // 0
	})

	got, err := CountActive(path)
	if err != nil {
		t.Fatalf("CountActive() error = %v", err)
	}

	var want uint64 = 5
	if got != want {
		t.Fatalf("CountActive() = %d, want %d", got, want)
	}
}

// TestCountIPRow: countRow counts one address per host bit of a prefix.
func TestCountIPRow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   netip.Prefix
		want uint64
	}{
		{
			name: "single IPv4",
			in:   mustPrefix(t, "1.1.1.1"),
			want: 1,
		},
		{
			name: "IPv4 /32",
			in:   mustPrefix(t, "10.0.0.1/32"),
			want: 1,
		},
		{
			name: "IPv4 /31",
			in:   mustPrefix(t, "10.0.0.0/31"),
			want: 2,
		},
		{
			name: "IPv4 /30",
			in:   mustPrefix(t, "10.0.0.0/30"),
			want: 4,
		},
		{
			name: "IPv4 /24",
			in:   mustPrefix(t, "10.0.0.0/24"),
			want: 256,
		},
		{
			name: "IPv6 single",
			in:   mustPrefix(t, "2001:db8::1"),
			want: 1,
		},
		{
			name: "IPv6 /128",
			in:   mustPrefix(t, "2001:db8::1/128"),
			want: 1,
		},
		{
			name: "IPv6 /64 saturates to MaxUint64",
			in:   mustPrefix(t, "2001:db8::/64"),
			want: math.MaxUint64,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := countRow(NewIPRow(tt.in, 0, true))
			if got != tt.want {
				t.Fatalf("countRow(%q) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}
