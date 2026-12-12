package test

import (
	"testing"

	"opennamu/route/tool"
)

func Test_init_dedupe_duplicate_rows(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into other (name, data, coverage) values ('dup_key', 'old', '')"); err != nil {
		t.Fatalf("seed other: %v", err)
	}
	if _, err := db.Exec("insert into other (name, data, coverage) values ('dup_key', 'new', '')"); err != nil {
		t.Fatalf("seed other: %v", err)
	}
	if _, err := db.Exec("insert into user_set (name, id, data) values ('dup_set', 'user_a', 'old')"); err != nil {
		t.Fatalf("seed user_set: %v", err)
	}
	if _, err := db.Exec("insert into user_set (name, id, data) values ('dup_set', 'user_a', 'new')"); err != nil {
		t.Fatalf("seed user_set: %v", err)
	}
	if _, err := db.Exec("insert into other (name, data, coverage) values ('unique_key', 'keep', '')"); err != nil {
		t.Fatalf("seed unique: %v", err)
	}

	tool.Init_dedupe_duplicate_rows(db)

	count := 0
	tool.QueryRow_DB(db, "select count(*) from other where name = 'dup_key'", []any{&count})
	if count != 1 {
		t.Fatalf("other duplicates = %d, want 1", count)
	}
	value := ""
	tool.QueryRow_DB(db, "select data from other where name = 'dup_key'", []any{&value})
	if value != "new" {
		t.Fatalf("kept value = %q, want new", value)
	}
	tool.QueryRow_DB(db, "select count(*) from user_set where name = 'dup_set' and id = 'user_a'", []any{&count})
	if count != 1 {
		t.Fatalf("user_set duplicates = %d, want 1", count)
	}
	tool.QueryRow_DB(db, "select count(*) from other where name = 'unique_key'", []any{&count})
	if count != 1 {
		t.Fatalf("unique row removed")
	}
	// 두 번째 실행은 marker 로 건너뛴다.
	tool.Init_dedupe_duplicate_rows(db)
}
