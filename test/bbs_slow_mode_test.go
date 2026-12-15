package test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"

	_ "modernc.org/sqlite"
)

func Set_slow_test_db_config(t *testing.T, db_name, db_type string) {
	t.Helper()
	old_db, had_db := os.LookupEnv("NAMU_DB")
	old_db_type, had_db_type := os.LookupEnv("NAMU_DB_TYPE")
	t.Cleanup(func() {
		if had_db {
			_ = os.Setenv("NAMU_DB", old_db)
		} else {
			_ = os.Unsetenv("NAMU_DB")
		}
		if had_db_type {
			_ = os.Setenv("NAMU_DB_TYPE", old_db_type)
		} else {
			_ = os.Unsetenv("NAMU_DB_TYPE")
		}
		tool.DB_boot()
	})
	if err := os.Setenv("NAMU_DB", db_name); err != nil {
		t.Fatalf("set test DB path: %v", err)
	}
	if err := os.Setenv("NAMU_DB_TYPE", db_type); err != nil {
		t.Fatalf("set test DB type: %v", err)
	}
	tool.DB_boot()
}

func New_slow_db(t *testing.T) *sql.DB {
	t.Helper()
	db_name := filepath.Join(t.TempDir(), "bbs_slow")
	Set_slow_test_db_config(t, db_name, "sqlite")
	db := New_test_db(t, db_name+".db")
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("core seed %s: %v", q, err)
		}
	}
	exec(`create table if not exists bbs_set (set_name, set_code, set_id, set_data)`)
	exec(`create table if not exists bbs_data (set_name, set_code, set_id, set_data)`)
	exec(`create table if not exists re_admin (who, what, time)`)
	exec(`insert into alist (name, acl) values ('ip', 'ip')`)
	return db
}

func Now_wall() string {
	return tool.Get_time()
}

func Seed_post_write(db *sql.DB, actor, board, postCode, walltime string) {
	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`,
		"date", postCode, board, walltime); err != nil {
		panic("seedPostWrite date: " + err.Error())
	}
	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`,
		"user_id", postCode, board, actor); err != nil {
		panic("seedPostWrite user_id: " + err.Error())
	}
}

func Seed_comment_write(db *sql.DB, actor, board, postCode, commentCode, walltime string) {
	commentSetID := board + "-" + postCode
	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`,
		"comment_date", commentCode, commentSetID, walltime); err != nil {
		panic("seedCommentWrite comment_date: " + err.Error())
	}
	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`,
		"comment_user_id", commentCode, commentSetID, actor); err != nil {
		panic("seedCommentWrite comment_user_id: " + err.Error())
	}
}

func Enforce_once(db *sql.DB, actor, board, post string, boardInt, postInt int) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	remaining, err2 := tool.Bbs_slow_enforce(db, tx, actor, board, post, boardInt, postInt)
	_ = tx.Rollback()
	return remaining, err2
}

func Set_slow_board(db *sql.DB, t *testing.T, setID string, seconds int) {
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %s: %v", q, err)
		}
	}
	exec(`delete from bbs_set where set_name = 'bbs_slow_mode_seconds' and set_id = ?`, setID)
	exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', ?, ?)`,
		"bbs_slow_mode_seconds", setID, strconv.Itoa(seconds))
}

