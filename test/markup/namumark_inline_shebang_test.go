package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_inline_shebang_keeps_text_on_the_same_line locks the seed rendering of
// "{{{#!html …}}}text": the closing braces join the following text directly
// instead of leaving a line break.
func Test_inline_shebang_keeps_text_on_the_same_line(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "SameLine", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	cases := []struct {
		source string
		want   string
	}{
		{source: "{{{#!html A}}}B", want: "AB"},
		{source: "{{{#!html A}}} B", want: "A B"},
		{source: "{{{#!html <b>A</b>}}}B", want: "<b>A</b>B"},
		{source: "{{{#!html A\nB}}}C", want: "A\nBC"},
		{source: "{{{#!html\nA}}}B", want: "AB"},
		{source: "X{{{#!html A}}}B", want: "XAB"},
	}

	for _, test_case := range cases {
		rendered := render(test_case.source)
		if !strings.Contains(rendered, test_case.want) {
			t.Fatalf("%q rendered as %q, want %q inside", test_case.source, rendered, test_case.want)
		}
	}
}

// Test_inline_if_with_korean_parameter locks the seed template pattern where an
// inline #!if tests a Korean parameter and continues on the next line.
func Test_inline_if_with_korean_parameter(t *testing.T) {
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

	// 더시드 틀:상세 내용과 같은 형태(설명대상이 있으면 문구를 덧붙인다).
	seed("틀:상세 내용", strings.Join([]string{
		`{{{#!wiki style="border-left: 4px #4188f1 solid; padding: 5px 10px;"`,
		`'''→ {{{#!if 설명대상!=null`,
		`{{{#!html @설명대상@}}}에 대한 }}}자세한 내용은 [[@문서명@]] 문서를 참고하십시오.'''`,
		`}}}`,
	}, "\n"))

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "일반문서", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	with_parameter := render("[include(틀:상세 내용, 설명대상=UEFA, 문서명=UEFA 챔피언스 리그)]")
	if !strings.Contains(with_parameter, "UEFA에 대한 자세한 내용은") {
		t.Fatalf("korean include parameter did not render: %s", with_parameter)
	}

	// 조건이 거짓이면 문구가 빠지고 뒤 문장만 남는다.
	without_parameter := render("[include(틀:상세 내용, 문서명=UEFA 챔피언스 리그)]")
	if strings.Contains(without_parameter, "에 대한 자세한") {
		t.Fatalf("false #!if branch rendered: %s", without_parameter)
	}
	if !strings.Contains(without_parameter, "자세한 내용은") {
		t.Fatalf("text after the #!if group missing: %s", without_parameter)
	}

	// 여러 줄 인라인 #!if의 본문 끝 공백이 뒤 텍스트와 이어진다.
	spaced := render("{{{#!if 1==1\nUEFA }}}에 대한 설명")
	if !strings.Contains(spaced, "UEFA 에 대한 설명") {
		t.Fatalf("trailing space inside the inline #!if body lost: %s", spaced)
	}
}

// Test_same_link_class_survives_includes keeps the seed behaviour where a link
// back to the page being viewed stays marked, even when the link sits inside an
// included template.
func Test_same_link_class_survives_includes(t *testing.T) {
	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	exec("delete from data where title in ('틀:호스트', '틀:링크틀')")
	exec("insert into data (title, data) values ('틀:호스트', '[include(틀:링크틀)]')")
	exec("insert into data (title, data) values ('틀:링크틀', '[[틀:호스트]] 링크')")

	rendered := markup.Get_render_direct_with_requester(db, "틀:호스트", "[include(틀:링크틀)]", "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	if !strings.Contains(rendered, "opennamu_same_link") {
		t.Fatalf("same-document link inside an include lost its class: %s", rendered)
	}

	// 다른 문서를 포함한 경우에는 같은 링크 표시가 붙지 않는다.
	other := markup.Get_render_direct_with_requester(db, "다른문서", "[include(틀:링크틀)]", "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	if strings.Contains(other, "opennamu_same_link") {
		t.Fatalf("same-document class added for an unrelated page: %s", other)
	}
}
