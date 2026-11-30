package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_vote_macro_renders_link_card locks the document macro [vote(id)] that
// embeds a vote as a card linking to the vote page (issue #2553).
func Test_vote_macro_renders_link_card(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}

	exec("insert into vote (name, id, subject, data, user, type, acl) values ('정식 투표', '7', '테스트 설명', '가\n나', '', 'open', '')")
	exec("insert into vote (name, id, subject, data, user, type, acl) values ('end_date', '7', '', '2026-12-31', '', 'option', '')")
	exec("insert into vote (name, id, subject, data, user, type, acl) values ('<script>x</script>', '8', '<b>s</b>', '가', '', 'open', '')")

	render := func(markup_name string, source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "VoteDoc", source, markup_name, "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	for _, markup_name := range []string{"namumark", "macromark"} {
		rendered := render(markup_name, "문단 [vote(7)] 문단")
		for _, want := range []string{
			`href="/vote/7"`,
			"정식 투표",
			"테스트 설명",
			"2026-12-31",
			`class="opennamu_vote_macro"`,
		} {
			if !strings.Contains(rendered, want) {
				t.Fatalf("[%s] missing %q: %s", markup_name, want, rendered)
			}
		}
		if strings.Contains(rendered, "[vote(7)]") {
			t.Fatalf("[%s] macro text leaked: %s", markup_name, rendered)
		}

		// 투표 제목/설명의 HTML은 escape된다.
		escaped := render(markup_name, "[vote(8)]")
		if strings.Contains(escaped, "<script>") || !strings.Contains(escaped, "&lt;script&gt;") {
			t.Fatalf("[%s] vote title not escaped: %s", markup_name, escaped)
		}

		// 없는 투표는 id를 라벨로 남긴다.
		missing := render(markup_name, "[vote(999)]")
		if !strings.Contains(missing, `href="/vote/999"`) || !strings.Contains(missing, "999") {
			t.Fatalf("[%s] missing vote id not shown: %s", markup_name, missing)
		}

		// 빈 인자는 아무것도 그리지 않는다.
		if empty := render(markup_name, "[vote()]"); strings.Contains(empty, "opennamu_vote_macro") {
			t.Fatalf("[%s] empty argument rendered a card: %s", markup_name, empty)
		}
	}

	// 코드 스팬과 escape된 호출은 글자로 남는다.
	if code := render("namumark", "{{{ [vote(7)] }}}"); !strings.Contains(code, "<code>[vote(7)]</code>") {
		t.Fatalf("code span changed: %s", code)
	}
	if literal := render("namumark", `\[vote(7)]`); !strings.Contains(literal, "[vote(7)]") || strings.Contains(literal, "opennamu_vote_macro") {
		t.Fatalf("escaped macro changed: %s", literal)
	}

	// 이름이 다른 매크로는 확장되지 않는다.
	if other := render("namumark", "[votex(7)]"); !strings.Contains(other, "[votex(7)]") {
		t.Fatalf("unrelated macro changed: %s", other)
	}
}
