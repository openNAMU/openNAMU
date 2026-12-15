package test

import (
	"database/sql"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_api_edit_delete_multiple_post_preserves_original_name(t *testing.T) {
	for _, backend := range []string{"sqlite", "turso", "mysql"} {
		backend := backend
		t.Run(backend, func(t *testing.T) {
			db := Setup_delete_db(t, backend)
			defer tool.DB_close(db)

			exec := func(q string, args ...any) {
				if _, err := db.Exec(q, args...); err != nil {
					t.Fatalf("seed %v: %v", q, err)
				}
			}

			exec("insert into data (title, data) values ('DocA','DocA body')")
			exec("insert into data (title, data) values (' DocA','DocA leading body')")
			exec("insert into data (title, data) values ('Bar','Bar body')")
			exec("insert into data (title, data) values (' Bar','Bar leading body')")

			config := tool.Config{IP: "admin_ip"}

			content := " DocA\n\n   \n Bar"
			if api_err := route.Api_edit_delete_multiple_post(config, content, "ok", "yes"); api_err != nil {
				t.Fatalf("multiple delete error %v, want ok", api_err)
			}

			if Doc_exists(db, " DocA", t) {
				t.Errorf("' DocA' should be deleted but still exists")
			}
			if !Doc_exists(db, "DocA", t) {
				t.Errorf("'DocA' was deleted by mistake; only ' DocA' (leading space) was requested (TrimSpace bug)")
			}
			if Doc_exists(db, " Bar", t) {
				t.Errorf("' Bar' should be deleted but still exists")
			}
			if !Doc_exists(db, "Bar", t) {
				t.Errorf("'Bar' was deleted by mistake; only ' Bar' (leading space) was requested (TrimSpace bug)")
			}
		})
	}
}

func Setup_delete_db(t *testing.T, backend string) *sql.DB {
	t.Helper()
	switch backend {
	case "sqlite":
		db := Audit_setup(t, "sqlite")
		Audit_seed_auth(db, t)
		return db
	case "turso":
		if !tool.Turso_platform_supported() {
			t.Skip("turso unsupported platform")
		}
		db := Audit_setup(t, "turso")
		Audit_seed_auth(db, t)
		return db
	case "mysql":

		db, _ := Mysql_audit_setup(t)
		return db
	default:
		t.Fatalf("unknown backend: %q", backend)
		return nil
	}
}

func Doc_exists(db *sql.DB, title string, t *testing.T) bool {
	var c int
	if err := db.QueryRow("select count(*) from data where title = ?", title).Scan(&c); err != nil {
		t.Fatalf("doc_exists %q: %v", title, err)
	}
	return c > 0
}
