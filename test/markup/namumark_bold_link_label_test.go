package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

func Test_bold_closes_outside_link_labels(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "BoldLink", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	rendered := render("'''[[문서|{{{#fff '''굵게''' }}}]]'''")
	if strings.Contains(rendered, "[[문서") {
		t.Fatalf("link inside bold stayed literal: %s", rendered)
	}
	if !strings.HasPrefix(rendered, "<div class=\"opennamu_render_complete\"><b><a ") {
		t.Fatalf("bold/link nesting changed: %s", rendered)
	}
	if !strings.Contains(rendered, `<span style="color:#fff"><b>굵게</b>`) {
		t.Fatalf("middle inside the link label did not render: %s", rendered)
	}

	if plain := render("'''굵게'''"); !strings.Contains(plain, "<b>굵게</b>") {
		t.Fatalf("plain bold changed: %s", plain)
	}
}
