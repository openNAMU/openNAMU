package test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Setup_convert_db creates an empty database for the emergency conversion test.
func Setup_convert_db(t *testing.T, db_set map[string]string) {
	t.Helper()

	db, err := tool.DB_open_set_init(db_set)
	if err != nil {
		t.Fatalf("open %v: %v", db_set, err)
	}
	defer db.Close()

	if err := tool.DB_make(db, db_set); err != nil {
		t.Fatalf("make schema %v: %v", db_set, err)
	}
}

// Seed_convert_db fills a source database with a few rows in several tables.
func Seed_convert_db(t *testing.T, db_set map[string]string) {
	t.Helper()

	db, err := tool.DB_open_set(db_set)
	if err != nil {
		t.Fatalf("open %v: %v", db_set, err)
	}
	defer db.Close()

	queries := []struct {
		query  string
		values []any
	}{
		{"insert into data (title, data, type) values (?, ?, ?)", []any{"문서", "= 제목 =\n본문 [[링크]]", ""}},
		{"insert into data (title, data, type) values (?, ?, ?)", []any{"틀:상자", "{{{#!html <b>x</b>}}}", ""}},
		{"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			[]any{"1", "문서", "= 제목 =\n본문 [[링크]]", "2026-01-01 00:00:00", "1.2.3.4", "save", "10", "", ""}},
		{"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			[]any{"2", "문서", "= 제목 =\n본문", "2026-01-02 00:00:00", "5.6.7.8", "save", "8", "", ""}},
		{"insert into other (name, data, coverage) values (?, ?, ?)", []any{"ver", "20260903", ""}},
		{"insert into other (name, data, coverage) values (?, ?, ?)", []any{"skin", "default", ""}},
		{"insert into acl (title, data, type) values (?, ?, ?)", []any{"문서", "admin", ""}},
		{"insert into rc (id, title, date, type) values (?, ?, ?, ?)", []any{"1", "문서", "2026-01-02 00:00:00", "edit"}},
		{"insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)", []any{"bbs", "1", "1", "댓글 내용"}},
		{"insert into back (title, link, type, data) values (?, ?, ?, ?)", []any{"문서", "링크", "link", ""}},
	}
	for _, item := range queries {
		if _, err := db.Exec(item.query, item.values...); err != nil {
			t.Fatalf("seed %q: %v", item.query, err)
		}
	}
}

// Convert_db_rows reads every table as sorted row strings so two databases can
// be compared without relying on row order.
func Convert_db_rows(t *testing.T, db_set map[string]string) map[string][]string {
	t.Helper()

	db, err := tool.DB_open_set(db_set)
	if err != nil {
		t.Fatalf("open %v: %v", db_set, err)
	}
	defer db.Close()

	result := map[string][]string{}
	for table_name, columns := range tool.DB_table_list() {
		// 방언 계층을 거쳐 예약어 컬럼(end 등)과 플레이스홀더를 변환한다.
		rows, err := db.Query(tool.DB_change_for(db_set["db_type"], "select "+strings.Join(columns, ", ")+" from "+table_name))
		if err != nil {
			t.Fatalf("select %q: %v", table_name, err)
		}

		table_rows := []string{}
		for rows.Next() {
			values := make([]any, len(columns))
			targets := make([]any, len(columns))
			for index := range values {
				targets[index] = &values[index]
			}
			if err := rows.Scan(targets...); err != nil {
				rows.Close()
				t.Fatalf("scan %q: %v", table_name, err)
			}

			parts := make([]string, len(values))
			for index, value := range values {
				switch typed := value.(type) {
				case []byte:
					parts[index] = string(typed)
				case nil:
					parts[index] = "<nil>"
				default:
					parts[index] = strings.ReplaceAll(strings.TrimSpace(toString(typed)), "\r", "")
				}
			}
			table_rows = append(table_rows, strings.Join(parts, "\x1f"))
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatalf("rows %q: %v", table_name, err)
		}

		sort.Strings(table_rows)
		result[table_name] = table_rows
	}

	return result
}

func toString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []byte:
		return string(typed)
	}

	return ""
}

func Compare_convert_db(t *testing.T, want map[string][]string, got map[string][]string) {
	t.Helper()

	for table_name, want_rows := range want {
		got_rows, exists := got[table_name]
		if !exists {
			t.Fatalf("table %q missing", table_name)
		}
		if len(want_rows) != len(got_rows) {
			t.Fatalf("table %q rows = %d, want %d", table_name, len(got_rows), len(want_rows))
		}
		for index := range want_rows {
			if want_rows[index] != got_rows[index] {
				t.Fatalf("table %q row %d = %q, want %q", table_name, index, got_rows[index], want_rows[index])
			}
		}
	}
}

func Test_emergency_db_convert_sqlite(t *testing.T) {
	dir := t.TempDir()
	source_set := map[string]string{"db_type": "sqlite", "db_name": filepath.Join(dir, "source")}
	target_set := map[string]string{"db_type": "sqlite", "db_name": filepath.Join(dir, "target")}

	Setup_convert_db(t, source_set)
	Seed_convert_db(t, source_set)

	if err := route.Emergency_db_convert_copy(source_set, target_set); err != nil {
		t.Fatalf("convert: %v", err)
	}
	Compare_convert_db(t, Convert_db_rows(t, source_set), Convert_db_rows(t, target_set))

	// Running the conversion again replaces the target rows instead of
	// appending duplicates.
	if err := route.Emergency_db_convert_copy(source_set, target_set); err != nil {
		t.Fatalf("second convert: %v", err)
	}
	Compare_convert_db(t, Convert_db_rows(t, source_set), Convert_db_rows(t, target_set))
}

