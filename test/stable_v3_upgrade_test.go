package test

import (
	"crypto/sha3"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"opennamu/route/tool"
)

func Create_old_stable_v3_db(t *testing.T) string {
	t.Helper()

	db_dir := t.TempDir()
	db_name := filepath.Join(db_dir, "stable_v3")
	db_path := db_name + ".db"
	db, err := sql.Open("sqlite", db_path)
	if err != nil {
		t.Fatalf("open old db: %v", err)
	}
	defer db.Close()

	table_columns := map[string][]string{
		"data_set":    {"doc_name", "doc_rev", "set_name", "set_data"},
		"data":        {"title", "data", "type"},
		"history":     {"id", "title", "data", "date", "ip", "send", "leng", "hide", "type"},
		"rc":          {"id", "title", "date", "type"},
		"acl":         {"title", "data", "type"},
		"back":        {"title", "link", "type", "data"},
		"topic_set":   {"thread_code", "set_name", "set_id", "set_data"},
		"rd":          {"title", "sub", "code", "date", "band", "stop", "agree", "acl"},
		"topic":       {"id", "data", "date", "ip", "block", "top", "code"},
		"rb":          {"block", "end", "today", "blocker", "why", "band", "login", "ongoing"},
		"other":       {"name", "data", "coverage"},
		"html_filter": {"html", "kind", "plus", "plus_t"},
		"vote":        {"name", "id", "subject", "data", "user", "type", "acl"},
		"alist":       {"name", "acl"},
		"re_admin":    {"who", "what", "time"},
		"ua_d":        {"name", "ip", "ua", "today", "sub"},
		"user_set":    {"name", "id", "data"},
		"user_notice": {"id", "name", "data", "date", "readme"},
		"bbs_set":     {"set_name", "set_code", "set_id", "set_data"},
		"bbs_data":    {"set_name", "set_code", "set_id", "set_data"},
	}
	for table_name, columns := range table_columns {
		query := "create table " + table_name + " ("
		for index, column_name := range columns {
			if index > 0 {
				query += ", "
			}
			query += column_name + " text default ''"
		}
		query += ")"
		if _, err := db.Exec(query); err != nil {
			t.Fatalf("create old table %s: %v", table_name, err)
		}
	}

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed old db %q: %v", query, err)
		}
	}

	exec("insert into other (name, data, coverage) values ('ver', '20250501', '')")
	exec("insert into other (name, data, coverage) values ('key', 'legacy_key', '')")
	exec("insert into other (name, data, coverage) values ('salt_key', 'salt', '')")
	exec("insert into other (name, data, coverage) values ('count_all_title', '1', '')")
	exec("insert into other (name, data, coverage) values ('update', 'stable', '')")
	exec("insert into other (name, data, coverage) values ('legacy_custom', 'preserve me', '')")

	exec("insert into html_filter (html, kind, plus, plus_t) values ('naver.com', 'email', '', '')")
	exec("insert into html_filter (html, kind, plus, plus_t) values ('jpg', 'extension', '', '')")

	exec("insert into alist (name, acl) values ('owner', 'owner')")
	exec("insert into alist (name, acl) values ('user', 'user')")
	exec("insert into alist (name, acl) values ('ip', 'ip')")
	exec("insert into alist (name, acl) values ('ban', 'view')")
	exec("insert into alist (name, acl) values ('legacy_discuss', 'discuss')")
	exec("insert into alist (name, acl) values ('legacy_toron', 'toron')")
	exec("insert into alist (name, acl) values ('legacy_thread', 'thread_manage')")
	exec("insert into alist (name, acl) values ('legacy_ban', 'ban_manage')")

	exec("insert into user_set (name, id, data) values ('acl', 'LegacyUser', 'legacy_discuss')")
	exec("insert into user_set (name, id, data) values ('email', 'LegacyUser', 'legacy@example.com')")
	password_hash := sha3.Sum256([]byte("legacy-password"))
	exec("insert into user_set (name, id, data) values ('pw', 'LegacyUser', ?)", hex.EncodeToString(password_hash[:]))

	exec("insert into data (title, data, type) values ('LegacyDoc', '<p>legacy content</p>', '')")
	exec("insert into history (id, title, data, date, ip, send, leng, hide, type) values ('1', 'LegacyDoc', 'legacy revision', '2025-05-01 00:00:00', '127.0.0.1', 'edit', '+1', '', '')")
	exec("insert into data_set (doc_name, doc_rev, set_name, set_data) values ('LegacyDoc', '', 'last_edit', '2025-05-01 00:00:00')")

	exec("insert into acl (title, data, type) values ('LegacyAdminDoc', 'admin', 'view')")
	exec("insert into acl (title, data, type) values ('LegacyEmailDoc', 'email', 'view')")
	exec("insert into acl (title, data, type) values ('LegacyTrustDoc', '50_edit', 'edit')")
	exec("insert into acl (title, data, type) values ('LegacyDeleteDoc', 'normal', 'dis')")
	exec("insert into acl (title, data, type) values ('user:LegacyUser', 'all', 'decu')")
	exec("insert into acl (title, data, type) values ('ModernDoc', 'owner', 'view')")

	exec("insert into bbs_set (set_name, set_code, set_id, set_data) values ('bbs_name', '', '1', 'legacy_board')")
	exec("insert into bbs_set (set_name, set_code, set_id, set_data) values ('bbs_type', '', '1', 'thread')")
	exec("insert into bbs_set (set_name, set_code, set_id, set_data) values ('bbs_view_acl', '', '1', 'user')")
	exec("insert into bbs_set (set_name, set_code, set_id, set_data) values ('bbs_edit_acl_all', '', '1', 'admin')")
	exec("insert into bbs_data (set_name, set_code, set_id, set_data) values ('title', '1-1', '1', 'legacy post')")

	exec("insert into rb (block, end, today, blocker, why, band, login, ongoing) values ('10.0.0.5', '2099-01-01 00:00:00', '2025-05-01', 'admin', 'legacy reason', 'private', 'L', '1')")

	return db_name
}

