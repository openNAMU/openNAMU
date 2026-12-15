package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

func Test_escaped_braces_inside_middles(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "EscapedMiddle", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	cases := []struct {
		source  string
		want    string
		notWant []string
	}{
		{
			source:  `{{{#blue \{{{\#\!wiki \}\}\}}}}`,
			want:    `<span style="color:blue">{{{#!wiki }}}</span>`,
			notWant: []string{"{{{#blue"},
		},
		{
			source:  `{{{#red \{{{X}}}`,
			want:    `<span style="color:red">{{{X</span>`,
			notWant: []string{"{{{#red \\"},
		},

		{
			source: `{{{\}}}`,
			want:   `<code>\</code>`,
		},
		{
			source: `{{{|}}}, {{{\}}}, {{{#}}}`,
			want:   `<code>|</code>, <code>\</code>, <code>#</code>`,
		},
	}

	for _, test_case := range cases {
		rendered := render(test_case.source)
		if !strings.Contains(rendered, test_case.want) {
			t.Fatalf("%q rendered as %q, want %q", test_case.source, rendered, test_case.want)
		}
		for _, needle := range test_case.notWant {
			if strings.Contains(rendered, needle) {
				t.Fatalf("%q leaked %q: %s", test_case.source, needle, rendered)
			}
		}
	}
}
