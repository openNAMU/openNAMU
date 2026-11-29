package test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Setup_search_acl_db builds a schema with a public document and a
// view-restricted document whose body contains marker words.
func Setup_search_acl_db(t *testing.T) *sql.DB {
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

	// 익명/일반 사용자가 위키를 열람할 수 있는 기본 상태
	exec("insert into alist (name, acl) values ('ip','view')")
	exec("insert into alist (name, acl) values ('user','view')")
	exec("insert into alist (name, acl) values ('owner','owner')")
	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")
	exec("insert into user_set (name, id, data) values ('acl','regular_ip','user')")

	exec("insert into data (title, data) values ('PublicDoc', 'public zebrafishquartz page with code is orchidmeridian')")
	exec("insert into data (title, data) values ('SecretDoc', 'confidential zebrafishquartz line. the launch code is orchidmeridian. Ready to launch?')")
	exec("insert into data (title, data) values ('Restricted100', 'zebrafishquartz filler 100')")
	exec("insert into data (title, data) values ('Restricted101', 'zebrafishquartz filler 101')")
	exec("insert into acl (title, data, type) values ('SecretDoc','owner','view')")
	exec("insert into acl (title, data, type) values ('Restricted100','owner','view')")
	exec("insert into acl (title, data, type) values ('Restricted101','owner','view')")

	// 페이지 채움 검증용: zebrakey를 가진 공개 문서 60개
	for i := 0; i < 60; i++ {
		exec("insert into data (title, data) values (?, 'zebrakey page')", fmt.Sprintf("Filler%02d", i))
	}

	return db
}

func Search_acl_titles(t *testing.T, config tool.Config, keyword string, search_type string) []string {
	t.Helper()

	result := route.Api_func_search(config, keyword, "1", search_type)
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("search %q: response = %v, want ok", keyword, result["response"])
	}

	title_list, ok := result["data"].([]string)
	if !ok {
		t.Fatalf("search %q: data type = %T, want []string", keyword, result["data"])
	}

	return title_list
}

// Test_search_data_skips_unviewable_documents locks the fix for the content
// search read path that listed restricted documents and let the LIKE fallback
// act as a wildcard oracle on their bodies.
func Test_search_data_skips_unviewable_documents(t *testing.T) {
	db := Setup_search_acl_db(t)
	defer tool.DB_close(db)

	anon := tool.Config{IP: "1.2.3.4"}
	regular := tool.Config{IP: "regular_ip"}
	admin := tool.Config{IP: "admin_ip"}

	// 1. 본문 검색은 열람 불가 문서를 노출하지 않는다.
	if got := Search_acl_titles(t, anon, "zebrafishquartz", "data"); strings.Join(got, ",") != "PublicDoc" {
		t.Fatalf("anonymous body search = %v, want [PublicDoc]", got)
	}
	if got := Search_acl_titles(t, regular, "orchidmeridian", "data"); strings.Join(got, ",") != "PublicDoc" {
		t.Fatalf("regular body search = %v, want [PublicDoc]", got)
	}

	// 2. 열람 권한이 있으면 그대로 보인다.
	if got := Search_acl_titles(t, admin, "orchidmeridian", "data"); strings.Join(got, ",") != "PublicDoc,SecretDoc" {
		t.Fatalf("admin body search = %v, want [PublicDoc SecretDoc]", got)
	}

	// 3. SQL 폴백의 LIKE 와일드카드로 본문을 추정할 수 없다.
	for _, keyword := range []string{
		"code is o%?",
		"code is or%?",
		"code is orchidmeridian%?",
		"launch code is orchidmeridian%?",
		"confidential%?",
	} {
		if got := Search_acl_titles(t, anon, keyword, "data"); len(got) != 0 {
			t.Fatalf("wildcard probe %q = %v, want empty", keyword, got)
		}
	}

	// 4. %와 _는 리터럴로 취급된다.
	if got := Search_acl_titles(t, anon, "%", "data"); len(got) != 0 {
		t.Fatalf("literal %% search = %v, want empty", got)
	}
	if got := Search_acl_titles(t, anon, "zebrafish_uartz", "data"); len(got) != 0 {
		t.Fatalf("literal _ search = %v, want empty", got)
	}

	// 5. 열람 불가 문서를 건너뛰어도 한 페이지가 채워진다.
	result := route.Api_func_search(anon, "zebrakey", "1", "data")
	title_list, _ := result["data"].([]string)
	if len(title_list) != 50 {
		t.Fatalf("page size = %d, want 50", len(title_list))
	}
	if has_next, _ := result["has_next"].(bool); !has_next {
		t.Fatalf("has_next = false, want true")
	}

	// 6. 제목 검색도 열람 권한 없는 문서의 제목을 노출하지 않는다.
	if got := Search_acl_titles(t, anon, "SecretDoc", "title"); len(got) != 0 {
		t.Fatalf("anonymous title search = %v, want empty", got)
	}
	if got := Search_acl_titles(t, admin, "SecretDoc", "title"); strings.Join(got, ",") != "SecretDoc" {
		t.Fatalf("admin title search = %v, want [SecretDoc]", got)
	}
}
