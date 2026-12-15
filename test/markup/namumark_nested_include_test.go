package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

func Test_include_is_not_nested(t *testing.T) {
	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	seed := func(title string, data string) {
		t.Helper()
		if _, err := db.Exec("delete from data where title = ?", title); err != nil {
			t.Fatalf("delete %q: %v", title, err)
		}
		if _, err := db.Exec("insert into data (title, data) values (?, ?)", title, data); err != nil {
			t.Fatalf("seed %q: %v", title, err)
		}
	}

	seed("틀:상자", "상자-본문\n[include(틀:상자/설명문서)]")
	seed("틀:상자/설명문서", "설명문서-본문\n[include(틀:상자)]")

	render := func(doc_name string, source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, doc_name, source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	page := render("일반문서", "[include(틀:상자)]")
	if !strings.Contains(page, "상자-본문") {
		t.Fatalf("template body missing: %s", page)
	}
	if strings.Contains(page, "설명문서-본문") {
		t.Fatalf("nested include expanded on an including page: %s", page)
	}
	if strings.Count(page, "상자-본문") != 1 {
		t.Fatalf("template body repeated: %s", page)
	}

	template_page := render("틀:상자", "상자-본문\n[include(틀:상자/설명문서)]")
	if !strings.Contains(template_page, "설명문서-본문") {
		t.Fatalf("documentation missing on the template page: %s", template_page)
	}
	if strings.Count(template_page, "상자-본문") != 1 {
		t.Fatalf("template body should appear once: %s", template_page)
	}
	if strings.Count(template_page, "설명문서-본문") != 1 {
		t.Fatalf("documentation expanded more than once: %s", template_page)
	}

	seed("틀:마크상자", "마크상자-본문\n[include(틀:마크설명)]")
	seed("틀:마크설명", "마크설명-본문")

	macro_page := markup.Get_render_direct_with_requester(db, "일반문서", "[include(틀:마크상자)]", "macromark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	if !strings.Contains(macro_page, "마크상자-본문") {
		t.Fatalf("macromark template body missing: %s", macro_page)
	}
	if strings.Contains(macro_page, "마크설명-본문") {
		t.Fatalf("macromark nested include expanded: %s", macro_page)
	}

	macro_template_page := markup.Get_render_direct_with_requester(db, "틀:마크상자", "마크상자-본문\n[include(틀:마크설명)]", "macromark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	if !strings.Contains(macro_template_page, "마크설명-본문") {
		t.Fatalf("macromark documentation missing on the template page: %s", macro_template_page)
	}
}
