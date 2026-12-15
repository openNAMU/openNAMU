package test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Setup_external_backlink_db(t *testing.T) *sql.DB {
	t.Helper()

	db_dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(db_dir, 0755); err != nil {
		t.Fatalf("mkdir db dir: %v", err)
	}
	os.Setenv("NAMU_DB", db_dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")

	tool.DB_init()
	db := tool.DB_connect()

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	exec("insert into data (title, data) values ('Page','content Page')")
	exec("insert into data (title, data) values ('page','content page')")
	exec("insert into data (title, data) values ('A','content A')")
	exec("insert into data (title, data) values ('B','content B')")
	exec("insert into data (title, data) values ('C','content C')")
	exec("insert into data (title, data) values ('D','content D')")

	exec("insert into back (title, link, type, data) values ('Page','A','cat','')")
	exec("insert into back (title, link, type, data) values ('C','Page','cat','')")
	exec("insert into back (title, link, type, data) values ('page','B','cat','')")
	exec("insert into back (title, link, type, data) values ('D','page','cat','')")

	exec("insert into back (title, link, type, data) values ('example.com','Page','external','')")
	exec("insert into back (title, link, type, data) values ('page.example.com','page','external','')")

	return db
}

func Count_rows(db *sql.DB, t *testing.T, query string, args ...any) int {
	var c int
	if err := db.QueryRow(query, args...).Scan(&c); err != nil {
		t.Errorf("count query failed: %v", err)
	}
	return c
}

func Test_Move_document_protects_external(t *testing.T) {
	db := Setup_external_backlink_db(t)
	defer tool.DB_close(db)

	route.Move_document_normal_data(db, "Page", "Page2")

	if Count_rows(db, t, "select count(*) from back where title='Page2' and link='A' and type='cat'") != 1 {
		t.Fatalf("A's internal backlink to Page2 missing")
	}
	if Count_rows(db, t, "select count(*) from back where title='C' and link='Page2' and type='cat'") != 1 {
		t.Fatalf("Page's internal link to C should now be sourced from Page2")
	}
	if Count_rows(db, t, "select count(*) from back where title='example.com' and link='Page2' and type='external'") != 1 {
		t.Fatalf("Page's external link should be re-sourced from Page2 with URL title preserved")
	}

	var renamed int
	if err := db.QueryRow("select count(*) from data where "+tool.Exact_binary_eq("title"), "Page2").Scan(&renamed); err != nil || renamed != 1 {
		t.Fatalf("Page data row not renamed to Page2 (count=%d)", renamed)
	}

	if c := Count_rows(db, t, "select count(*) from back where title='page' and link='B' and type='cat'"); c != 1 {
		t.Fatalf("page's internal backlink from B corrupted (count=%d)", c)
	}
	if c := Count_rows(db, t, "select count(*) from back where title='D' and link='page' and type='cat'"); c != 1 {
		t.Fatalf("page's internal link to D corrupted (count=%d)", c)
	}
	if c := Count_rows(db, t, "select count(*) from back where title='page.example.com' and link='page' and type='external'"); c != 1 {
		t.Fatalf("page's external link corrupted (count=%d)", c)
	}

	if c := Count_rows(db, t, "select count(*) from back where title='Page' and type='cat'"); c != 0 {
		t.Fatalf("internal title 'Page' not renamed to 'Page2' (count=%d)", c)
	}
}

func Test_Move_document_rotate_protects_external(t *testing.T) {
	db := Setup_external_backlink_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	exec("insert into data (title, data) values ('tmp_rotate','content tmp')")

	route.Move_document_rotate(db, "tmp_rotate", "Page", "Page2")

	if Count_rows(db, t, "select count(*) from back where title='Page2' and link='A' and type='cat'") != 1 {
		t.Fatalf("A's internal backlink to Page2 missing after rotate")
	}
	if Count_rows(db, t, "select count(*) from back where title='example.com' and link='Page2' and type='external'") != 1 {
		t.Fatalf("Page's external not re-sourced to Page2 (URL title must remain)")
	}
	if Count_rows(db, t, "select count(*) from back where title='page' and link='B' and type='cat'") != 1 {
		t.Fatalf("page's internal backlink from B corrupted by rotate")
	}
	if Count_rows(db, t, "select count(*) from back where title='page.example.com' and link='page' and type='external'") != 1 {
		t.Fatalf("page's external corrupted by rotate")
	}
}

func Test_Move_document_merge_protects_external(t *testing.T) {
	db := Setup_external_backlink_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	exec("insert into data (title, data) values ('target','content target')")

	route.Move_document_merge(db, 0, "Page", "target", nil)

	if Count_rows(db, t, "select count(*) from back where title='page' and link='B' and type='cat'") != 1 {
		t.Fatalf("page's internal backlink from B deleted by merge of Page")
	}
	if Count_rows(db, t, "select count(*) from back where title='D' and link='page' and type='cat'") != 1 {
		t.Fatalf("page's internal link to D deleted by merge of Page")
	}
	if Count_rows(db, t, "select count(*) from back where title='page.example.com' and link='page' and type='external'") != 1 {
		t.Fatalf("page's external deleted by merge of Page")
	}

	if Count_rows(db, t, "select count(*) from back where title='example.com' and link='target' and type='external'") != 1 {
		t.Fatalf("Page's external should be re-sourced from target with URL title preserved")
	}
}

func Test_Xref_excludes_external(t *testing.T) {
	db := Setup_external_backlink_db(t)
	defer tool.DB_close(db)

	rows1, err := db.Query(
		"select distinct link, type from back where title = ? and not type = 'no' and not type = 'nothing' and not type = 'external' order by type asc, link asc",
		"Page",
	)
	if err != nil {
		t.Fatalf("xref query: %v", err)
	}
	n1 := 0
	var name, typ string
	for rows1.Next() {
		if err := rows1.Scan(&name, &typ); err != nil {
			rows1.Close()
			t.Fatalf("scan: %v", err)
		}
		n1++
		t.Logf("xref1: link=%s type=%s", name, typ)
		if typ == "external" {
			rows1.Close()
			t.Fatalf("external row leaked into do_type=1 xref: link=%s type=%s", name, typ)
		}
	}
	rows1.Close()
	if n1 != 1 {
		t.Fatalf("do_type=1 xref for Page should return exactly 1 internal row (A), got %d", n1)
	}

	rows2, err := db.Query(
		"select distinct title, type from back where link = ? and not type = 'no' and not type = 'nothing' and not type = 'external' order by type asc, title asc",
		"Page",
	)
	if err != nil {
		t.Fatalf("xref query: %v", err)
	}
	n2 := 0
	for rows2.Next() {
		if err := rows2.Scan(&name, &typ); err != nil {
			rows2.Close()
			t.Fatalf("scan: %v", err)
		}
		n2++
		t.Logf("xref2: title=%s type=%s", name, typ)
		if typ == "external" {
			rows2.Close()
			t.Fatalf("external row leaked into do_type=2 xref: title=%s type=%s", name, typ)
		}
	}
	rows2.Close()
	if n2 != 1 {
		t.Fatalf("do_type=2 xref for Page should return exactly 1 internal row (C), got %d", n2)
	}
}

func Test_Delete_preserves_other_document_external(t *testing.T) {
	db := Setup_external_backlink_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("delete: %v", err)
		}
	}
	exec("delete from back where link = 'Page' and type != 'external'")
	exec("delete from back where link = 'Page' and type = 'external'")

	if Count_rows(db, t, "select count(*) from back where title='page' and link='B' and type='cat'") != 1 {
		t.Fatalf("page's internal backlink from B deleted by Page's delete")
	}
	if Count_rows(db, t, "select count(*) from back where title='D' and link='page' and type='cat'") != 1 {
		t.Fatalf("page's internal link to D deleted by Page's delete")
	}
	if Count_rows(db, t, "select count(*) from back where title='page.example.com' and link='page' and type='external'") != 1 {
		t.Fatalf("page's external deleted by Page's delete")
	}

	if c := Count_rows(db, t, "select count(*) from back where title='example.com' and type='external'"); c != 0 {
		t.Fatalf("Page's external link should have been deleted (count=%d)", c)
	}
	if c := Count_rows(db, t, "select count(*) from back where title='C' and link='Page' and type='cat'"); c != 0 {
		t.Fatalf("Page's internal link to C should have been deleted (count=%d)", c)
	}
}
