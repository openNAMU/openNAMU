package test

import (
	"testing"

	"opennamu/route/tool/markup/backlink"
)

func Test_Normalize_external_host_bare_hostname(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"bare full host", "example.com", "example.com"},
		{"bare subdomain", "sub.example.com", "sub.example.com"},
		{"bare with scheme", "https://example.com", "example.com"},
		{"bare uppercase", "EXAMPLE.COM", "example.com"},
		{"bare idn", "예.커", "xn--2j5b.xn--ve7b"},
		{"ip rejected", "1.2.3.4", ""},
		{"ipv4 localhost rejected", "localhost", ""},
		{"trailing dot stripped", "example.com.", "example.com"},
	}
	for _, c := range cases {
		got := backlink.Normalize_external_host(c.input)
		if got != c.want {
			t.Errorf("backlink.Normalize_external_host(%q) = %q, want %q", c.input, got, c.want)
		}
	}
}
