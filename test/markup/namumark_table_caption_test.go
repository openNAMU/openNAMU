package test

import (
	"strings"
	"testing"

	"opennamu/route/tool/markup"
)

func Render_namumark_caption(input string) string {
	return markup.Get_render_direct(nil, "CaptionDoc", input, "namumark", "ref", "view")["data"]
}

// Test_namumark_table_caption_escaped_pipe covers the reported regression:
// "|" inside a table caption must stay a literal pipe when escaped as \|.
func Test_namumark_table_caption_escaped_pipe(t *testing.T) {
	render := Render_namumark_caption("|안녕하세요 \\| 반갑습니다| ||a||b||")
	if !strings.Contains(render, "<caption>안녕하세요 | 반갑습니다</caption>") {
		t.Fatalf("escaped caption missing: %q", render)
	}
	if !strings.Contains(render, ">a</td>") || !strings.Contains(render, ">b</td>") {
		t.Fatalf("cells missing: %q", render)
	}

	render = Render_namumark_caption("|x \\| y||c||d||")
	if !strings.Contains(render, "<caption>x | y</caption>") {
		t.Fatalf("escaped caption (row same line) missing: %q", render)
	}
}

// Test_namumark_table_caption_only_line keeps the "|caption|" line followed by
// rows on the next lines working (the form the report used).
func Test_namumark_table_caption_only_line(t *testing.T) {
	render := Render_namumark_caption("|캡션만|\n||e||f||")
	if !strings.Contains(render, "<caption>캡션만</caption>") {
		t.Fatalf("standalone caption missing: %q", render)
	}
	if !strings.Contains(render, ">e</td>") || !strings.Contains(render, ">f</td>") {
		t.Fatalf("cells missing: %q", render)
	}

	// 표가 뒤따르지 않는 |텍스트| 줄은 표가 아니라 본문으로 남는다.
	render = Render_namumark_caption("|그냥 텍스트|\n\n다음 문단")
	if strings.Contains(render, "<table") {
		t.Fatalf("isolated |text| line became a table: %q", render)
	}
}
