package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_inline_markers_stay_on_one_line locks the seed behaviour where strike,
// underline, superscript and subscript pairs do not cross a raw newline but do
// allow links, footnotes and middle groups inside them.
func Test_inline_markers_stay_on_one_line(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "Marker", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	cases := []struct {
		source  string
		want    string
		notWant []string
	}{
		// 줄을 넘으면 짝이 되지 않는다.
		{source: "--A\nB--", notWant: []string{"<s>"}},
		{source: "__A\nB__", notWant: []string{"<u>"}},
		{source: "^^A\nB^^", notWant: []string{"<sup>"}},
		{source: ",,A\nB,,", notWant: []string{"<sub>"}},
		{source: "~~A\nB~~", notWant: []string{"<s>"}},
		// 한 줄 안에서는 중간그룹을 품을 수 있다.
		{source: "--A{{{#red B}}}C--", want: `<s>A<span style="color:red">B</span>C</s>`},
		{source: "^^A{{{#red B}}}C^^", want: `<span style="color:red">B</span>`},
		// 블록 위키 뒤의 취소선은 별개로 처리된다.
		{
			source: "---{{{#!wiki style=\"y\"\nA\n}}}\n--B--",
			want:   `<div style="y">A</div><br><s>B</s>`,
		},
	}

	for _, test_case := range cases {
		rendered := render(test_case.source)
		if test_case.want != "" && !strings.Contains(rendered, test_case.want) {
			t.Fatalf("%q rendered as %q, want %q", test_case.source, rendered, test_case.want)
		}
		for _, needle := range test_case.notWant {
			if strings.Contains(rendered, needle) {
				t.Fatalf("%q must not contain %q: %s", test_case.source, needle, rendered)
			}
		}
	}
}
