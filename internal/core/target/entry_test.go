package target

import (
	"net/netip"
	"reflect"
	"testing"
)

// TestNew: NewIPRow builds an IP entry with the given enable state.
func TestNew(t *testing.T) {
	tests := []struct {
		name   string
		ip     netip.Prefix
		enable bool
		want   Row
	}{
		{
			name:   "EnabledIPv4Single",
			ip:     mustPrefix(t, "1.1.1.1"),
			enable: true,
			want:   Row{IP: mustPrefix(t, "1.1.1.1"), Enable: true},
		},
		{
			name:   "DisabledIPv4Single",
			ip:     mustPrefix(t, "1.1.1.1"),
			enable: false,
			want:   Row{IP: mustPrefix(t, "1.1.1.1"), Enable: false},
		},
		{
			name:   "EnabledCIDR",
			ip:     mustPrefix(t, "10.0.0.0/24"),
			enable: true,
			want:   Row{IP: mustPrefix(t, "10.0.0.0/24"), Enable: true},
		},
		{
			name:   "EnabledIPv6Single",
			ip:     mustPrefix(t, "2001:db8::1"),
			enable: true,
			want:   Row{IP: mustPrefix(t, "2001:db8::1"), Enable: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewIPRow(tt.ip, 0, tt.enable)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewIPRow() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

// TestRow_IsSingle: IsSingle is true only for full-length prefixes.
func TestRow_IsSingle(t *testing.T) {
	tests := []struct {
		name string
		ip   netip.Prefix
		want bool
	}{
		{
			name: "IPv4Single",
			ip:   mustPrefix(t, "192.168.1.1"),
			want: true,
		},
		{
			name: "IPv6Single",
			ip:   mustPrefix(t, "2001:db8::1"),
			want: true,
		},
		{
			name: "IPv4CIDR24",
			ip:   mustPrefix(t, "10.0.0.0/24"),
			want: false,
		},
		{
			name: "IPv4CIDR8",
			ip:   mustPrefix(t, "10.0.0.0/8"),
			want: false,
		},
		{
			name: "IPv6CIDR64",
			ip:   mustPrefix(t, "2001:db8::/64"),
			want: false,
		},
		{
			name: "IPv4HostPrefix32",
			ip:   mustPrefix(t, "8.8.8.8/32"),
			want: true,
		},
		{
			name: "IPv6HostPrefix128",
			ip:   mustPrefix(t, "2001:db8::1/128"),
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := Row{IP: tt.ip}
			if got := i.IsSingle(); got != tt.want {
				t.Errorf("Row.IsSingle(%s) = %v, want %v", tt.ip, got, tt.want)
			}
		})
	}
}

// TestRow_IsSingleDomain: a domain entry is never a single address.
func TestRow_IsSingleDomain(t *testing.T) {
	t.Parallel()

	if NewDomainRow("example.com", true).IsSingle() {
		t.Fatal("domain entry must not be reported as a single IP")
	}
}

// TestRow_EncodeCSV: EncodeCSV writes value, port, path, and enable in order.
func TestRow_EncodeCSV(t *testing.T) {
	tests := []struct {
		name string
		in   Row
		want []string
	}{
		{
			name: "EnabledSingleIPv4",
			in:   Row{IP: mustPrefix(t, "1.2.3.4"), Enable: true},
			want: []string{"1.2.3.4/32", "0", "", "1"},
		},
		{
			name: "DisabledSingleIPv4",
			in:   Row{IP: mustPrefix(t, "1.2.3.4"), Enable: false},
			want: []string{"1.2.3.4/32", "0", "", "0"},
		},
		{
			name: "EnabledCIDR",
			in:   Row{IP: mustPrefix(t, "10.0.0.0/24"), Enable: true},
			want: []string{"10.0.0.0/24", "0", "", "1"},
		},
		{
			name: "EnabledSingleIPv6",
			in:   Row{IP: mustPrefix(t, "2001:db8::1"), Enable: true},
			want: []string{"2001:db8::1/128", "0", "", "1"},
		},
		{
			name: "WithPort",
			in:   Row{IP: mustPrefix(t, "1.2.3.4"), Port: 8080, Enable: true},
			want: []string{"1.2.3.4/32", "8080", "", "1"},
		},
		{
			name: "WithPortAndPath",
			in:   Row{IP: mustPrefix(t, "1.2.3.4"), Port: 443, RequestURI: "/login", Enable: true},
			want: []string{"1.2.3.4/32", "443", "/login", "1"},
		},
		{
			name: "Domain",
			in:   NewDomainRow("example.com", true),
			want: []string{"example.com", "0", "", "1"},
		},
		{
			name: "DomainWithPortAndPath",
			in: Row{
				Kind:       KindDomain,
				Domain:     "example.com",
				Port:       443,
				RequestURI: "/dns-query",
				Enable:     true,
			},
			want: []string{"example.com", "443", "/dns-query", "1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.in.EncodeCSV()
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("EncodeCSV() = %v, want %v", got, tt.want)
			}
		})
	}
}