func Test_stable_v3_db_direct_upgrade(t *testing.T) {
	version_data, err := os.ReadFile(filepath.Join("..", "version.json"))
	if err != nil {
		t.Fatalf("read version.json: %v", err)
	}
	t.Chdir(t.TempDir())
	tool.Set_builtin_version_data(version_data)

	if !tool.Update_version_source_supported("20250501") {
		t.Fatalf("v3.6.0-v20 DB version 20250501 must be supported")
	}

	db_name := Create_old_stable_v3_db(t)
	t.Setenv("NAMU_DB", db_name)
	t.Setenv("NAMU_DB_TYPE", "sqlite")

	tool.Check_update_version()
	tool.DB_init()
	db := tool.DB_connect()
	defer tool.DB_close(db)

	tool.Update_init(db)
	tool.Always_init(db, tool.Get_last_version()["c_ver"])

	for _, table_name := range []string{"file_blob", "calendar", "external_host_check"} {
		count := 0
		if err := db.QueryRow("select count(*) from sqlite_master where type = 'table' and name = ?", table_name).Scan(&count); err != nil {
			t.Fatalf("check new table %s: %v", table_name, err)
		}
		if count != 1 {
			t.Fatalf("new table %s was not created", table_name)
		}
	}

	legacy_custom := ""
	if err := db.QueryRow("select data from other where name = 'legacy_custom'").Scan(&legacy_custom); err != nil || legacy_custom != "preserve me" {
		t.Fatalf("legacy setting = %q err %v", legacy_custom, err)
	}

	current_version := ""
	if err := db.QueryRow("select data from other where name = 'ver'").Scan(&current_version); err != nil {
		t.Fatalf("read updated version: %v", err)
	}
	if current_version != tool.Get_last_version()["c_ver"] {
		t.Fatalf("updated DB version = %q, want %q", current_version, tool.Get_last_version()["c_ver"])
	}

	update_branch := ""
	if err := db.QueryRow("select data from other where name = 'update'").Scan(&update_branch); err != nil || update_branch != "beta" {
		t.Fatalf("migrated update branch = %q err %v, want beta", update_branch, err)
	}

	if got := tool.Get_file_storage_type(db); got != "local" {
		t.Fatalf("existing legacy install file storage = %q, want local", got)
	}

	document_data := ""
	if err := db.QueryRow("select data from data where title = 'LegacyDoc'").Scan(&document_data); err != nil || document_data != "<p>legacy content</p>" {
		t.Fatalf("legacy document = %q err %v", document_data, err)
	}
	revision_data := ""
	if err := db.QueryRow("select data from history where title = 'LegacyDoc' and id = '1'").Scan(&revision_data); err != nil || revision_data != "legacy revision" {
		t.Fatalf("legacy revision = %q err %v", revision_data, err)
	}

	acl_expectations := map[string]string{
		"LegacyAdminDoc": "treat_as_admin",
		"LegacyEmailDoc": "email_verified",
		"LegacyTrustDoc": "trust_a",
	}
	for title, expected := range acl_expectations {
		acl_data := ""
		if err := db.QueryRow("select data from acl where title = ? and type = ?", title, map[string]string{
			"LegacyAdminDoc": "view",
			"LegacyEmailDoc": "view",
			"LegacyTrustDoc": "edit",
		}[title]).Scan(&acl_data); err != nil || acl_data != expected {
			t.Fatalf("acl %s = %q err %v, want %q", title, acl_data, err, expected)
		}
	}
	deleted_acl_count := 0
	if err := db.QueryRow("select count(*) from acl where title = 'LegacyDeleteDoc'").Scan(&deleted_acl_count); err != nil || deleted_acl_count != 0 {
		t.Fatalf("legacy dis acl count = %d err %v", deleted_acl_count, err)
	}
	user_decu := ""
	if err := db.QueryRow("select data from acl where title = 'user:LegacyUser' and type = 'decu'").Scan(&user_decu); err != nil || user_decu != "site_view" {
		t.Fatalf("legacy user decu = %q err %v", user_decu, err)
	}
	modern_acl := ""
	if err := db.QueryRow("select data from acl where title = 'ModernDoc' and type = 'view'").Scan(&modern_acl); err != nil || modern_acl != "owner" {
		t.Fatalf("modern acl = %q err %v", modern_acl, err)
	}

	alist_expectations := map[string]string{
		"legacy_discuss": "bbs_use",
		"legacy_toron":   "bbs",
		"legacy_thread":  "bbs_manage",
	}
	for group, expected := range alist_expectations {
		count := 0
		if err := db.QueryRow("select count(*) from alist where name = ? and acl = ?", group, expected).Scan(&count); err != nil || count != 1 {
			t.Fatalf("alist %s -> %s count = %d err %v", group, expected, count, err)
		}
	}
	legacy_ban_count := 0
	if err := db.QueryRow("select count(*) from alist where name = 'legacy_ban' and acl in ('edit_filter_manage', 'application_manage')").Scan(&legacy_ban_count); err != nil || legacy_ban_count != 2 {
		t.Fatalf("legacy ban group migrated permission count = %d err %v", legacy_ban_count, err)
	}

	legacy_bbs_acl := ""
	if err := db.QueryRow("select set_data from bbs_set where set_name = 'bbs_edit_acl_all' and set_id = '1'").Scan(&legacy_bbs_acl); err != nil || legacy_bbs_acl != "treat_as_admin" {
		t.Fatalf("legacy bbs acl = %q err %v", legacy_bbs_acl, err)
	}
	for _, board_id := range []string{"0", "-1", "-2"} {
		count := 0
		if err := db.QueryRow("select count(*) from bbs_set where set_id = ?", board_id).Scan(&count); err != nil || count == 0 {
			t.Fatalf("default board %s missing: count=%d err=%v", board_id, count, err)
		}
	}
	legacy_post := ""
	if err := db.QueryRow("select set_data from bbs_data where set_name = 'title' and set_id = '1' and set_code = '1-1'").Scan(&legacy_post); err != nil || legacy_post != "legacy post" {
		t.Fatalf("legacy bbs post = %q err %v", legacy_post, err)
	}

	ban_acl := ""
	if err := db.QueryRow("select data from user_set where id = '10.0.0.5' and name = 'acl'").Scan(&ban_acl); err != nil || ban_acl != "ban" {
		t.Fatalf("legacy ban acl = %q err %v", ban_acl, err)
	}
	ban_end := ""
	if err := db.QueryRow("select data from user_set where id = '10.0.0.5' and name = 'acl_end'").Scan(&ban_end); err != nil || ban_end != "2099-01-01 00:00:00" {
		t.Fatalf("legacy ban end = %q err %v", ban_end, err)
	}

	if !tool.Password_check(db, "LegacyUser", "legacy-password") {
		t.Fatalf("legacy password no longer matches")
	}
	if !tool.Check_permission(db, "bbs_use", "LegacyUser") {
		t.Fatalf("legacy user permission bbs_use missing after migration")
	}
}
