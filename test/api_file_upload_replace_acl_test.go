package test

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

const file_replace_acl_doc = "file:Logo.png"

// Setup_file_replace_acl_db builds a wiki with a file page whose edit ACL is
// limited to the owner group, and returns the stored file path.
func Setup_file_replace_acl_db(t *testing.T) (*sql.DB, string) {
	t.Helper()

	db_dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(db_dir, 0755); err != nil {
		t.Fatalf("mkdir %q: %v", db_dir, err)
	}
	image_dir := filepath.Join(t.TempDir(), "images")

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

	// 기본 설치와 같은 익명 권한과 관리자 그룹
	exec("insert into alist (name, acl) values ('ip','document')")
	exec("insert into alist (name, acl) values ('ip','upload')")
	exec("insert into alist (name, acl) values ('ip','captcha_pass')")
	exec("insert into alist (name, acl) values ('user','user')")
	exec("insert into alist (name, acl) values ('owner','owner')")
	exec("insert into user_set (name, id, data) values ('acl','owner_ip','owner')")
	exec("insert into user_set (name, id, data) values ('acl','user_ip','user')")
	exec("insert into html_filter (html, kind, plus, plus_t) values ('png','extension','','')")
	exec("insert into other (name, data, coverage) values ('image_where', ?, '')", image_dir)

	return db, image_dir
}

// File_replace_acl_seed_page seeds the file page and the stored bytes.
func File_replace_acl_seed_page(t *testing.T, db *sql.DB, image_dir string, page_exists bool) string {
	t.Helper()

	if page_exists {
		if _, err := db.Exec("insert into data (title, data) values (?, ?)", file_replace_acl_doc, "Official logo, owner upload"); err != nil {
			t.Fatalf("seed page: %v", err)
		}
		if _, err := db.Exec("insert into acl (title, type, data) values (?, 'decu', 'owner')", file_replace_acl_doc); err != nil {
			t.Fatalf("seed acl: %v", err)
		}
	}

	stored_path := filepath.Join(image_dir, tool.File_name_to_dir("Logo", "png"))
	if err := os.MkdirAll(image_dir, 0o755); err != nil {
		t.Fatalf("mkdir images: %v", err)
	}
	if err := os.WriteFile(stored_path, []byte("ORIGINAL-OWNER-BYTES"), 0o644); err != nil {
		t.Fatalf("write stored file: %v", err)
	}

	return stored_path
}

func File_replace_acl_history_count(t *testing.T, db *sql.DB) int {
	t.Helper()

	count := 0
	if err := db.QueryRow("select count(*) from history where title = ?", file_replace_acl_doc).Scan(&count); err != nil {
		t.Fatalf("count history: %v", err)
	}

	return count
}

func File_replace_acl_upload(t *testing.T, ip string, data []byte, replace bool) map[string]any {
	t.Helper()

	result := route.Api_file_upload_post_reader(
		tool.Config{IP: ip},
		"Logo",
		bytes.NewReader(data),
		"png",
		"direct_input",
		"",
		"",
		false,
		false,
		replace,
	)

	return result
}

