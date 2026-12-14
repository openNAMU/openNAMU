package test

import (
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Test_user_title_is_escaped locks the sink that prepends the stored user title
// to a rendered user name. The title is written only through a whitelist, but a
// legacy or imported row must still not become stored XSS.
func Test_user_title_is_escaped(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	payload := `<img src=x onerror="document.body.dataset.pwned=1">`
	if _, err := db.Exec(
		"insert into user_set (name, id, data) values ('user_title', 'title_user', ?)",
		payload,
	); err != nil {
		t.Fatalf("seed user_title: %v", err)
	}
	if _, err := db.Exec(
		"insert into user_set (name, id, data) values ('pw', 'title_user', 'x')",
	); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	rendered := tool.IP_parser(db, "title_user", "1.2.3.4")
	if strings.Contains(rendered, "<img") {
		t.Fatalf("user title rendered raw: %q", rendered)
	}
	if !strings.Contains(rendered, "&lt;img") {
		t.Fatalf("user title not escaped: %q", rendered)
	}

	// 사용자 정보 화면도 같은 경로를 사용한다.
	page := route.View_user(Identifier_config("1.2.3.4"), "title_user")
	if strings.Contains(page, `onerror="document.body.dataset.pwned=1"`) {
		t.Fatalf("user page rendered the payload raw")
	}
}