// Test_emergency_db_convert_turso runs the SQLite -> Turso -> SQLite round
// trip using the embedded libsql (tursogo) driver.
func Test_emergency_db_convert_turso(t *testing.T) {
	if !tool.Turso_platform_supported() {
		t.Skip("turso is not supported on this platform")
	}

	dir := t.TempDir()
	source_set := map[string]string{"db_type": "sqlite", "db_name": filepath.Join(dir, "source")}
	turso_set := map[string]string{"db_type": "turso", "db_name": filepath.Join(dir, "turso")}
	back_set := map[string]string{"db_type": "sqlite", "db_name": filepath.Join(dir, "back")}

	Setup_convert_db(t, source_set)
	Seed_convert_db(t, source_set)

	if err := route.Emergency_db_convert_copy(source_set, turso_set); err != nil {
		t.Fatalf("sqlite to turso: %v", err)
	}
	Compare_convert_db(t, Convert_db_rows(t, source_set), Convert_db_rows(t, turso_set))

	if err := route.Emergency_db_convert_copy(turso_set, back_set); err != nil {
		t.Fatalf("turso to sqlite: %v", err)
	}
	Compare_convert_db(t, Convert_db_rows(t, source_set), Convert_db_rows(t, back_set))
}

// Test_emergency_db_convert_mysql runs the real SQLite -> MySQL -> SQLite
// round trip. It is skipped unless NAMU_TEST_MYSQL_PORT is set.
func Test_emergency_db_convert_mysql(t *testing.T) {
	port := os.Getenv("NAMU_TEST_MYSQL_PORT")
	if port == "" {
		t.Skip("set NAMU_TEST_MYSQL_PORT (and optionally host/user/password) to run")
	}

	mysql_set := map[string]string{
		"db_type":       "mysql",
		"db_name":       "opennamu_test_convert",
		"db_mysql_host": tool.Choose(os.Getenv("NAMU_TEST_MYSQL_HOST"), "127.0.0.1"),
		"db_mysql_port": port,
		"db_mysql_user": tool.Choose(os.Getenv("NAMU_TEST_MYSQL_USER"), "root"),
		"db_mysql_pw":   os.Getenv("NAMU_TEST_MYSQL_PASSWORD"),
	}

	source_dir := t.TempDir()
	source_set := map[string]string{"db_type": "sqlite", "db_name": filepath.Join(source_dir, "source")}
	back_set := map[string]string{"db_type": "sqlite", "db_name": filepath.Join(source_dir, "back")}

	Setup_convert_db(t, source_set)
	Seed_convert_db(t, source_set)

	if err := route.Emergency_db_convert_copy(source_set, mysql_set); err != nil {
		t.Fatalf("sqlite to mysql: %v", err)
	}
	Compare_convert_db(t, Convert_db_rows(t, source_set), Convert_db_rows(t, mysql_set))

	if err := route.Emergency_db_convert_copy(mysql_set, back_set); err != nil {
		t.Fatalf("mysql to sqlite: %v", err)
	}
	Compare_convert_db(t, Convert_db_rows(t, source_set), Convert_db_rows(t, back_set))

	drop_db, err := tool.DB_open_set_init(mysql_set)
	if err != nil {
		t.Fatalf("drop open: %v", err)
	}
	defer drop_db.Close()
	if _, err := drop_db.Exec("drop database if exists " + mysql_set["db_name"]); err != nil {
		t.Fatalf("drop database: %v", err)
	}
}

// Test_emergency_db_convert_postgres runs SQLite -> PostgreSQL -> SQLite.
// Set NAMU_TEST_POSTGRES_PORT (and optionally host/user/password) to run it.
func Test_emergency_db_convert_postgres(t *testing.T) {
	port := os.Getenv("NAMU_TEST_POSTGRES_PORT")
	if port == "" {
		t.Skip("set NAMU_TEST_POSTGRES_PORT (and optionally host/user/password) to run")
	}

	postgres_set := map[string]string{
		"db_type":       "postgres",
		"db_name":       "opennamu_test_convert",
		"db_pg_host":    tool.Choose(os.Getenv("NAMU_TEST_POSTGRES_HOST"), "127.0.0.1"),
		"db_pg_port":    port,
		"db_pg_user":    tool.Choose(os.Getenv("NAMU_TEST_POSTGRES_USER"), "postgres"),
		"db_pg_pw":      os.Getenv("NAMU_TEST_POSTGRES_PASSWORD"),
		"db_pg_sslmode": "disable",
	}

	source_dir := t.TempDir()
	source_set := map[string]string{"db_type": "sqlite", "db_name": filepath.Join(source_dir, "source")}
	back_set := map[string]string{"db_type": "sqlite", "db_name": filepath.Join(source_dir, "back")}

	Setup_convert_db(t, source_set)
	Seed_convert_db(t, source_set)

	if err := route.Emergency_db_convert_copy(source_set, postgres_set); err != nil {
		t.Fatalf("sqlite to postgres: %v", err)
	}
	Compare_convert_db(t, Convert_db_rows(t, source_set), Convert_db_rows(t, postgres_set))

	if err := route.Emergency_db_convert_copy(postgres_set, back_set); err != nil {
		t.Fatalf("postgres to sqlite: %v", err)
	}
	Compare_convert_db(t, Convert_db_rows(t, source_set), Convert_db_rows(t, back_set))

	drop_db, err := tool.DB_open_set_init(postgres_set)
	if err != nil {
		t.Fatalf("drop open: %v", err)
	}
	defer drop_db.Close()
	if _, err := drop_db.Exec("drop database if exists " + postgres_set["db_name"]); err != nil {
		t.Fatalf("drop database: %v", err)
	}
}
