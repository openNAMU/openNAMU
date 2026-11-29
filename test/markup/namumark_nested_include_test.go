package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_include_is_not_nested locks the documented rule that include macros
// cannot be nested ("틀 속의 틀"): when a document includes a template, the
// template's own include of its documentation stays hidden, and circular
// template/documentation pairs do not expand repeatedly.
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

	// 문서가 틀을 include하면 틀 본문만 보이고, 틀의 include(설명문서)는 확장되지 않는다.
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

	// 틀 문서 자체를 열면 설명문서가 보이지만, 설명문서가 되부르는 틀은 다시 확장되지 않는다.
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

	// 매크로마크도 같은 규칙을 따른다.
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
