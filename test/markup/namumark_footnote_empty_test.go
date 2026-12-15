package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

func Test_footnote_empty_body(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "Footnote", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	empty := render("A[*]B")
	if !strings.Contains(empty, "opennamu_footnote") {
		t.Fatalf("empty footnote did not render: %s", empty)
	}

	for _, source := range []string{"A[* ]B", "A[*\n]B"} {
		rendered := render(source)
		if strings.Contains(rendered, "opennamu_footnote") {
			t.Fatalf("%q must stay literal: %s", source, rendered)
		}
		if !strings.Contains(rendered, "[*") {
			t.Fatalf("%q lost its text: %s", source, rendered)
		}
	}

	if normal := render("A[* 내용]B"); !strings.Contains(normal, "opennamu_footnote") {
		t.Fatalf("normal footnote broke: %s", normal)
	}
}