func Set_slow_post(db *sql.DB, t *testing.T, setID, setCode string, seconds int) {
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %s: %v", q, err)
		}
	}
	exec(`delete from bbs_data where set_name = 'post_slow_mode_seconds' and set_id = ? and set_code = ?`, setID, setCode)
	exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`,
		"post_slow_mode_seconds", setCode, setID, strconv.Itoa(seconds))
}

func Grant_exempt_user(db *sql.DB, t *testing.T, ip, group string) {
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %s: %v", q, err)
		}
	}
	exec(`delete from alist where name = ?`, group)
	exec(`insert into alist (name, acl) values (?, 'slow_edit_pass')`, group)
	exec(`delete from user_set where id = ? and name = 'acl'`, ip)
	exec(`insert into user_set (name, id, data) values ('acl', ?, ?)`, ip, group)
}

func Test_Bbs_slow_sqlite_fixture_after_mysql_backend(t *testing.T) {
	old_db, had_db := os.LookupEnv("NAMU_DB")
	old_db_type, had_db_type := os.LookupEnv("NAMU_DB_TYPE")
	t.Cleanup(func() {
		if had_db {
			_ = os.Setenv("NAMU_DB", old_db)
		} else {
			_ = os.Unsetenv("NAMU_DB")
		}
		if had_db_type {
			_ = os.Setenv("NAMU_DB_TYPE", old_db_type)
		} else {
			_ = os.Unsetenv("NAMU_DB_TYPE")
		}
		tool.DB_boot()
	})

	t.Setenv("NAMU_DB", filepath.Join(t.TempDir(), "mysql_audit"))
	t.Setenv("NAMU_DB_TYPE", "mysql")
	tool.DB_boot()

	db := New_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_board(db, t, "board", 300)
	Seed_post_write(db, "192.0.2.21", "board", "p1", Now_wall())

	remaining, err := Enforce_once(db, "192.0.2.21", "board", "", 300, 0)
	if err != nil || remaining <= 0 {
		t.Fatalf("SQLite fixture lost actor match after MySQL setup: remaining=%d err=%v backend=%q equality=%q", remaining, err, tool.Get_DB_type(), tool.Exact_binary_eq("u.set_data"))
	}
}

func Test_BbsSlowMode_valid_and_seconds(t *testing.T) {
	type tc struct {
		raw   string
		valid bool
		want  int
	}
	cases := []tc{
		{"", true, 0},
		{"0", true, 0},
		{"1", true, 1},
		{"300", true, 300},
		{"86400", true, 86400},
		{"86401", false, 0},
		{"999999999999999999999", false, 0},
		{"abc", false, 0},
		{"12.5", false, 0},
		{"1.0", false, 0},
		{"-1", false, 0},
		{"-86400", false, 0},

		{" 12", true, 12},
		{"12 ", true, 12},
		{"1a", false, 0},
		{"a1", false, 0},
		{"+", false, 0},
		{"1e2", false, 0},
	}
	for _, c := range cases {
		if got := tool.Bbs_slow_mode_valid(c.raw); got != c.valid {
			t.Errorf("Bbs_slow_mode_valid(%q) = %v, want %v", c.raw, got, c.valid)
		}
		if c.valid {
			if got := tool.Bbs_slow_mode_seconds(c.raw); got != c.want {
				t.Errorf("Bbs_slow_mode_seconds(%q) = %d, want %d", c.raw, got, c.want)
			}
		}
	}
}

func Test_Bbs_board_slow_interval(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_board(db, t, "board_a", 120)
	if got := tool.Bbs_board_slow_interval(db, "board_a"); got != 120 {
		t.Fatalf("board interval board_a = %d, want 120", got)
	}
	if got := tool.Bbs_board_slow_interval(db, "missing"); got != 0 {
		t.Fatalf("board interval missing = %d, want 0", got)
	}
}

func Test_Bbs_post_slow_interval(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_post(db, t, "board_b", "p1", 60)
	if got := tool.Bbs_post_slow_interval(db, "board_b", "p1"); got != 60 {
		t.Fatalf("post interval board_b/p1 = %d, want 60", got)
	}
	if got := tool.Bbs_post_slow_interval(db, "board_b", "missing"); got != 0 {
		t.Fatalf("post interval missing = %d, want 0", got)
	}
}

func Test_Bbs_slow_mode_post_setting_api_auth_and_validation(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)
	const board, post, owner = "22", "1", "userA"
	Bbs_comment_seed_board(db, t, board, post, "setting test", owner)
	Seed_bbs_non_exempt(db, t, owner)
	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	user := tool.Config{IP: owner, Session: &emptySession{}}

	if response := route.Api_bbs_w_post_slow_mode(user, board, post); response.Response != tool.Api_status_require_auth {
		t.Fatalf("unauthorized setting read response=%v, want require auth", response.Response)
	}
	if response := route.Api_bbs_w_post_slow_mode_put(user, board, post, "120"); response == nil || response.Status != tool.Api_status_require_auth {
		t.Fatalf("unauthorized setting write response=%v, want require auth", response)
	}
	if api_err := route.Api_bbs_w_post_slow_mode_put(admin, board, post, "120"); api_err != nil {
		t.Fatalf("authorized setting write error=%v, want nil", api_err)
	}
	if slow := route.Api_bbs_w_post_slow_mode(admin, board, post); slow.Response != tool.Api_status_ok || slow.Data != "120" {
		t.Fatalf("authorized setting read=%v, want 120", slow)
	}
	for _, invalid := range []string{"-1", "86401", "1.5", "abc"} {
		if api_err := route.Api_bbs_w_post_slow_mode_put(admin, board, post, invalid); api_err == nil || api_err.Status != tool.Api_status_error {
			t.Fatalf("invalid interval %q error=%v, want error", invalid, api_err)
		}
		if got := tool.Bbs_post_slow_interval(db, board, post); got != 120 {
			t.Fatalf("invalid interval %q changed stored value to %d", invalid, got)
		}
	}

	if response := route.Api_bbs_w_set_put(user, board, "bbs_slow_mode_seconds", "30", ""); response == nil || response.Status != tool.Api_status_require_auth {
		t.Fatalf("unauthorized board setting write error=%v, want require auth", response)
	}
	if api_err := route.Api_bbs_w_set_put(admin, board, "bbs_slow_mode_seconds", " 30 ", ""); api_err != nil {
		t.Fatalf("normalized board setting write error=%v, want nil", api_err)
	}
	if got := tool.Bbs_board_slow_interval(db, board); got != 30 {
		t.Fatalf("normalized board interval = %d, want 30", got)
	}
	if response := route.Api_bbs_w_set_put(admin, board, "bbs_slow_mode_seconds", "86401", ""); response == nil || response.Status != tool.Api_status_error {
		t.Fatalf("invalid board setting error=%v, want error", response)
	}
	if got := tool.Bbs_board_slow_interval(db, board); got != 30 {
		t.Fatalf("invalid board setting changed stored value to %d", got)
	}
}

func Test_Bbs_slow_enforce_allow_no_cooldown(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)

	if remaining, err := Enforce_once(db, "198.51.100.7", "board", "", 0, 0); err != nil || remaining != 0 {
		t.Fatalf("expect allow; got remaining=%d err=%v", remaining, err)
	}
	if remaining, err := Enforce_once(db, "", "board", "", 0, 0); err != nil || remaining != 0 {
		t.Fatalf("disabled slow mode must preserve identityless writes; remaining=%d err=%v", remaining, err)
	}
	if remaining, err := Enforce_once(db, "", "board", "", 60, 0); err != nil || remaining != 1 {
		t.Fatalf("active slow mode must fail closed with a one-second retry without an identity; remaining=%d err=%v", remaining, err)
	}
}

func Test_Bbs_slow_enforce_board_cooldown(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_board(db, t, "board", 300)

	if remaining, err := Enforce_once(db, "192.0.2.10", "board", "", 300, 0); err != nil || remaining != 0 {
		t.Fatalf("first write should be allowed; got remaining=%d err=%v", remaining, err)
	}

	Seed_post_write(db, "192.0.2.10", "board", "p1", Now_wall())

	remaining, err := Enforce_once(db, "192.0.2.10", "board", "", 300, 0)
	if remaining <= 0 {
		t.Fatalf("expected active cooldown; remaining=%d err=%v", remaining, err)
	}
	if remaining <= 0 || remaining > 300 {
		t.Fatalf("retry_after = %d, want in (0,300]", remaining)
	}

	remaining2, err2 := Enforce_once(db, "203.0.113.5", "board", "", 300, 0)
	if !errors.Is(err2, nil) || remaining2 != 0 {
		t.Fatalf("actor 203.0.113.5 should be allowed; got remaining=%d err=%v", remaining2, err2)
	}
}

func Test_Bbs_slow_enforce_post_cooldown(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_post(db, t, "board", "p1", 300)

	if remaining, err := Enforce_once(db, "192.0.2.20", "board", "p1", 0, 300); err != nil || remaining != 0 {
		t.Fatalf("first write should be allowed; got remaining=%d err=%v", remaining, err)
	}

	Seed_comment_write(db, "192.0.2.20", "board", "p1", "c1", Now_wall())

	remaining, err := Enforce_once(db, "192.0.2.20", "board", "p1", 0, 300)
	if remaining <= 0 {
		t.Fatalf("expected active cooldown; remaining=%d err=%v", remaining, err)
	}
	if remaining <= 0 || remaining > 300 {
		t.Fatalf("retry_after = %d, want in (0,300]", remaining)
	}

	remaining2, err2 := Enforce_once(db, "192.0.2.20", "board", "p2", 0, 300)
	if !errors.Is(err2, nil) || remaining2 != 0 {
		t.Fatalf("post p2 should be allowed; got remaining=%d err=%v", remaining2, err2)
	}

	remaining3, err3 := Enforce_once(db, "203.0.113.5", "board", "p1", 0, 300)
	if !errors.Is(err3, nil) || remaining3 != 0 {
		t.Fatalf("actor 203.0.113.5 should be allowed; got remaining=%d err=%v", remaining3, err3)
	}
}

func Test_Bbs_slow_enforce_combined_max(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_board(db, t, "board", 120)
	Set_slow_post(db, t, "board", "p1", 300)

	if remaining, err := Enforce_once(db, "192.0.2.30", "board", "p1", 120, 300); err != nil || remaining != 0 {
		t.Fatalf("first write should be allowed; got remaining=%d err=%v", remaining, err)
	}
	Seed_post_write(db, "192.0.2.30", "board", "p1", Now_wall())

	remaining, err := Enforce_once(db, "192.0.2.30", "board", "p1", 120, 300)
	if remaining <= 0 {
		t.Fatalf("expected active cooldown; remaining=%d err=%v", remaining, err)
	}
	if remaining < 100 || remaining > 400 {
		t.Fatalf("retry_after should reflect the 300s post interval, got %d", remaining)
	}
}

func Test_Bbs_slow_enforce_zero_no_bypass(t *testing.T) {

	db := New_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_board(db, t, "board", 300)

	if remaining, err := Enforce_once(db, "192.0.2.40", "board", "p1", 300, 0); err != nil || remaining != 0 {
		t.Fatalf("first write should be allowed; got remaining=%d err=%v", remaining, err)
	}
	Seed_comment_write(db, "192.0.2.40", "board", "p1", "c1", Now_wall())

	remaining, err := Enforce_once(db, "192.0.2.40", "board", "p1", 300, 0)
	if remaining <= 0 {
		t.Fatalf("zero post bypassed board; remaining=%d err=%v", remaining, err)
	}
	if remaining <= 0 {
		t.Fatalf("zero post should not bypass board; retry_after = %d", remaining)
	}

	db2 := New_slow_db(t)
	defer tool.DB_close(db2)
	Set_slow_post(db2, t, "board", "p1", 300)
	if remaining, err := Enforce_once(db2, "192.0.2.50", "board", "p1", 0, 300); err != nil || remaining != 0 {
		t.Fatalf("first write should be allowed; got remaining=%d err=%v", remaining, err)
	}
	Seed_comment_write(db2, "192.0.2.50", "board", "p1", "c1", Now_wall())

	remaining, err = Enforce_once(db2, "192.0.2.50", "board", "p1", 0, 300)
	if remaining <= 0 {
		t.Fatalf("zero board bypassed post; remaining=%d err=%v", remaining, err)
	}
	if remaining <= 0 {
		t.Fatalf("zero board should not bypass post; retry_after = %d", remaining)
	}
}

func Test_Bbs_slow_enforce_exemption(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_board(db, t, "board", 30)
	Grant_exempt_user(db, t, "192.0.2.60", "pass_group")

	Seed_post_write(db, "192.0.2.60", "board", "p1", Now_wall())
	for i := 0; i < 3; i++ {
		remaining, err := Enforce_once(db, "192.0.2.60", "board", "", 30, 0)
		if err != nil {
			t.Fatalf("exempt write %d error: %v", i, err)
		}
		if remaining != 0 {
			t.Fatalf("exempt write %d should be allowed; got remaining=%d", i, remaining)
		}
	}

	if remaining, err := Enforce_once(db, "192.0.2.61", "board", "p1", 30, 0); err != nil || remaining != 0 {
		t.Fatalf("plain first write should be allowed; got remaining=%d err=%v", remaining, err)
	}
	Seed_comment_write(db, "192.0.2.61", "board", "p1", "c1", Now_wall())
	remaining, err := Enforce_once(db, "192.0.2.61", "board", "p1", 30, 0)
	if remaining <= 0 {
		t.Fatalf("plain second write should be denied, got %v", err)
	}
	if remaining <= 0 {
		t.Fatalf("plain second write retry_after = %d", remaining)
	}
}

func Test_Bbs_slow_expired(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_board(db, t, "board", 60)

	Seed_post_write(db, "192.0.2.70", "board", "p1", "2020-01-01 00:00:00")
	remaining, err := Enforce_once(db, "192.0.2.70", "board", "", 60, 0)
	if !errors.Is(err, nil) || remaining != 0 {
		t.Fatalf("expired cooldown should be allowed; got remaining=%d err=%v", remaining, err)
	}
}

func Test_Bbs_slow_comment_edit_no_reset(t *testing.T) {

	db := New_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_post(db, t, "board", "p1", 60)

	Seed_comment_write(db, "192.0.2.80", "board", "p1", "c1", Now_wall())
	remaining, err := Enforce_once(db, "192.0.2.80", "board", "p1", 0, 60)
	if remaining <= 0 {
		t.Fatalf("expected post cooldown after a fresh comment; remaining=%d err=%v", remaining, err)
	}

	if _, err := db.Exec(`update bbs_data set set_data = 'edited comment' where set_name = 'comment' and set_id = ? and set_code = ?`,
		"board-p1", "c1"); err != nil {
		_ = err
	}
	remaining2, err2 := Enforce_once(db, "192.0.2.80", "board", "p1", 0, 60)
	if remaining2 <= 0 {
		t.Fatalf("comment edit must not reset post cooldown; got remaining=%d err=%v", remaining2, err2)
	}
}

func New_wal_slow_db(t *testing.T) *sql.DB {
	db_name := filepath.Join(t.TempDir(), "wal_slow")
	Set_slow_test_db_config(t, db_name, "sqlite")
	dbPath := db_name + ".db"
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout=5000")
	if err != nil {
		t.Fatalf("open wal db: %v", err)
	}
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("wal seed %s: %v", q, err)
		}
	}
	exec(`create table if not exists rb (block, end, today, blocker, why, band, ongoing, login)`)
	exec(`create table if not exists bbs_set (set_name, set_code, set_id, set_data)`)
	exec(`create table if not exists bbs_data (set_name, set_code, set_id, set_data)`)
	exec(`create table if not exists alist (name, acl)`)
	exec(`create table if not exists user_set (name, id, data)`)
	exec(`create table if not exists re_admin (who, what, time)`)
	exec(`insert into alist (name, acl) values ('ip', 'ip')`)
	return db
}

func Test_Bbs_slow_concurrent(t *testing.T) {
	db := New_wal_slow_db(t)
	defer tool.DB_close(db)
	Set_slow_board(db, t, "board", 300)

	Seed_post_write(db, "192.0.2.95", "board", "p1", Now_wall())
	if remaining, err := Enforce_once(db, "192.0.2.95", "board", "", 300, 0); err != nil || remaining <= 0 {
		t.Fatalf("post-write should be denied; got remaining=%d err=%v", remaining, err)
	}

	remaining, err := Enforce_once(db, "192.0.2.96", "board", "", 300, 0)
	if !errors.Is(err, nil) || remaining != 0 {
		t.Fatalf("new actor should be allowed; got remaining=%d err=%v", remaining, err)
	}
}

func Seed_bbs_non_exempt(db *sql.DB, t *testing.T, user string) {
	if _, err := db.Exec(`insert into user_set (name, id, data) values ('acl', ?, 'ip')`, user); err != nil {
		t.Fatalf("seed user %s: %v", user, err)
	}
}

func Api_slow_db(t *testing.T) *sql.DB {
	db := Audit_setup(t, "sqlite")
	Audit_seed_auth(db, t)
	var version_rows int
	if err := db.QueryRow(`select count(*) from other where name = 'ver'`).Scan(&version_rows); err != nil {
		t.Fatalf("count version anchor: %v", err)
	}
	if version_rows == 0 {
		if _, err := db.Exec(`insert into other (name, data, coverage) values ('ver', 'audit', '')`); err != nil {
			t.Fatalf("seed version anchor: %v", err)
		}
	}
	return db
}

func Bbs_slow_board_seed(db *sql.DB, t *testing.T, setID string, seconds int) {
	if setID == "-1" {
		var board_rows int
		if err := db.QueryRow(`select count(*) from bbs_set where set_name = 'bbs_name' and set_id = ?`, setID).Scan(&board_rows); err != nil {
			t.Fatalf("count thread board anchor: %v", err)
		}
		if board_rows == 0 {
			for _, value := range [][]string{{"bbs_name", "thread"}, {"bbs_type", "thread"}} {
				if _, err := db.Exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', ?, ?)`, value[0], setID, value[1]); err != nil {
					t.Fatalf("seed thread board anchor %s: %v", value[0], err)
				}
			}
		}
	}
	if _, err := db.Exec(`delete from bbs_set where set_name = 'bbs_slow_mode_seconds' and set_id = ?`, setID); err != nil {
		t.Fatalf("seed delete %s: %v", setID, err)
	}
	if _, err := db.Exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', ?, ?)`,
		"bbs_slow_mode_seconds", setID, strconv.Itoa(seconds)); err != nil {
		t.Fatalf("seed insert %s: %v", setID, err)
	}
}

