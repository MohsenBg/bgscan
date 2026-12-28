package config

import "testing"

// TestParseHTTPScanMode checks that ParseHTTPScanMode accepts valid modes in
// any case, defaults empty input to CDN mode, and rejects unknown modes.
func TestParseHTTPScanMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in      string
		want    HTTPScanMode
		wantErr bool
	}{
		{"", HTTPScanModeCDN, false},
		{"cdn", HTTPScanModeCDN, false},
		{"CDN", HTTPScanModeCDN, false},
		{" cdn ", HTTPScanModeCDN, false},
		{"direct", HTTPScanModeDirect, false},
		{"DIRECT", HTTPScanModeDirect, false},
		{" direct ", HTTPScanModeDirect, false},
		{"invalid", "", true},
	}

	for _, tt := range tests {
		got, err := ParseHTTPScanMode(tt.in)
		if (err != nil) != tt.wantErr {
			t.Fatalf("ParseHTTPScanMode(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
		}
		if got != tt.want {
			t.Errorf("ParseHTTPScanMode(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
