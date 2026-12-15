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

func File_replace_acl_upload(t *testing.T, ip string, data []byte, replace bool) (route.Api_file_upload_result, *tool.Api_error) {
	t.Helper()

	result, api_err := route.Api_file_upload_post_reader(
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

	return result, api_err
}

func Test_file_replace_requires_page_edit_permission(t *testing.T) {
	db, image_dir := Setup_file_replace_acl_db(t)
	defer tool.DB_close(db)

	stored_path := File_replace_acl_seed_page(t, db, image_dir, true)
	attacker_bytes := []byte("ATTACKER-REPLACED-BYTES")

	_, api_err := File_replace_acl_upload(t, "1.2.3.4", attacker_bytes, true)
	if api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("anonymous replace error = %v, want require auth", api_err)
	}
	if stored, _ := os.ReadFile(stored_path); !bytes.Equal(stored, []byte("ORIGINAL-OWNER-BYTES")) {
		t.Fatalf("anonymous replace changed stored bytes: %q", stored)
	}
	if got := File_replace_acl_history_count(t, db); got != 0 {
		t.Fatalf("history rows after blocked replace = %d, want 0", got)
	}

	_, api_err = File_replace_acl_upload(t, "1.2.3.4", attacker_bytes, false)
	if api_err == nil || api_err.Code != "already exist" {
		t.Fatalf("replace=false error = %v, want already exist", api_err)
	}

	_, api_err = File_replace_acl_upload(t, "owner_ip", attacker_bytes, true)
	if api_err != nil {
		t.Fatalf("owner replace error = %v, want ok", api_err)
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

func Test_file_replace_allows_page_editor(t *testing.T) {
	db, image_dir := Setup_file_replace_acl_db(t)
	defer tool.DB_close(db)

	stored_path := File_replace_acl_seed_page(t, db, image_dir, true)

	if _, err := db.Exec("delete from acl where title = ? and type = 'decu'", file_replace_acl_doc); err != nil {
		t.Fatalf("delete acl: %v", err)
	}

	new_bytes := []byte("USER-REPLACED-BYTES")
	_, api_err := File_replace_acl_upload(t, "user_ip", new_bytes, true)
	if api_err != nil {
		t.Fatalf("editor replace error = %v, want ok", api_err)
	}
	if stored, _ := os.ReadFile(stored_path); !bytes.Equal(stored, new_bytes) {
		t.Fatalf("editor replace did not change stored bytes: %q", stored)
	}
	if got := File_replace_acl_history_count(t, db); got != 1 {
		t.Fatalf("history rows after editor replace = %d, want 1", got)
	}
}

func Test_file_replace_orphan_file_needs_delete_permission(t *testing.T) {
	db, image_dir := Setup_file_replace_acl_db(t)
	defer tool.DB_close(db)

	stored_path := File_replace_acl_seed_page(t, db, image_dir, false)
	attacker_bytes := []byte("ATTACKER-REPLACED-BYTES")

	_, api_err := File_replace_acl_upload(t, "1.2.3.4", attacker_bytes, true)
	if api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("anonymous orphan replace error = %v, want require auth", api_err)
	}
	if stored, _ := os.ReadFile(stored_path); !bytes.Equal(stored, []byte("ORIGINAL-OWNER-BYTES")) {
		t.Fatalf("anonymous orphan replace changed stored bytes: %q", stored)
	}

	_, api_err = File_replace_acl_upload(t, "owner_ip", attacker_bytes, true)
	if api_err != nil {
		t.Fatalf("owner orphan replace error = %v, want ok", api_err)
	}
	if stored, _ := os.ReadFile(stored_path); !bytes.Equal(stored, attacker_bytes) {
		t.Fatalf("owner orphan replace did not change stored bytes: %q", stored)
	}
}