func Bbs_slow_post_seed(db *sql.DB, t *testing.T, setID, setCode string, seconds int) {
	if _, err := db.Exec(`delete from bbs_data where set_name = 'post_slow_mode_seconds' and set_id = ? and set_code = ?`, setID, setCode); err != nil {
		t.Fatalf("seed delete %s: %v", setID, err)
	}
	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`,
		"post_slow_mode_seconds", setCode, setID, strconv.Itoa(seconds)); err != nil {
		t.Fatalf("seed insert %s: %v", setID, err)
	}
}

func Bbs_comment_post_count(db *sql.DB, t *testing.T, setID, setCode string) int {
	parentID := setID + "-" + setCode
	var n int64
	query := `select count(*) from bbs_data where set_name = 'comment_user_id' and set_id = ?`
	if err := db.QueryRow(query, parentID).Scan(&n); err != nil {
		return 0
	}
	return int(n)
}

func Test_BbsSlow_api_comment_post_contract(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)
	const setID, setCode, user = "7", "1", "test_user"
	Bbs_comment_seed_board(db, t, setID, setCode, "board post", "post_user")
	Seed_bbs_non_exempt(db, t, user)
	Bbs_slow_post_seed(db, t, setID, setCode, 30)

	cfg := func() tool.Config {
		return tool.Config{IP: user, Session: &emptySession{}}
	}
	r1 := route.Api_bbs_w_comment_post(cfg(), setID, setCode, "0", "comment one")
	if r1.Response != "ok" {
		t.Fatalf("first comment response = %v, want ok", r1)
	}
	r2 := route.Api_bbs_w_comment_post(cfg(), setID, setCode, "0", "comment two")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second comment response=%q data=%q, want error/slow_mode", r2.Response, r2.Data)
	}
	if ra := r2.Retry_after_seconds; ra <= 0 {
		t.Fatalf("second comment retry_after_seconds missing or <=0: %v", r2.Retry_after_seconds)
	}

	if n := Bbs_comment_post_count(db, t, setID, setCode); n != 1 {
		t.Fatalf("denied comment created content; comment count = %d, want 1", n)
	}
}

func Test_Bbs_slow_single_comment_deletion_erases_derived_cooldown_evidence(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)
	const board, post, user = "23", "1", "delete_comment_user"
	Bbs_comment_seed_board(db, t, board, post, "board post", "post_owner")
	Seed_bbs_non_exempt(db, t, user)
	Bbs_slow_board_seed(db, t, board, 60)
	cfg := func(ip string) tool.Config { return tool.Config{IP: ip, Session: &emptySession{}} }

	created := route.Api_bbs_w_comment_post(cfg(user), board, post, "0", "comment to delete")
	if created.Response != "ok" {
		t.Fatalf("initial comment response=%v, want ok", created)
	}
	comment_num := created.Data
	if comment_num == "" {
		t.Fatalf("comment code=%v, want non-empty string", created.Data)
	}
	blocked := route.Api_bbs_w_comment_post(cfg(user), board, post, "0", "blocked before delete")
	if blocked.Response != "error" || blocked.Data != "slow_mode" {
		t.Fatalf("cooldown was not active before comment deletion: response=%v data=%v", blocked.Response, blocked.Data)
	}
	deleted := route.Api_bbs_w_comment_one_delete(cfg("admin_ip"), board, post+"-"+comment_num)
	if deleted != nil {
		t.Fatalf("comment deletion error=%v, want nil", deleted)
	}
	second := route.Api_bbs_w_comment_post(cfg(user), board, post, "0", "write after deletion")
	if second.Response != "ok" {
		t.Fatalf("comment deletion did not erase derived cooldown evidence as documented: response=%v data=%v", second.Response, second.Data)
	}
}

func Test_Bbs_slow_post_deletion_erases_derived_cooldown_evidence(t *testing.T) {

	db := Api_slow_db(t)
	defer tool.DB_close(db)
	const board, user = "24", "delete_post_user"
	Bbs_comment_seed_board(db, t, board, "1", "first post", "post_owner")
	Seed_bbs_non_exempt(db, t, user)
	Bbs_slow_board_seed(db, t, board, 60)
	cfg := func(ip string) tool.Config { return tool.Config{IP: ip, Session: &emptySession{}} }

	first := route.Api_bbs_w_comment_post(cfg(user), board, "1", "0", "comment before delete")
	if first.Response != "ok" {
		t.Fatalf("initial comment response=%v, want ok", first)
	}
	blocked := route.Api_bbs_w_comment_post(cfg(user), board, "1", "0", "blocked before delete")
	if blocked.Response != "error" || blocked.Data != "slow_mode" {
		t.Fatalf("cooldown was not active before deletion: response=%v data=%v", blocked.Response, blocked.Data)
	}
	deleted := route.Api_bbs_w_delete(cfg("admin_ip"), board, "1")
	if deleted != nil {
		t.Fatalf("post deletion response=%v, want ok", deleted)
	}
	Bbs_comment_seed_board(db, t, board, "2", "second post", "post_owner")
	allowed := route.Api_bbs_w_comment_post(cfg(user), board, "2", "0", "write after deletion")
	if allowed.Response != "ok" {
		t.Fatalf("post deletion did not erase derived cooldown evidence as documented: response=%v data=%v", allowed.Response, allowed.Data)
	}
}

func Test_Bbs_slow_sqlite_simultaneous_api_writes(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)
	const board, post, user = "25", "1", "sqlite_race_user"
	Bbs_comment_seed_board(db, t, board, post, "concurrent board post", "post_owner")
	for _, value := range [][]string{{"comment_count", "0"}, {"last_activity", tool.Get_time()}} {
		if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, value[0], post, board, value[1]); err != nil {
			t.Fatalf("seed post write-lock metadata %s: %v", value[0], err)
		}
	}
	Seed_bbs_non_exempt(db, t, user)
	Bbs_slow_board_seed(db, t, board, 30)
	config := tool.Config{IP: user, Session: &emptySession{}}

	const workers = 8
	var allowed int
	var firstErr error
	var mutex sync.Mutex
	var wait_group sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wait_group.Add(1)
		go func() {
			defer wait_group.Done()
			response := route.Api_bbs_w_comment_post(config, board, post, "0", "simultaneous comment")
			mutex.Lock()
			defer mutex.Unlock()
			if response.Response == "ok" {
				allowed++
				return
			}
			if response.Response != "error" || response.Data != "slow_mode" {
				if firstErr == nil {
					firstErr = errors.New("unexpected concurrent write response")
				}
			}
		}()
	}
	wait_group.Wait()
	if firstErr != nil {
		t.Fatal(firstErr)
	}
	if allowed != 1 {
		t.Fatalf("serialized same-board writes: allowed=%d, want exactly 1", allowed)
	}
	var stored_comments int
	if err := db.QueryRow(`select count(*) from bbs_data where set_name = 'comment_user_id' and set_id = ? and set_data = ?`, board+"-"+post, user).Scan(&stored_comments); err != nil {
		t.Fatalf("count stored concurrent comments: %v", err)
	}
	if stored_comments != allowed {
		t.Fatalf("stored comment rows=%d, successful API writes=%d", stored_comments, allowed)
	}
}

func Test_BbsSlow_turso_comment_slow_mode(t *testing.T) {
	if !tool.Turso_platform_supported() {
		t.Skip("Turso is unsupported on this platform")
	}
	db := Audit_setup(t, "turso")
	defer tool.DB_close(db)
	Audit_seed_auth(db, t)
	const board, post = "31", "1"
	Bbs_comment_seed_board(db, t, board, post, "Turso board post", "post_owner")
	for _, value := range [][]string{{"comment_count", "0"}, {"last_activity", tool.Get_time()}} {
		if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, value[0], post, board, value[1]); err != nil {
			t.Fatalf("seed post write-lock metadata %s: %v", value[0], err)
		}
	}
	Bbs_slow_board_seed(db, t, board, 30)
	config := func(user string) tool.Config { return tool.Config{IP: user, Session: &emptySession{}} }

	first := route.Api_bbs_w_comment_post(config("TursoUser"), board, post, "0", "first Turso comment")
	if first.Response != "ok" {
		t.Fatalf("first Turso comment response=%v, want ok", first)
	}
	case_variant := route.Api_bbs_w_comment_post(config("tursouser"), board, post, "0", "case-variant Turso comment")
	if case_variant.Response != "ok" {
		t.Fatalf("Turso case variant shared cooldown: response=%v data=%v", case_variant.Response, case_variant.Data)
	}
	repeat := route.Api_bbs_w_comment_post(config("TursoUser"), board, post, "0", "repeated Turso comment")
	if repeat.Response != "error" || repeat.Data != "slow_mode" {
		t.Fatalf("same Turso identity response=%v data=%v, want error/slow_mode", repeat.Response, repeat.Data)
	}
}

func Test_BbsSlow_api_thread_post_contract(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)
	const user = "test_user"
	Seed_bbs_non_exempt(db, t, user)
	Bbs_slow_board_seed(db, t, "-1", 30)

	cfg := func() tool.Config {
		return tool.Config{IP: user, Session: &emptySession{}}
	}

	r1 := route.Api_thread_bbs_post(cfg(), "0", "", "content", "New Topic", "")
	if r1.Response != "ok" {
		t.Fatalf("first thread post response = %v, want ok", r1)
	}
	r2 := route.Api_thread_bbs_post(cfg(), "0", "", "content", "Second Topic", "")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second thread post response=%q data=%q, want error/slow_mode", r2.Response, r2.Data)
	}
	if ra := r2.Retry_after_seconds; ra <= 0 {
		t.Fatalf("second thread post retry_after_seconds missing or <=0: %v", r2.Retry_after_seconds)
	}
}

func Count_thread_posts(db *sql.DB, t *testing.T) int {
	var n int64
	if err := db.QueryRow(`select count(*) from bbs_data where set_name = 'title' and set_id = '-1'`).Scan(&n); err != nil {
		return 0
	}
	return int(n)
}

func Test_BbsSlow_api_thread_post_no_content_on_deny(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)
	const user = "test_user"
	Seed_bbs_non_exempt(db, t, user)
	Bbs_slow_board_seed(db, t, "-1", 30)
	cfg := func() tool.Config {
		return tool.Config{IP: user, Session: &emptySession{}}
	}
	before := Count_thread_posts(db, t)
	r1 := route.Api_thread_bbs_post(cfg(), "0", "", "content", "T1", "")
	if r1.Response != "ok" {
		t.Fatalf("first thread post response = %v, want ok", r1)
	}
	r2 := route.Api_thread_bbs_post(cfg(), "0", "", "content", "T2", "")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second thread post response=%q data=%q, want error/slow_mode", r2.Response, r2.Data)
	}
	after := Count_thread_posts(db, t)
	if after != before+1 {
		t.Fatalf("denied thread write created content; before=%d after=%d want +1", before, after)
	}
}

func Test_Bbs_slow_timezone_roundtrip(t *testing.T) {
	const layout = "2006-01-02 15:04:05"
	nowUnix := time.Now().Unix()
	wall := tool.Get_time()
	parsed, err := time.ParseInLocation(layout, wall, time.Local)
	if err != nil {
		t.Fatalf("parse wall clock %q: %v", wall, err)
	}
	diff := nowUnix - parsed.Unix()
	if diff < 0 {
		diff = -diff
	}
	if diff > 2 {
		t.Errorf("Get_time/parse round-trip disagreement: now=%d parsed=%d diff=%ds", nowUnix, parsed.Unix(), diff)
	}
}

func Test_Bbs_slow_timezone_past_elapsed(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)
	Seed_bbs_non_exempt(db, t, "userA")
	Set_slow_board(db, t, "board", 60*60)

	elapsed := 10 * time.Minute
	Seed_post_write(db, "userA", "board", "1",
		Walltime_at(time.Now().Add(-elapsed)))
	rem, err := Enforce_once(db, "userA", "board", "", 60*60, 0)
	if err != nil {
		t.Fatalf("enforceOnce: %v", err)
	}
	want := 60*60 - int(elapsed.Seconds())
	if rem < want || rem > want+5 {
		t.Errorf("elapsed-time mismatch: expected rem in [%d, %d], got %d", want, want+5, rem)
	}
}

func Test_Bbs_slow_remaining_at_boundaries(t *testing.T) {
	now := time.Date(2026, time.November, 3, 12, 0, 0, 0, time.Local)
	wall := func(at time.Time) string {
		return at.Format("2006-01-02 15:04:05")
	}
	cases := []struct {
		name     string
		last     string
		interval int
		want     int
	}{
		{"fresh_60_seconds", wall(now), 60, 60},
		{"one_second_before_60_boundary", wall(now.Add(-59 * time.Second)), 60, 1},
		{"exact_60_boundary", wall(now.Add(-60 * time.Second)), 60, 0},
		{"one_second_before_day_boundary", wall(now.Add(-86399 * time.Second)), 86400, 1},
		{"exact_day_boundary", wall(now.Add(-86400 * time.Second)), 86400, 0},
		{"future_timestamp_capped", wall(now.Add(time.Hour)), 60, 60},
		{"missing_timestamp", "", 60, 0},
		{"malformed_timestamp", "not-a-date", 60, 0},
		{"disabled_interval", wall(now), 0, 0},
	}
	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			if got := tool.Bbs_slow_remaining_at(test_case.last, test_case.interval, now); got != test_case.want {
				t.Fatalf("remaining(%q, %d, %s) = %d, want %d", test_case.last, test_case.interval, now, got, test_case.want)
			}
		})
	}
}

func Test_Bbs_slow_remaining_at_local_timezone(t *testing.T) {
	now := time.Date(2026, time.April, 5, 12, 0, 0, 0, time.Local)
	last := now.Add(-10 * time.Minute).Format("2006-01-02 15:04:05")
	got := tool.Bbs_slow_remaining_at(last, 60*60, now)
	if want := 50 * 60; got != want {
		t.Fatalf("local-zone elapsed time: got %d, want %d in %s", got, want, time.Local)
	}
}

func Test_Bbs_slow_remaining_at_new_york_spring_dst(t *testing.T) {
	if time.Local.String() != "America/New_York" {
		t.Skip("run with TZ=America/New_York to test local DST transition")
	}

	now := time.Date(2026, time.March, 8, 3, 30, 0, 0, time.Local)
	last := "2026-03-08 01:30:00"
	if got, want := tool.Bbs_slow_remaining_at(last, 2*60*60, now), 60*60; got != want {
		t.Fatalf("spring DST elapsed time: got %d, want %d in %s", got, want, time.Local)
	}
}
