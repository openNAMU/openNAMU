package test

import (
	"database/sql"
	"os"
	"testing"

	"opennamu/route/tool"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Test_postgres_dialect_queries runs the dialect rewrites against a real
// PostgreSQL server. It is skipped unless POSTGRES_AUDIT_URL is set, e.g.
//
//	POSTGRES_AUDIT_URL="postgres://user:pw@127.0.0.1:5432/postgres?sslmode=disable"
//
// The test creates and drops its own schema, so it never touches wiki data.
func Test_postgres_dialect_queries(t *testing.T) {
	dsn := os.Getenv("POSTGRES_AUDIT_URL")
	if dsn == "" {
		t.Skip("POSTGRES_AUDIT_URL is not set")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}

	exec := func(query string, values ...any) {
		t.Helper()
		if _, err := db.Exec(tool.DB_change_for("postgres", query), values...); err != nil {
			t.Fatalf("query failed: %v\nquery: %s", err, tool.DB_change_for("postgres", query))
		}
	}
	query_value := func(query string, values ...any) string {
		t.Helper()
		value := ""
		if err := db.QueryRow(tool.DB_change_for("postgres", query), values...).Scan(&value); err != nil {
			t.Fatalf("query failed: %v\nquery: %s", err, tool.DB_change_for("postgres", query))
		}
		return value
	}

	defer db.Exec("drop schema if exists opennamu_audit cascade")
	if _, err := db.Exec("drop schema if exists opennamu_audit cascade"); err != nil {
		t.Fatalf("drop schema: %v", err)
	}
	if _, err := db.Exec("create schema opennamu_audit"); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	if _, err := db.Exec("set search_path to opennamu_audit"); err != nil {
		t.Fatalf("set search_path: %v", err)
	}

	exec(`create table data (title text default '', data text default '', type text default '')`)
	exec(`create table history (id text default '', title text default '', data text default '', ip text default '')`)
	exec(`create table rb (block text default '', end text default '', today text default '', band text default '', ongoing text default '')`)
	exec(`create table vote (name text default '', id text default '', type text default '', user text default '')`)
	exec(`create table bbs_set (set_name text default '', set_code text default '', set_id text default '', set_data text default '')`)
	exec(`create table other_test (name text default '', data text default '')`)
	exec(`insert into other_test (name, data) values (?, ?)`, "ver", "20261208")

	// 예약어 컬럼(end, user)과 이중 따옴표 리터럴
	exec(`insert into rb (block, end, today, band, ongoing) values (?, ?, ?, ?, ?)`, "1.2.3.4", "2026-01-01", "2026-01-01", "", "1")
	if got := query_value(`select block from rb where end = ? and ongoing = ?`, "2026-01-01", "1"); got != "1.2.3.4" {
		t.Fatalf("reserved column lookup = %q", got)
	}
	exec(`insert into vote (name, id, type, user) values (?, ?, ?, '')`, "t", "1", "open")
	if got := query_value(`select name from vote where user = ? and type = ?`, "", "open"); got != "t" {
		t.Fatalf("user column lookup = %q", got)
	}
	// MySQL/SQLite식 이중 따옴표 리터럴이 PostgreSQL에서 문자열로 해석되는지 확인한다.
	if got := query_value(`select data from other_test where name = "ver"`); got != "20261208" {
		t.Fatalf("double quoted literal = %q", got)
	}

	// text + 0 정렬/비교와 limit 두 형태
	exec(`insert into history (id, title, data, ip) values (?, ?, ?, ?)`, "10", "A", "x", "ip")
	exec(`insert into history (id, title, data, ip) values (?, ?, ?, ?)`, "9", "B", "y", "ip")
	if got := query_value(`select title from history order by id + 0 desc limit ?, ?`, 0, 1); got != "A" {
		t.Fatalf("numeric order with limit offset/count = %q", got)
	}
	if got := query_value(`select title from history order by id + 0 desc limit ?, 50`, 0); got != "A" {
		t.Fatalf("numeric order with limit offset constant = %q", got)
	}
	if got := query_value(`select title from history where id + 0 > ? + 0 order by id + 0 asc limit 1`, "9"); got != "A" {
		t.Fatalf("numeric compare = %q", got)
	}

	// 대소문자 무시 검색과 CASE ... END
	exec(`insert into data (title, data, type) values (?, ?, '')`, "Hello", "본문")
	if got := query_value(`select title from data where data collate nocase like ? escape '!'`, "본%"); got != "Hello" {
		t.Fatalf("case insensitive like = %q", got)
	}
	if got := query_value(`select case when title = ? then 'O' else '' end from data where title = ?`, "Hello", "Hello"); got != "O" {
		t.Fatalf("case expression = %q", got)
	}

	// char(1) 잠금 갱신
	exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', ?, ?)`, "bbs_name", "1", "board")
	exec(`update bbs_set set set_data = set_data || char(1) where set_name = ? and set_id = ?`, "bbs_name", "1")
	if got := query_value(`select set_data from bbs_set where set_id = ?`, "1"); got != "board\x01" {
		t.Fatalf("char lock update = %q", got)
	}

	// 조회수 증가 (TEXT + 숫자)
	exec(`create table data_set (doc_name text default '', set_name text default '', set_data text default '')`)
	exec(`insert into data_set (doc_name, set_name, set_data) values (?, ?, ?)`, "doc", "view_count", "1")
	exec(`update data_set set set_data = set_data + 1 where doc_name = ? and set_name = ?`, "doc", "view_count")
	if got := query_value(`select set_data from data_set where doc_name = ?`, "doc"); got != "2" {
		t.Fatalf("text increment = %q", got)
	}
}
