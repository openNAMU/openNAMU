package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

func Test_multiline_middle_with_trailing_space(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "MultiMiddle", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	cases := []struct {
		source string
		want   string
	}{
		{source: "{{{#red\nB }}}", want: `<span style="color:red">B </span>`},
		{source: "{{{#red\nB \n}}}", want: `<span style="color:red">B <br></span>`},
		{source: "{{{#red\nB\n }}}", want: `<span style="color:red">B<br> </span>`},
		{source: "{{{#red B \nC }}}", want: `<span style="color:red">B <br>C </span>`},
		{source: "{{{+2\n큰글자 }}}", want: `<span style="font-size:140%">큰글자 </span>`},

		{source: "||a||<(>\n{{{#ffffff\nB \n }}} ||", want: `<span style="color:#ffffff">B <br> </span>`},
	}

	for _, test_case := range cases {
		rendered := render(test_case.source)
		if !strings.Contains(rendered, test_case.want) {
			t.Fatalf("%q rendered as %q, want %q", test_case.source, rendered, test_case.want)
		}
	}
}
