package test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Setup_recent_change_acl_db builds a wiki with a public and a view-restricted
// document that both appear in the recent change feed.
func Setup_recent_change_acl_db(t *testing.T) *sql.DB {
	t.Helper()

	db_dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(db_dir, 0755); err != nil {
		t.Fatalf("mkdir %q: %v", db_dir, err)
	}

	os.Setenv("NAMU_DB", db_dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")

	tool.DB_init()
	db := tool.DB_connect()

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec("insert into alist (name, acl) values ('ip','document')")
	exec("insert into alist (name, acl) values ('user','user')")
	exec("insert into alist (name, acl) values ('owner','owner')")
	exec("insert into user_set (name, id, data) values ('acl','owner_ip','owner')")
	exec("insert into user_set (name, id, data) values ('acl','user_ip','user')")

	exec("insert into data (title, data) values ('PublicDoc', 'public body')")
	exec("insert into data (title, data) values ('SecretDoc', 'secret body')")
	exec("insert into acl (title, type, data) values ('SecretDoc', 'view', 'owner')")

	// rc/최근 변경 피드에 두 문서를 모두 올린다.
	now := tool.Get_time()
	for _, title := range []string{"PublicDoc", "SecretDoc"} {
		exec("insert into history (id, title, data, date, ip, send, leng, hide, type) values ('1', ?, 'body', ?, '1.2.3.4', 'reason', '9', '', '')", title, now)
		exec("insert into rc (id, title, date, type) values ('1', ?, ?, 'normal')", title, now)
	}

	return db
}

func Recent_change_titles(t *testing.T, config tool.Config, num string) []string {
	t.Helper()

	result := route.Api_list_recent_change(config, "normal", "50", num)
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("recent change response = %v, want ok", result["response"])
	}

	rows, ok := result["data"].([][]string)
	if !ok {
		t.Fatalf("recent change data type = %T", result["data"])
	}

	title_list := []string{}
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		title_list = append(title_list, row[1])
	}

	return title_list
}

func Recent_change_contains(title_list []string, want string) bool {
	for _, title := range title_list {
		if title == want {
			return true
		}
	}

	return false
}

// Test_recent_change_skips_unviewable_documents locks the fix for the public
// feed that exposed the title, editor and edit size of view-restricted pages.
func Test_recent_change_skips_unviewable_documents(t *testing.T) {
	db := Setup_recent_change_acl_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name        string
		config      tool.Config
		want_public bool
		want_secret bool
	}{
		{name: "anonymous", config: tool.Config{IP: "1.2.3.4"}, want_public: true, want_secret: false},
		{name: "regular", config: tool.Config{IP: "user_ip"}, want_public: true, want_secret: false},
		{name: "owner", config: tool.Config{IP: "owner_ip"}, want_public: true, want_secret: true},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			title_list := Recent_change_titles(t, test_case.config, "1")

			if got := Recent_change_contains(title_list, "PublicDoc"); got != test_case.want_public {
				t.Fatalf("PublicDoc present = %v, want %v (titles %v)", got, test_case.want_public, title_list)
			}
			if got := Recent_change_contains(title_list, "SecretDoc"); got != test_case.want_secret {
				t.Fatalf("SecretDoc present = %v, want %v (titles %v)", got, test_case.want_secret, title_list)
			}
		})
	}

	// history 테이블에서만 채워지는 구간도 같은 규칙을 따른다.
	if _, err := db.Exec("delete from rc where title = 'SecretDoc'"); err != nil {
		t.Fatalf("delete rc: %v", err)
	}
	if title_list := Recent_change_titles(t, tool.Config{IP: "1.2.3.4"}, "1"); Recent_change_contains(title_list, "SecretDoc") {
		t.Fatalf("history-only row leaked: %v", title_list)
	}
}

// Test_recent_change_page_fills_after_skipping checks that a page still fills
// when the newest rows belong to documents the requester cannot view.
func Test_recent_change_page_fills_after_skipping(t *testing.T) {
	db := Setup_recent_change_acl_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	// 가장 최근 60건을 모두 열람 불가 문서로 채운다.
	for i := 0; i < 60; i++ {
		title := fmt.Sprintf("Restricted%02d", i)
		exec("insert into data (title, data) values (?, 'secret body')", title)
		exec("insert into acl (title, type, data) values (?, 'view', 'owner')", title)
		exec("insert into rc (id, title, date, type) values ('1', ?, ?, 'normal')", title, fmt.Sprintf("2030-01-03 00:00:%02d", 59-i))
	}
	exec("update rc set date = '2030-01-02 00:00:00' where title in ('PublicDoc', 'SecretDoc')")

	// 그 아래에 공개 문서 50건을 둔다.
	for i := 0; i < 49; i++ {
		title := fmt.Sprintf("OpenDoc%02d", i)
		exec("insert into data (title, data) values (?, 'open body')", title)
		exec("insert into rc (id, title, date, type) values ('1', ?, ?, 'normal')", title, fmt.Sprintf("2030-01-01 00:00:%02d", 48-i))
	}

	title_list := Recent_change_titles(t, tool.Config{IP: "1.2.3.4"}, "1")
	if len(title_list) != 50 {
		t.Fatalf("allowed rows = %d, want 50", len(title_list))
	}
	if !Recent_change_contains(title_list, "PublicDoc") {
		t.Fatalf("PublicDoc missing from the filled page: %v", title_list[:3])
	}
	for _, title := range title_list {
		if len(title) >= 10 && title[:10] == "Restricted" {
			t.Fatalf("restricted row leaked: %v", title_list)
		}
		if title == "SecretDoc" {
			t.Fatalf("restricted row leaked: %v", title_list)
		}
	}
}
