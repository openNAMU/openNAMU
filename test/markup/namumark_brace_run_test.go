package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_code_span_brace_runs locks the plan rule that a run of four or five
// braces keeps the extra braces as text and opens the literal with the last
// three ("{{{{{x}}}}}" -> "{{" + code + "}}").
func Test_code_span_brace_runs(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "BraceRun", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	cases := []struct {
		source string
		want   string
	}{
		{source: "{{{{x}}}}", want: "{<code>x</code>}"},
		{source: "{{{{{x}}}}}", want: "{{<code>x</code>}}"},
		{source: "a{{{{{x}}}}}b", want: "a{{<code>x</code>}}b"},
		{source: "{{{{#!html A}}}}", want: "{A}"},
		{source: "{{{{{#!html A}}}}}", want: "{{A}}"},
		{source: "{{{x}}}", want: "<code>x</code>"},
	}

	for _, test_case := range cases {
		rendered := render(test_case.source)
		if !strings.Contains(rendered, test_case.want) {
			t.Fatalf("%q rendered as %q, want %q", test_case.source, rendered, test_case.want)
		}
	}
}
