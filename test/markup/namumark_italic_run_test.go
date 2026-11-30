package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_italic_closes_on_longer_quote_run locks the legacy/seed behaviour where
// italic closes on the first two quotes of a longer run unless that run pairs
// with a later triple quote (bold inside italic).
func Test_italic_closes_on_longer_quote_run(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "Italic", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	cases := []struct {
		source string
		want   string
	}{
		{source: "''x'''", want: "<i>x</i>&#x27;"},
		{source: "''x''''", want: "<i>x</i>&#x27;&#x27;"},
		{source: "''a'''b''", want: "<i>a</i>&#x27;b&#x27;&#x27;"},
		{source: "''a'''b'''c''", want: "<i>a<b>b</b>c</i>"},
		{source: "\\'''!'''", want: "&#x27;<i>!</i>&#x27;"},
		{source: "''a''b''c''", want: "<i>a</i>b<i>c</i>"},
	}

	for _, test_case := range cases {
		rendered := render(test_case.source)
		if !strings.Contains(rendered, test_case.want) {
			t.Fatalf("%q rendered as %q, want %q", test_case.source, rendered, test_case.want)
		}
	}
}
