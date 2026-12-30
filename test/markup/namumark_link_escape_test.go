package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

func Test_namumark_link_escape_edges(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	cases := []struct {
		name  string
		input string
		want  []string
		avoid []string
	}{
		{
			name:  "escaped hash is part of the document name",
			input: `[[S\#ARP]]`,
			want:  []string{`href="/w/S%23ARP"`, `title="S#ARP"`},
			avoid: []string{`href="/w/S#ARP"`},
		},
		{
			name:  "leading escaped hash is a document, not an anchor",
			input: `[[\#fanPD Studio]]`,
			want:  []string{`href="/w/%23fanPD%20Studio"`},
			avoid: []string{`href="#fanPD`},
		},
		{
			name:  "escaped bracket does not end the link",
			input: `[[\X\]]]`,
			want:  []string{`title="X]"`, `href="/w/X%5D"`},
		},
		{
			name:  "trailing hash keeps the name",
			input: `[[S#ARP#]]`,
			want:  []string{`href="/w/S%23ARP%23"`},
		},
		{
			name:  "escaped parenthesis in file target",
			input: `[[파일:foo\)bar.png]]`,
			want:  []string{`title="파일:foo)bar.png"`, `href="/upload/foo%29bar"`},
			avoid: []string{`%5C%29`},
		},
		{
			name:  "plain anchor still works",
			input: `[[#앵커]]`,
			want:  []string{`class=" "`, `href="#%EC%95%B5%EC%BB%A4"`},
		},
		{
			name:  "document anchor still works",
			input: `[[문서#앵커]]`,
			want:  []string{`href="/w/%EB%AC%B8%EC%84%9C#%EC%95%B5%EC%BB%A4"`},
		},
	}
	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			html := markup.Get_render_direct_with_requester(db, "LinkDoc", test_case.input, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
			for _, needle := range test_case.want {
				if !strings.Contains(html, needle) {
					t.Fatalf("output missing %q\n got: %s", needle, html)
				}
			}
			for _, needle := range test_case.avoid {
				if strings.Contains(html, needle) {
					t.Fatalf("output must not contain %q\n got: %s", needle, html)
				}
			}
		})
	}
}
