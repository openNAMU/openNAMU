package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_footnote_empty_body locks the seed behaviour where "[*]" is an empty
// footnote reference while a whitespace-only body stays literal text.
func Test_footnote_empty_body(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "Footnote", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	// 빈 각주는 참조와 목록이 만들어진다.
	empty := render("A[*]B")
	if !strings.Contains(empty, "opennamu_footnote") {
		t.Fatalf("empty footnote did not render: %s", empty)
	}

	// 공백만 있는 본문은 글자로 남는다.
	for _, source := range []string{"A[* ]B", "A[*\n]B"} {
		rendered := render(source)
		if strings.Contains(rendered, "opennamu_footnote") {
			t.Fatalf("%q must stay literal: %s", source, rendered)
		}
		if !strings.Contains(rendered, "[*") {
			t.Fatalf("%q lost its text: %s", source, rendered)
		}
	}

	// 일반 각주는 그대로 동작한다.
	if normal := render("A[* 내용]B"); !strings.Contains(normal, "opennamu_footnote") {
		t.Fatalf("normal footnote broke: %s", normal)
	}
}
