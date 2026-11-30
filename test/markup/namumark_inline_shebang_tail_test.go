package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_inline_shebang_with_trailing_text locks the rule that a shebang literal
// which opens and closes on the same line with text after it stays inline, so
// the groups that follow are still parsed (the seed templates place
// "{{{#!html …}}}" right before "{{{#!wiki …}}}" in one table cell).
func Test_inline_shebang_with_trailing_text(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "ShebangTail", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	cases := []struct {
		source  string
		want    string
		notWant []string
	}{
		{
			source:  "{{{#!html A}}}{{{#red B}}}",
			want:    `A<span style="color:red">B</span>`,
			notWant: []string{"{{{#red"},
		},
		{
			source:  "{{{#!html <b>x</b>}}}{{{#red B}}}",
			want:    `<b>x</b><span style="color:red">B</span>`,
			notWant: []string{"{{{#red"},
		},
		{
			source:  "||{{{#!html <b>x</b>}}}{{{#!wiki style=\"y\"\nZ\n}}}||",
			want:    `<b>x</b><div style="y">Z</div>`,
			notWant: []string{"{{{#!wiki", "}}}"},
		},
		{
			source:  "||{{{#!html <b>x</b>}}}{{{#000\nZ\n}}}||",
			want:    `<span style="color:#000">Z`,
			notWant: []string{"{{{#000"},
		},
		{
			source: "{{{#!wiki style=\"x\" A}}}B",
			want:   `<div style="x">A</div>B`,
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
