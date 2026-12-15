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

type histRev struct {
	id   string
	data string
	hide string
}

func Setup_history_tool_db(t *testing.T) *sql.DB {
	t.Helper()
	db_dir := filepath.Join(t.TempDir(), "db")
	os.MkdirAll(db_dir, 0755)
	os.Setenv("NAMU_DB", db_dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")

	tool.DB_init()
	db := tool.DB_connect()

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	exec("insert into alist (name, acl) values ('regular_group','view')")
	exec("insert into alist (name, acl) values ('regular_group','history_view')")

	exec("insert into alist (name, acl) values ('trusted_group','admin')")
	exec("insert into user_set (id, name, data) values ('regular_user','acl','regular_group')")
	exec("insert into user_set (id, name, data) values ('trusted_user','acl','trusted_group')")

	return db
}

func Seed_revisions(db *sql.DB, t *testing.T, doc string, revs []histRev) {
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	exec("insert into data (title, data) values (?, '')", doc)
	for i, r := range revs {
		date := fmt.Sprintf("2026-01-%02d 00:00:00", i+1)
		exec(`insert into history (id, title, data, date, ip, send, leng, hide, type)
			values (?,?,?,?,?,?,?,?,?)`, r.id, doc, r.data, date, "test_ip", "edit", "+1", r.hide, "")
	}
}

func View_tool(db *sql.DB, user, doc, rev string) string {
	session := &emptySession{}
	return route.View_history_tool(tool.Config{IP: user, Session: session}, doc, rev)
}

func Want_prev(t *testing.T, out string, previous, revision, doc string) {
	diff := "/diff/" + previous + "/" + revision + "/" + doc + "\""
	if !strings.Contains(out, diff) {
		t.Fatalf("want diff link %q, got: %q", diff, out[:500])
	}
	revert := "/revert/" + previous + "/" + doc + "\""
	if !strings.Contains(out, revert) {
		t.Fatalf("want revert link %q, got: %q", revert, out[:500])
	}
}

func Want_no_prev(t *testing.T, out string, doc string) {
	if strings.Contains(out, "/diff/") {
		t.Fatalf("want no previous/diff links for %s, got: %q", doc, out[:500])
	}

	if strings.Contains(out, "/revert/0/") {
		t.Fatalf("found /revert/0/ for %s (revision 1 has no previous)", doc)
	}
}

func Test_view_history_tool_previous_revision(t *testing.T) {
	db := Setup_history_tool_db(t)
	defer tool.DB_close(db)

	Seed_revisions(db, t, "PrevDoc", []histRev{
		{"1", "a", ""},
		{"2", "b", ""},
		{"3", "c", ""},
	})
	out := View_tool(db, "regular_user", "PrevDoc", "3")
	Want_prev(t, out, "2", "3", "PrevDoc")

	Seed_revisions(db, t, "GapDoc", []histRev{
		{"1", "a", ""},
		{"3", "c", ""},
	})
	out = View_tool(db, "regular_user", "GapDoc", "3")
	Want_prev(t, out, "1", "3", "GapDoc")

	Seed_revisions(db, t, "FirstDoc", []histRev{
		{"1", "a", ""},
	})
	out = View_tool(db, "regular_user", "FirstDoc", "1")
	Want_no_prev(t, out, "FirstDoc")

	Seed_revisions(db, t, "OnlyRev5", []histRev{
		{"5", "e", ""},
	})
	out = View_tool(db, "regular_user", "OnlyRev5", "5")
	Want_no_prev(t, out, "OnlyRev5")

	Seed_revisions(db, t, "HideDoc", []histRev{
		{"1", "a", "O"},
		{"3", "c", ""},
	})
	out = View_tool(db, "regular_user", "HideDoc", "3")
	Want_no_prev(t, out, "HideDoc")

	out = View_tool(db, "trusted_user", "HideDoc", "3")
	Want_prev(t, out, "1", "3", "HideDoc")

	Seed_revisions(db, t, "MixDoc", []histRev{
		{"1", "a", ""},
		{"2", "b", "O"},
		{"3", "c", ""},
	})
	out = View_tool(db, "regular_user", "MixDoc", "3")

	Want_prev(t, out, "1", "3", "MixDoc")
	out = View_tool(db, "trusted_user", "MixDoc", "3")

	Want_prev(t, out, "2", "3", "MixDoc")
}
