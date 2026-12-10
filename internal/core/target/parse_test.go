package target

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestParseRecord: ParseRecord accepts valid rows and rejects bad ports, paths, and enable values.
func TestParseRecord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   []string
		want    Row
		wantErr bool
	}{
		{
			name:  "ValidIP",
			input: []string{"1.1.1.1", "0", "", "1"},
			want:  Row{IP: mustPrefix(t, "1.1.1.1/32"), Enable: true},
		},
		{
			name:  "ValidIPDisabled",
			input: []string{"1.1.1.1", "0", "", "0"},
			want:  Row{IP: mustPrefix(t, "1.1.1.1/32")},
		},
		{
			name:  "CIDR",
			input: []string{"10.0.0.0/24", "0", "", "1"},
			want:  Row{IP: mustPrefix(t, "10.0.0.0/24"), Enable: true},
		},
		{
			name:  "CIDRMasked",
			input: []string{"10.0.0.5/24", "0", "", "1"},
			want:  Row{IP: mustPrefix(t, "10.0.0.0/24"), Enable: true},
		},
		{
			name:  "Spaces",
			input: []string{"  8.8.8.8  ", "0", "", "1"},
			want:  Row{IP: mustPrefix(t, "8.8.8.8/32"), Enable: true},
		},
		{
			name:  "IPWithPort",
			input: []string{"8.8.8.8", "8080", "", "1"},
			want:  Row{IP: mustPrefix(t, "8.8.8.8/32"), Port: 8080, Enable: true},
		},
		{
			name:  "IPWithPortAndPath",
			input: []string{"8.8.8.8", "443", "/resolve", "1"},
			want:  Row{IP: mustPrefix(t, "8.8.8.8/32"), Port: 443, RequestURI: "/resolve", Enable: true},
		},
		{
			name:  "CanonicalEmptyPortAndPath",
			input: []string{"8.8.8.8", "0", "", "1"},
			want:  Row{IP: mustPrefix(t, "8.8.8.8/32"), Enable: true},
		},
		{
			name:  "Domain",
			input: []string{"example.com", "0", "", "1"},
			want:  Row{Kind: KindDomain, Domain: "example.com", Enable: true},
		},
		{
			name:  "DomainLowercased",
			input: []string{"EXAMPLE.com", "0", "", "0"},
			want:  Row{Kind: KindDomain, Domain: "example.com"},
		},
		{
			name:  "DomainWithPort",
			input: []string{"example.com", "8443", "", "1"},
			want:  Row{Kind: KindDomain, Domain: "example.com", Port: 8443, Enable: true},
		},
		{
			name:  "DomainWithPortAndPath",
			input: []string{"example.com", "443", "/dns-query", "1"},
			want:  Row{Kind: KindDomain, Domain: "example.com", Port: 443, RequestURI: "/dns-query", Enable: true},
		},
		{
			name:  "DomainWithEmptyPort",
			input: []string{"example.com", "", "/path", "1"},
			want:  Row{Kind: KindDomain, Domain: "example.com", RequestURI: "/path", Enable: true},
		},
		{
			name:  "PathWithoutLeadingSlashIsNormalized",
			input: []string{"example.com", "443", "dns-query", "1"},
			want:  Row{Kind: KindDomain, Domain: "example.com", Port: 443, RequestURI: "/dns-query", Enable: true},
		},
		{
			name:  "TrailingMeasurementsIgnored",
			input: []string{"1.1.1.1", "443", "/x", "1", "extra", "more"},
			want:  Row{IP: mustPrefix(t, "1.1.1.1/32"), Port: 443, RequestURI: "/x", Enable: true},
		},
		{
			name:    "ResultRowRejected",
			input:   []string{"1.1.1.1", "12ms", "443", "1", "3"},
			wantErr: true,
		},
		{
			name:    "LegacyOneColumnRejected",
			input:   []string{"1.1.1.1"},
			wantErr: true,
		},
		{
			name:    "LegacyTwoColumnRejected",
			input:   []string{"1.1.1.1", "1"},
			wantErr: true,
		},
		{
			name:    "LegacyThreeColumnRejected",
			input:   []string{"1.1.1.1", "8080", "1"},
			wantErr: true,
		},
		{
			name:    "EmptyRecord",
			input:   []string{},
			wantErr: true,
		},
		{
			name:    "EmptyValue",
			input:   []string{"", "0", "", "1"},
			wantErr: true,
		},
		{
			name:    "InvalidIP",
			input:   []string{"not-an-ip", "0", "", "1"},
			wantErr: true,
		},
		{
			name:    "SchemeRejected",
			input:   []string{"https://example.com", "0", "", "1"},
			wantErr: true,
		},
		{
			name:    "PathInValueRejected",
			input:   []string{"example.com/path", "0", "", "1"},
			wantErr: true,
		},
		{
			name:    "SingleLabelRejected",
			input:   []string{"localhost", "0", "", "1"},
			wantErr: true,
		},
		{
			name:    "InvalidPort",
			input:   []string{"example.com", "70000", "", "1"},
			wantErr: true,
		},
		{
			name:    "NonNumericPort",
			input:   []string{"example.com", "abc", "", "1"},
			wantErr: true,
		},
		{
			name:    "PathQueryRejected",
			input:   []string{"example.com", "443", "/x?y", "1"},
			wantErr: true,
		},
		{
			name:    "PathSpaceRejected",
			input:   []string{"example.com", "443", "/x y", "1"},
			wantErr: true,
		},
		{
			name:    "InvalidEnable",
			input:   []string{"example.com", "443", "", "yes"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseRecord(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseRecord() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseRecord() error = %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseRecord() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

// TestParseInputRecord: ParseInputRecord fills the missing fields of short import rows.
func TestParseInputRecord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input []string
		want  Row
	}{
		{
			name:  "OneColumnDefaultsEnabled",
			input: []string{"1.1.1.1"},
			want:  Row{IP: mustPrefix(t, "1.1.1.1/32"), Enable: true},
		},
		{
			name:  "TwoColumnsEnable",
			input: []string{"1.1.1.1", "0"},
			want:  Row{IP: mustPrefix(t, "1.1.1.1/32")},
		},
		{
			name:  "ThreeColumnsPortEnable",
			input: []string{"1.1.1.1", "8080", "1"},
			want:  Row{IP: mustPrefix(t, "1.1.1.1/32"), Port: 8080, Enable: true},
		},
		{
			name:  "FourColumns",
			input: []string{"example.com", "443", "/x", "1"},
			want:  Row{Kind: KindDomain, Domain: "example.com", Port: 443, RequestURI: "/x", Enable: true},
		},
		{
			name:  "DomainOneColumn",
			input: []string{"example.com"},
			want:  Row{Kind: KindDomain, Domain: "example.com", Enable: true},
		},
		{
			name:  "CIDROneColumn",
			input: []string{"10.0.0.5/24"},
			want:  Row{IP: mustPrefix(t, "10.0.0.0/24"), Enable: true},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseInputRecord(tt.input)
			if err != nil {
				t.Fatalf("ParseInputRecord() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseInputRecord() = %#v, want %#v", got, tt.want)
			}
		})
	}

	if _, err := ParseInputRecord([]string{"a", "b", "c", "d", "e"}); err == nil {
		t.Fatal("ParseInputRecord() accepted five fields")
	}
}

// TestStreamActiveSequential: sequential streaming skips disabled rows and expands CIDR ranges.
func TestStreamActiveSequential(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "stream_test.csv")

	data := "" +
		"1.1.1.1,0,,1\n" +
		"2.2.2.2,0,,0\n" +
		"3.3.3.3,0,,1\n"

	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("RespectsLimit", func(t *testing.T) {
		t.Parallel()

		out := make(chan Target, 10)
		ctx := context.Background()

		err := StreamActive(nil, ctx, path, 1, false, out)
		close(out)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		want := []Target{NewIPTarget(mustParseAddr(t, "1.1.1.1"), 0, "")}

		if got := collectFromChan(out); !reflect.DeepEqual(got, want) {
			t.Fatalf("results = %v, want %v", got, want)
		}
	})

	t.Run("ContextCancellation", func(t *testing.T) {
		t.Parallel()

		out := make(chan Target) // unbuffered to force select path
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := StreamActive(nil, ctx, path, 10, false, out)
		if err == nil {
			t.Fatal("expected context error, got nil")
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})
}

// TestStreamActiveSequential_PortAndPathTravelWithTheRow: sequential streaming keeps the port and path of each row.
func TestStreamActiveSequential_PortAndPathTravelWithTheRow(t *testing.T) {
	t.Parallel()

	path := mustWriteShuffleFile(t, "portpath.csv", "8.8.8.8,8080,/resolve,1\n")

	out := make(chan Target, 10)
	if err := StreamActive(nil, context.Background(), path, 0, false, out); err != nil {
		t.Fatalf("StreamActive: %v", err)
	}
	close(out)

	got := collectFromChan(out)
	if len(got) != 1 {
		t.Fatalf("streamed %d targets, want 1", len(got))
	}
	want := NewIPTarget(mustParseAddr(t, "8.8.8.8"), 8080, "/resolve")
	if !reflect.DeepEqual(got[0], want) {
		t.Fatalf("streamed target = %+v, want %+v", got[0], want)
	}
}

// TestStreamActive_DomainIsOneTarget: a domain row streams as one target and is not expanded.
func TestStreamActive_DomainIsOneTarget(t *testing.T) {
	t.Parallel()

	path := mustWriteShuffleFile(t, "domain.csv", "Example.COM,8443,/dns-query,1\n")

	want := NewDomainTarget("example.com", 8443, "/dns-query")

	for _, shuffled := range []bool{false, true} {
		out := make(chan Target, 10)
		err := StreamActive(nil, context.Background(), path, 0, shuffled, out)
		close(out)

		if err != nil {
			t.Fatalf("shuffled=%v: unexpected error: %v", shuffled, err)
		}
		if got := collectFromChan(out); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
			t.Fatalf("shuffled=%v: streamed %v, want %v", shuffled, got, want)
		}
	}
}

// TestStreamActive_DisabledDomainSkipped: a disabled domain row is not streamed.
func TestStreamActive_DisabledDomainSkipped(t *testing.T) {
	t.Parallel()

	path := mustWriteShuffleFile(t, "disabled-domain.csv", "example.com,0,,0\n")

	for _, shuffled := range []bool{false, true} {
		out := make(chan Target, 10)
		err := StreamActive(nil, context.Background(), path, 0, shuffled, out)
		close(out)

		if err != nil {
			t.Fatalf("shuffled=%v: unexpected error: %v", shuffled, err)
		}
		if got := collectFromChan(out); len(got) != 0 {
			t.Fatalf("shuffled=%v: disabled domain produced %v", shuffled, got)
		}
	}
}
