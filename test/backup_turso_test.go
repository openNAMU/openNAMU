package test

import (
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"opennamu/route/tool"
)

// new_turso_test_db 는 Turso(MVCC) 드라이버로 최소 스키마의 테스트 DB를 만든다.
func new_turso_test_db(t *testing.T, db_path string) *sql.DB {
	t.Helper()

	db, err := sql.Open("turso", db_path)
	if err != nil {
		t.Fatalf("open turso test db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	exec := func(query string) {
		if _, err := db.Exec(query); err != nil {
			t.Fatalf("exec %s: %v", query, err)
		}
	}

	exec(`pragma journal_mode = mvcc`)
	exec(`create table if not exists vote (name, id, subject, data, user, type, acl)`)
	exec(`create table if not exists rb (block, end, today, blocker, why, band, ongoing, login)`)
	exec(`create table if not exists user_set (name, id, data)`)
	exec(`create table if not exists acl (title, data, type)`)
	exec(`create table if not exists alist (name, acl)`)
	exec(`create table if not exists data (title, data, type)`)
	exec(`create table if not exists data_set (doc_name, doc_rev, set_name, set_data)`)
	exec(`create table if not exists ua_d (name, ip, ua, today, sub)`)
	exec(`create table if not exists re_admin (who, what, time)`)
	exec(`create table if not exists other (name, data, coverage)`)

	return db
}

func turso_backup_files(t *testing.T, dir string) []string {
	t.Helper()

	pattern := regexp.MustCompile(`^turso_[0-9]{14}(_[0-9]+)?\.db$`)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	files := []string{}
	for _, entry := range entries {
		if pattern.MatchString(entry.Name()) {
			files = append(files, entry.Name())
		}
	}

	return files
}

func Test_Backup_run_turso_creates_restorable_backup(t *testing.T) {
	dir := t.TempDir()
	db_path := filepath.Join(dir, "turso.db")
	db := new_turso_test_db(t, db_path)

	set_test_setting(db, t, "back_up", "1")
	set_test_setting(db, t, "backup_count", "1")
	set_test_setting(db, t, "backup_where", db_path)

	marker := "turso backup marker — 日本語 — 🧪"
	if _, err := db.Exec(`insert into data (title, data, type) values (?, ?, 'd')`, "문서", marker); err != nil {
		t.Fatalf("insert document: %v", err)
	}

	if err := tool.Backup_run(db, db_path); err != nil {
		t.Fatalf("backup_run: %v", err)
	}

	backups := turso_backup_files(t, dir)
	if len(backups) != 1 {
		t.Fatalf("expected one backup file, got %v", backups)
	}

	backup_path := filepath.Join(dir, backups[0])
	for _, suffix := range []string{"-wal", "-shm", "-log"} {
		if _, err := os.Stat(backup_path + suffix); err == nil {
			t.Fatalf("backup companion file left behind: %s", filepath.Base(backup_path+suffix))
		}
	}

	// Turso 백업은 SQLite 파일이 아니므로 Turso 드라이버로 검증/조회한다.
	backup_db, err := sql.Open("turso", backup_path)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer backup_db.Close()

	status := ""
	if err := backup_db.QueryRow("pragma integrity_check").Scan(&status); err != nil {
		t.Fatalf("backup integrity check: %v", err)
	}
	if status != "ok" {
		t.Fatalf("backup integrity check = %q", status)
	}

	restored := ""
	if err := backup_db.QueryRow(`select data from data where title = '문서'`).Scan(&restored); err != nil {
		t.Fatalf("read restored document: %v", err)
	}
	if restored != marker {
		t.Fatalf("restored data = %q, want %q", restored, marker)
	}

	// 보관 개수(backup_count=1)대로 회전되는지 확인한다.
	if _, err := db.Exec(`insert into data (title, data, type) values ('문서2', 'second', 'd')`); err != nil {
		t.Fatalf("insert second document: %v", err)
	}
	if err := tool.Backup_run(db, db_path); err != nil {
		t.Fatalf("backup_run second: %v", err)
	}
	if backups := turso_backup_files(t, dir); len(backups) != 1 {
		t.Fatalf("expected one retained backup file, got %v", backups)
	}
}