// Test_file_replace_requires_page_edit_permission locks the fix for the upload
// overwrite path that replaced page files without the page edit permission and
// without writing any history.
func Test_file_replace_requires_page_edit_permission(t *testing.T) {
	db, image_dir := Setup_file_replace_acl_db(t)
	defer tool.DB_close(db)

	stored_path := File_replace_acl_seed_page(t, db, image_dir, true)
	attacker_bytes := []byte("ATTACKER-REPLACED-BYTES")

	// 1. 익명 사용자는 페이지 편집 권한이 없으므로 교체할 수 없다.
	result := File_replace_acl_upload(t, "1.2.3.4", attacker_bytes, true)
	if response, _ := result["response"].(string); response != "require auth" {
		t.Fatalf("anonymous replace response = %v, want require auth", result)
	}
	if stored, _ := os.ReadFile(stored_path); !bytes.Equal(stored, []byte("ORIGINAL-OWNER-BYTES")) {
		t.Fatalf("anonymous replace changed stored bytes: %q", stored)
	}
	if got := File_replace_acl_history_count(t, db); got != 0 {
		t.Fatalf("history rows after blocked replace = %d, want 0", got)
	}

	// 2. replace를 쓰지 않은 기존 동작은 그대로다.
	result = File_replace_acl_upload(t, "1.2.3.4", attacker_bytes, false)
	if data, _ := result["data"].(string); data != "already exist" {
		t.Fatalf("replace=false response = %v, want already exist", result)
	}

	// 3. 관리자는 교체할 수 있고, 교체 기록이 남는다.
	result = File_replace_acl_upload(t, "owner_ip", attacker_bytes, true)
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("owner replace response = %v, want ok", result)
	}
	if stored, _ := os.ReadFile(stored_path); !bytes.Equal(stored, attacker_bytes) {
		t.Fatalf("owner replace did not change stored bytes: %q", stored)
	}
	if got := File_replace_acl_history_count(t, db); got != 1 {
		t.Fatalf("history rows after owner replace = %d, want 1", got)
	}

	history_data := ""
	if err := db.QueryRow("select data from history where title = ? order by id + 0 desc limit 1", file_replace_acl_doc).Scan(&history_data); err != nil {
		t.Fatalf("read history data: %v", err)
	}
	if history_data != "Official logo, owner upload" {
		t.Fatalf("history data = %q, want the page text", history_data)
	}
}

// Test_file_replace_allows_page_editor keeps the overwrite option usable for
// requesters that may edit the file page.
func Test_file_replace_allows_page_editor(t *testing.T) {
	db, image_dir := Setup_file_replace_acl_db(t)
	defer tool.DB_close(db)

	stored_path := File_replace_acl_seed_page(t, db, image_dir, true)

	// 페이지 편집 ACL을 두지 않으면 일반 사용자도 편집 권한 범위에서 교체할 수 있다.
	if _, err := db.Exec("delete from acl where title = ? and type = 'decu'", file_replace_acl_doc); err != nil {
		t.Fatalf("delete acl: %v", err)
	}

	new_bytes := []byte("USER-REPLACED-BYTES")
	result := File_replace_acl_upload(t, "user_ip", new_bytes, true)
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("editor replace response = %v, want ok", result)
	}
	if stored, _ := os.ReadFile(stored_path); !bytes.Equal(stored, new_bytes) {
		t.Fatalf("editor replace did not change stored bytes: %q", stored)
	}
	if got := File_replace_acl_history_count(t, db); got != 1 {
		t.Fatalf("history rows after editor replace = %d, want 1", got)
	}
}

// Test_file_replace_orphan_file_needs_delete_permission covers a stored file
// whose page is gone: replacing it destroys untracked bytes, so it needs the
// file delete permission.
func Test_file_replace_orphan_file_needs_delete_permission(t *testing.T) {
	db, image_dir := Setup_file_replace_acl_db(t)
	defer tool.DB_close(db)

	stored_path := File_replace_acl_seed_page(t, db, image_dir, false)
	attacker_bytes := []byte("ATTACKER-REPLACED-BYTES")

	result := File_replace_acl_upload(t, "1.2.3.4", attacker_bytes, true)
	if response, _ := result["response"].(string); response != "require auth" {
		t.Fatalf("anonymous orphan replace response = %v, want require auth", result)
	}
	if stored, _ := os.ReadFile(stored_path); !bytes.Equal(stored, []byte("ORIGINAL-OWNER-BYTES")) {
		t.Fatalf("anonymous orphan replace changed stored bytes: %q", stored)
	}

	result = File_replace_acl_upload(t, "owner_ip", attacker_bytes, true)
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("owner orphan replace response = %v, want ok", result)
	}
	if stored, _ := os.ReadFile(stored_path); !bytes.Equal(stored, attacker_bytes) {
		t.Fatalf("owner orphan replace did not change stored bytes: %q", stored)
	}
}
