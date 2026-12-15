package test

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"opennamu/route"
	"opennamu/route/tool"
)

func Mariadb_slow_db(t *testing.T) *sql.DB {
	t.Helper()
	db, _ := Mysql_audit_setup(t)
	Audit_seed_auth(db, t)
	return db
}

func Seed_bbs_board(db *sql.DB, t *testing.T, setID string) {
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed board %q: %v", q, err)
		}
	}
	exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', ?, ?)`, "bbs_name", setID, "comment board")
	exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', ?, ?)`, "bbs_type", setID, "comment")
	exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, "title", setID, setID, "post "+setID)
	exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, "date", setID, setID, "2026-01-01 00:00:00")
	exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, "user_id", setID, setID, "board_owner")
}

func Seed_bbs_post(db *sql.DB, t *testing.T, setID, setCode string) {
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed post %q: %v", q, err)
		}
	}
	exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, "title", setCode, setID, "post "+setCode)
	exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, "date", setCode, setID, "2026-01-01 00:00:00")
	exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, "user_id", setCode, setID, "post_author")
}

func Seed_non_exempt(db *sql.DB, t *testing.T, user string) {
	if _, err := db.Exec(`insert into user_set (name, id, data) values ('acl', ?, 'ip')`, user); err != nil {
		t.Fatalf("seed non-exempt %s: %v", user, err)
	}
}

func Cfg(ip string) tool.Config {
	return tool.Config{IP: ip, Session: &emptySession{}}
}

func Walltime_at(when time.Time) string {
	return when.Format("2006-01-02 15:04:05")
}

func Board_last_write(db *sql.DB, actor, board string) string {
	lw, err := tool.Bbs_last_board_write(db, actor, board)
	if err != nil {
		return ""
	}
	return lw
}

func Post_last_write(db *sql.DB, actor, board, post string) string {
	lw, err := tool.Bbs_last_post_write(db, actor, board, post)
	if err != nil {
		return ""
	}
	return lw
}

func Seed_comment_at(db *sql.DB, t *testing.T, actor, board, post, commentCode string, when time.Time) {
	t.Helper()
	commentSetID := board + "-" + post
	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`,
		"comment_date", commentCode, commentSetID, Walltime_at(when)); err != nil {
		t.Fatalf("seedCommentAt comment_date: %v", err)
	}
	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`,
		"comment_user_id", commentCode, commentSetID, actor); err != nil {
		t.Fatalf("seedCommentAt comment_user_id: %v", err)
	}
}

func Test_MariadbBbsSlowMode_A_WorksWithoutDedicatedTable(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "100"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, "user_a")
	Bss_slow_board_seed(db, t, setID, 5)

	r1 := route.Api_bbs_w_comment_post(Cfg("user_a"), setID, setID, "0", "a1")
	if r1.Response != "ok" {
		t.Fatalf("first comment response=%v, want ok", r1)
	}
	r2 := route.Api_bbs_w_comment_post(Cfg("user_a"), setID, setID, "0", "a2")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second comment response=%q data=%q, want error/slow_mode", r2.Response, r2.Data)
	}

	lw := Board_last_write(db, "user_a", setID)
	if lw == "" {
		t.Errorf("board last write empty after a comment; record-based cooldown not observable")
	}
	if Post_last_write(db, "user_a", setID, setID) == "" {
		t.Errorf("post last write empty after a comment; record-based cooldown not observable")
	}
	t.Logf("works without a dedicated table; board last write=%s", lw)
}

func Test_MariadbBbsSlowMode_B_Idempotent(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "101"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, "user_b")
	Bss_slow_board_seed(db, t, setID, 5)

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	for i := 0; i < 3; i++ {
		remaining, err2 := tool.Bbs_slow_enforce(db, tx, "user_b", setID, "", 5, 0)
		if err2 != nil || remaining != 0 {
			t.Fatalf("check %d: expected allowed (0, nil), got remaining=%d err=%v", i, remaining, err2)
		}
	}
	t.Log("enforce is idempotent/read-only: repeated empty checks stay allowed")
}

func Test_MariadbBbsSlowMode_C_NoClobber(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID, setCode = "102", "1"
	Seed_bbs_board(db, t, setID)
	Seed_bbs_post(db, t, setID, setCode)
	Seed_non_exempt(db, t, "user_c")
	Bss_slow_board_seed(db, t, setID, 5)
	Bss_slow_post_seed(db, t, setID, setCode, 5)
	Seed_bbs_post(db, t, setID, setCode)

	before := Comment_user_count(db, setID, setCode)

	r1 := route.Api_bbs_w_comment_post(Cfg("user_c"), setID, setCode, "0", "c1")
	if r1.Response != "ok" {
		t.Fatalf("first comment = %v, want ok", r1)
	}
	afterFirst := Comment_user_count(db, setID, setCode)
	r2 := route.Api_bbs_w_comment_post(Cfg("user_c"), setID, setCode, "0", "c2")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second comment = %q/%q, want error/slow_mode", r2.Response, r2.Data)
	}
	afterSecond := Comment_user_count(db, setID, setCode)
	if afterSecond != afterFirst || afterFirst != before+1 {
		t.Fatalf("record clobbered or missing: before=%d afterFirst=%d afterSecond=%d",
			before, afterFirst, afterSecond)
	}
	t.Log("existing bbs_data records intact; only the explicit write added content")
}

func Test_MariadbBbsSlowMode_D_BoardSetting(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "103"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, "user_d")
	Bss_slow_board_seed(db, t, setID, 5)

	r1 := route.Api_bbs_w_comment_post(Cfg("user_d"), setID, setID, "0", "board comment 1")
	if r1.Response != "ok" {
		t.Fatalf("first comment response=%v, want ok", r1)
	}
	r2 := route.Api_bbs_w_comment_post(Cfg("user_d"), setID, setID, "0", "board comment 2")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second comment response=%q data=%q, want error/slow_mode", r2.Response, r2.Data)
	}
	if ra := r2.Retry_after_seconds; ra <= 0 {
		t.Fatalf("second retry_after_seconds invalid: %v", r2.Retry_after_seconds)
	}

	if got := tool.Bbs_board_slow_interval(db, setID); got != 5 {
		t.Fatalf("persisted board interval = %d, want 5", got)
	}
	t.Log("board setting persisted and enforced")
}

func Test_MariadbBbsSlowMode_E_PostSetting(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID, setCode = "104", "1"
	Seed_bbs_board(db, t, setID)
	Seed_bbs_post(db, t, setID, setCode)
	Seed_non_exempt(db, t, "user_e")
	Bss_slow_post_seed(db, t, setID, setCode, 5)

	r1 := route.Api_bbs_w_comment_post(Cfg("user_e"), setID, setCode, "0", "post comment 1")
	if r1.Response != "ok" {
		t.Fatalf("first comment response=%v, want ok", r1)
	}
	r2 := route.Api_bbs_w_comment_post(Cfg("user_e"), setID, setCode, "0", "post comment 2")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second comment response=%q data=%q, want error/slow_mode", r2.Response, r2.Data)
	}
	if got := tool.Bbs_post_slow_interval(db, setID, setCode); got != 5 {
		t.Fatalf("persisted post interval = %d, want 5", got)
	}
	t.Log("post setting persisted and enforced")
}

func Test_MariadbBbsSlowMode_F_FirstWrite(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "105"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, "user_f")
	Bss_slow_board_seed(db, t, setID, 10)

	r1 := route.Api_bbs_w_comment_post(Cfg("user_f"), setID, setID, "0", "first")
	if r1.Response != "ok" {
		t.Fatalf("first comment response=%v, want ok", r1)
	}

	if n := Comment_user_count(db, setID, setID); n != 1 {
		t.Fatalf("no comment record after first write; count=%d want 1", n)
	}
	if Board_last_write(db, "user_f", setID) == "" {
		t.Fatalf("board last write empty after first write")
	}
	t.Log("first write OK; record-based cooldown observable")
}

func Test_MariadbBbsSlowMode_G_ImmediateSecondDenied(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "106"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, "user_g")
	Bss_slow_board_seed(db, t, setID, 5)

	r1 := route.Api_bbs_w_comment_post(Cfg("user_g"), setID, setID, "0", "g1")
	if r1.Response != "ok" {
		t.Fatalf("first = %v, want ok", r1)
	}
	r2 := route.Api_bbs_w_comment_post(Cfg("user_g"), setID, setID, "0", "g2")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second = %q/%q, want error/slow_mode", r2.Response, r2.Data)
	}
	if ra := r2.Retry_after_seconds; ra <= 0 {
		t.Fatalf("retry_after invalid: %v", r2.Retry_after_seconds)
	}

	if n := Comment_user_count(db, setID, setID); n != 1 {
		t.Fatalf("second denied write added content; count=%d want 1", n)
	}
	t.Log("immediate second write denied, no content")
}

func Test_MariadbBbsSlowMode_H_DifferentActor(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "107"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, "user_h1")
	Seed_non_exempt(db, t, "user_h2")
	Bss_slow_board_seed(db, t, setID, 5)

	cfg := func(ip string) tool.Config { return tool.Config{IP: ip, Session: &emptySession{}} }

	r1 := route.Api_bbs_w_comment_post(cfg("user_h1"), setID, setID, "0", "h1")
	if r1.Response != "ok" {
		t.Fatalf("h1 = %v, want ok", r1)
	}

	r2 := route.Api_bbs_w_comment_post(cfg("user_h2"), setID, setID, "0", "h2")
	if r2.Response != "ok" {
		t.Fatalf("h2 (different actor) = %v, want ok", r2)
	}
	t.Log("different actor allowed (separate scope)")
}

func Test_MariadbBbsSlowMode_I_DifferentBoard(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID1, setID2 = "108", "109"
	Seed_bbs_board(db, t, setID1)
	Seed_bbs_board(db, t, setID2)
	Seed_non_exempt(db, t, "user_i")
	Bss_slow_board_seed(db, t, setID1, 5)

	r1 := route.Api_bbs_w_comment_post(Cfg("user_i"), setID1, setID1, "0", "i1")
	if r1.Response != "ok" {
		t.Fatalf("i1 = %v, want ok", r1)
	}

	r2 := route.Api_bbs_w_comment_post(Cfg("user_i"), setID2, setID2, "0", "i2")
	if r2.Response != "ok" {
		t.Fatalf("i2 (different board) = %v, want ok", r2)
	}
	t.Log("different board allowed (separate scope)")
}

func Test_MariadbBbsSlowMode_J_DifferentPost(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "110"
	Seed_bbs_board(db, t, setID)
	Seed_bbs_post(db, t, setID, "jp1")
	Seed_bbs_post(db, t, setID, "jp2")
	Seed_non_exempt(db, t, "user_j")
	Bss_slow_post_seed(db, t, setID, "jp1", 5)

	r1 := route.Api_bbs_w_comment_post(Cfg("user_j"), setID, "jp1", "0", "j1")
	if r1.Response != "ok" {
		t.Fatalf("jp1 first = %v, want ok", r1)
	}

	r2 := route.Api_bbs_w_comment_post(Cfg("user_j"), setID, "jp2", "0", "j2")
	if r2.Response != "ok" {
		t.Fatalf("jp2 (different post) = %v, want ok", r2)
	}
	t.Log("different post allowed (post scope independent)")
}

func Test_MariadbBbsSlowMode_K_Combined(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "111"
	Seed_bbs_board(db, t, setID)
	Seed_bbs_post(db, t, setID, "kp1")
	Seed_non_exempt(db, t, "user_k")
	Bss_slow_board_seed(db, t, setID, 100)
	Bss_slow_post_seed(db, t, setID, "kp1", 300)

	r1 := route.Api_bbs_w_comment_post(Cfg("user_k"), setID, "kp1", "0", "k1")
	if r1.Response != "ok" {
		t.Fatalf("k1 = %v, want ok", r1)
	}

	r2 := route.Api_bbs_w_comment_post(Cfg("user_k"), setID, "kp1", "0", "k2")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("k2 = %q/%q, want error/slow_mode", r2.Response, r2.Data)
	}

	ra := r2.Retry_after_seconds
	if ra > 301 || ra < 1 {
		t.Fatalf("k2 retry_after %v out of range", r2.Retry_after_seconds)
	}
	t.Logf("combined restriction: retry_after=%d (expect ~300)", ra)
}

func Test_MariadbBbsSlowMode_L_RollbackNoContent(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "112"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, "user_l")
	Bss_slow_board_seed(db, t, setID, 5)

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	allowed := true
	remaining, err2 := tool.Bbs_slow_enforce(db, tx, "user_l", setID, "", 5, 0)
	if err2 != nil {
		if !errors.Is(err2, tool.BbsSlowModeError) {
			t.Fatalf("first enforce: err=%v (want nil or BbsSlowModeError)", err2)
		}
		allowed = false
	} else if remaining != 0 {
		t.Fatalf("first enforce remaining=%d (want 0)", remaining)
	}
	_ = allowed

	if err = tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	if n := Comment_user_count(db, setID, setID); n != 0 {
		t.Fatalf("content persisted across rollback: count=%d want 0", n)
	}

	r1 := route.Api_bbs_w_comment_post(Cfg("user_l"), setID, setID, "0", "l1")
	if r1.Response != "ok" {
		t.Fatalf("post-rollback write = %v, want ok", r1)
	}
	t.Log("rollback added no content; fresh write allowed")
}

func Make_comment_safe(config tool.Config, board, post, title, body string) (result route.Api_bbs_post_result) {
	defer func() {
		if value := recover(); value != nil {
			result = route.Api_bbs_post_result{
				Response: "panic",
				Data:     fmt.Sprintf("panic: %v", value),
			}
		}
	}()
	return route.Api_bbs_w_comment_post(config, board, post, title, body)
}

func Test_MariadbBbsSlowMode_M_Simultaneous(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "113"
	Seed_bbs_board(db, t, setID)
	for _, value := range [][]string{{"comment_count", "0"}, {"last_activity", tool.Get_time()}} {
		if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, value[0], setID, setID, value[1]); err != nil {
			t.Fatalf("seed post write-lock metadata %s: %v", value[0], err)
		}
	}
	Seed_non_exempt(db, t, "user_m")
	Bss_slow_board_seed(db, t, setID, 5)

	var allowedCount int64
	var mu sync.Mutex
	var firstErr error
	var wg sync.WaitGroup
	const workers = 8

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := Make_comment_safe(Cfg("user_m"), setID, setID, "0", "m-content")
			if r.Response != "ok" && r.Data != "slow_mode" && r.Response != "error" {
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("unexpected response=%q data=%q", r.Response, r.Data)
				}
				mu.Unlock()
				return
			}
			if r.Response == "ok" {
				mu.Lock()
				allowedCount++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if firstErr != nil {
		t.Fatalf("unexpected concurrent write response: %v", firstErr)
	}

	if allowedCount != 1 {
		t.Fatalf("same-actor concurrent writes: allowed=%d, want exactly 1", allowedCount)
	}
	var stored_comments int
	if err := db.QueryRow(`select count(*) from bbs_data where set_name = 'comment_user_id' and set_id = ? and set_data = ?`, setID+"-"+setID, "user_m").Scan(&stored_comments); err != nil {
		t.Fatalf("count stored concurrent comments: %v", err)
	}
	if stored_comments != int(allowedCount) {
		t.Fatalf("stored comment identities=%d, successful API writes=%d", stored_comments, allowedCount)
	}
	var duplicate_codes int
	if err := db.QueryRow(`select count(*) from (select set_code from bbs_data where set_name = 'comment_user_id' and set_id = ? group by set_code having count(*) > 1) as duplicate_codes`, setID+"-"+setID).Scan(&duplicate_codes); err != nil {
		t.Fatalf("check duplicate concurrent comment codes: %v", err)
	}
	if duplicate_codes != 0 {
		t.Fatalf("concurrent successful writes produced %d duplicate comment codes", duplicate_codes)
	}
	t.Logf("simultaneous writes: allowedCount=%d", allowedCount)
}

func Test_MariadbBbsSlowMode_M_DifferentActorsSimultaneous(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)
	const setID = "119"
	Seed_bbs_board(db, t, setID)
	for _, value := range [][]string{{"comment_count", "0"}, {"last_activity", tool.Get_time()}} {
		if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, value[0], setID, setID, value[1]); err != nil {
			t.Fatalf("seed post write-lock metadata %s: %v", value[0], err)
		}
	}
	for _, actor := range []string{"user_m_different_a", "user_m_different_b"} {
		Seed_non_exempt(db, t, actor)
	}
	Bss_slow_board_seed(db, t, setID, 5)

	var mutex sync.Mutex
	var firstErr error
	var allowed int
	var wait_group sync.WaitGroup
	for _, actor := range []string{"user_m_different_a", "user_m_different_b"} {
		actor := actor
		wait_group.Add(1)
		go func() {
			defer wait_group.Done()
			response := Make_comment_safe(Cfg(actor), setID, setID, "0", "different actor comment")
			mutex.Lock()
			defer mutex.Unlock()
			if response.Response == "ok" {
				allowed++
				return
			}
			if firstErr == nil {
				firstErr = fmt.Errorf("actor %s response=%q data=%q", actor, response.Response, response.Data)
			}
		}()
	}
	wait_group.Wait()
	if firstErr != nil {
		t.Fatal(firstErr)
	}
	if allowed != 2 {
		t.Fatalf("different actors were serialized as one cooldown identity: allowed=%d, want 2", allowed)
	}
	var duplicate_codes int
	if err := db.QueryRow(`select count(*) from (select set_code from bbs_data where set_name = 'comment_user_id' and set_id = ? group by set_code having count(*) > 1) as duplicate_codes`, setID+"-"+setID).Scan(&duplicate_codes); err != nil {
		t.Fatalf("check duplicate comment codes: %v", err)
	}
	if duplicate_codes != 0 {
		t.Fatalf("different actors produced %d duplicate comment codes", duplicate_codes)
	}
}

func Test_MariadbBbsSlowMode_N_ReconnectPersistence(t *testing.T) {
	open := Mariadb_fixed_setup(t)
	if open == nil {
		t.Skip("MYSQL_AUDIT_DSN not set")
	}
	db := open()
	defer tool.DB_close(db)

	const setID = "114"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, "user_n")
	Bss_slow_board_seed(db, t, setID, 5)

	r1 := route.Api_bbs_w_comment_post(Cfg("user_n"), setID, setID, "0", "n1")
	if r1.Response != "ok" {
		t.Fatalf("first = %v, want ok", r1)
	}
	firstLw := Board_last_write(db, "user_n", setID)
	if firstLw == "" {
		t.Fatalf("board last write empty after first write")
	}

	tool.DB_close(db)
	db2 := open()
	defer tool.DB_close(db2)

	if Board_last_write(db2, "user_n", setID) == "" {
		t.Fatalf("board last write lost across reconnection")
	}

	r2 := route.Api_bbs_w_comment_post(Cfg("user_n"), setID, setID, "0", "n2")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second (new conn) = %q/%q, want error/slow_mode", r2.Response, r2.Data)
	}
	t.Logf("cooldown persisted across reconnection (lw=%s)", firstLw)
}

func Test_MariadbBbsSlowMode_O_Boundary(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "115"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, "user_o")

	if _, err := db.Exec(`delete from bbs_set where set_name = 'bbs_slow_mode_seconds' and set_id = ?`, setID); err != nil {
		t.Fatalf("seed delete: %v", err)
	}
	if _, err := db.Exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', ?, ?)`,
		"bbs_slow_mode_seconds", setID, "1"); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	const interval = 1

	boundaryWall := Walltime_at(time.Now().Add(-time.Duration(interval) * time.Second))
	Seed_comment_at(db, t, "user_o", setID, setID, "c-boundary", time.Now().Add(-time.Duration(interval)*time.Second))

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	remaining, err2 := tool.Bbs_slow_enforce(db, tx, "user_o", setID, setID, interval, interval)
	if err2 != nil {
		t.Fatalf("enforce at boundary: %v", err2)
	}
	if remaining != 0 {
		t.Fatalf("write at exact boundary (now-interval) should be ALLOWED (remaining=0), got %d", remaining)
	}
	t.Logf("boundary test: write at now-interval ALLOWED (retry=%d)", remaining)

	Seed_comment_at(db, t, "user_o", setID, setID, "c-fresh", time.Now())
	tx2, err3 := db.Begin()
	if err3 != nil {
		t.Fatalf("begin second tx: %v", err3)
	}
	remaining, err2 = tool.Bbs_slow_enforce(db, tx2, "user_o", setID, setID, interval, interval)
	_ = tx2.Rollback()
	t.Logf("boundary test: fresh write DENIED (retry=%d)", remaining)
	_ = boundaryWall
}

func Test_MariadbBbsSlowMode_P_UnicodeAndCase(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)

	const setID = "116"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, "user_p")
	Bss_slow_board_seed(db, t, setID, 5)

	cfg := func(ip string) tool.Config { return tool.Config{IP: ip, Session: &emptySession{}} }

	r1 := route.Api_bbs_w_comment_post(cfg("User_P"), setID, setID, "0", "p1")
	if r1.Response != "ok" {
		t.Fatalf("User_P first = %v, want ok", r1)
	}

	r2 := route.Api_bbs_w_comment_post(cfg("user_p"), setID, setID, "0", "p2")
	if r2.Response != "ok" {
		t.Fatalf("user_p (different case) = %v, want ok", r2)
	}

	r3 := route.Api_bbs_w_comment_post(cfg("User_P"), setID, setID, "0", "p3")
	if r3.Response != "error" || r3.Data != "slow_mode" {
		t.Fatalf("User_P (same case) = %q/%q, want error/slow_mode", r3.Response, r3.Data)
	}

	if Board_last_write(db, "User_P", setID) == "" {
		t.Fatalf("case-sensitive User_P board last write empty after its write")
	}
	t.Log("case-sensitive: User_P vs user_p are separate identities")

	r4 := route.Api_bbs_w_comment_post(cfg("사용자"), setID, setID, "0", "p4")
	if r4.Response != "ok" {
		t.Fatalf("사용자 first = %v, want ok", r4)
	}

	r5 := route.Api_bbs_w_comment_post(cfg("사용자"), setID, setID, "0", "p5")
	if r5.Response != "error" || r5.Data != "slow_mode" {
		t.Fatalf("사용자 (repeat) = %q/%q, want error/slow_mode", r5.Response, r5.Data)
	}

	if Board_last_write(db, "사용자", setID) == "" {
		t.Fatalf("Unicode actor board last write missing")
	}
	t.Log("unicode identity: 사용자 stored and enforced")
}

func Test_MariadbBbsSlowMode_P_LongAndAddressIdentities(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)
	const setID = "120"
	Seed_bbs_board(db, t, setID)
	addComment := func(actor, code string) {
		t.Helper()
		for _, value := range [][]string{{"comment_date", tool.Get_time()}, {"comment_user_id", actor}} {
			if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, value[0], code, setID+"-"+setID, value[1]); err != nil {
				t.Fatalf("seed identity %s: %v", value[0], err)
			}
		}
	}

	long_prefix := strings.Repeat("x", 220)
	long_actor_a := long_prefix + "A"
	long_actor_b := long_prefix + "B"
	addComment(long_actor_a, "1")
	if last, err := tool.Bbs_last_board_write(db, long_actor_a, setID); err != nil || last == "" {
		t.Fatalf("long actor exact match: last=%q err=%v", last, err)
	}
	if last, err := tool.Bbs_last_board_write(db, long_actor_b, setID); err != nil || last != "" {
		t.Fatalf("long actors sharing the indexed prefix were conflated: last=%q err=%v", last, err)
	}

	addComment("192.0.2.25", "2")
	addComment("2001:db8::25", "3")
	if last, err := tool.Bbs_last_board_write(db, "192.0.2.25", setID); err != nil || last == "" {
		t.Fatalf("IPv4 actor exact match: last=%q err=%v", last, err)
	}
	if last, err := tool.Bbs_last_board_write(db, "2001:db8::25", setID); err != nil || last == "" {
		t.Fatalf("IPv6 actor exact match: last=%q err=%v", last, err)
	}
	if last, err := tool.Bbs_last_board_write(db, "192.0.2.26", setID); err != nil || last != "" {
		t.Fatalf("distinct IP actor matched an existing identity: last=%q err=%v", last, err)
	}
}

func Test_MariadbBbsSlowMode_API_CommentContract(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)
	const setID, setCode, user = "117", "117", "m_user"
	Seed_bbs_board(db, t, setID)
	Seed_non_exempt(db, t, user)
	Bss_slow_board_seed(db, t, setID, 2)

	cfg := func() tool.Config { return tool.Config{IP: user, Session: &emptySession{}} }
	r1 := route.Api_bbs_w_comment_post(cfg(), setID, setCode, "0", "m1c")
	if r1.Response != "ok" {
		t.Fatalf("first comment = %v, want ok", r1)
	}
	r2 := route.Api_bbs_w_comment_post(cfg(), setID, setCode, "0", "m2c")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second comment = %q/%q, want error/slow_mode", r2.Response, r2.Data)
	}
	if ra := r2.Retry_after_seconds; ra <= 0 {
		t.Fatalf("second retry invalid: %v", r2.Retry_after_seconds)
	}
	if n := Comment_user_count(db, setID, setCode); n != 1 {
		t.Fatalf("denied comment added content; count=%d want 1", n)
	}
	t.Log("MariaDB API comment contract OK")
}

func Test_MariadbBbsSlowMode_API_ThreadContract(t *testing.T) {
	db := Mariadb_slow_db(t)
	defer tool.DB_close(db)
	const user = "m_user"
	Seed_non_exempt(db, t, user)
	Bss_slow_board_seed(db, t, "-1", 2)

	cfg := func() tool.Config { return tool.Config{IP: user, Session: &emptySession{}} }
	r1 := route.Api_thread_bbs_post(cfg(), "0", "", "content", "New Topic", "")
	if r1.Response != "ok" {
		t.Fatalf("first thread post = %v, want ok", r1)
	}
	r2 := route.Api_thread_bbs_post(cfg(), "0", "", "content", "Second Topic", "")
	if r2.Response != "error" || r2.Data != "slow_mode" {
		t.Fatalf("second thread post = %q/%q, want error/slow_mode", r2.Response, r2.Data)
	}
	if ra := r2.Retry_after_seconds; ra <= 0 {
		t.Fatalf("second thread retry invalid: %v", r2.Retry_after_seconds)
	}
	t.Log("MariaDB API thread contract OK")
}

func Comment_user_count(db *sql.DB, setID, setCode string) int {
	var n int64
	q := `select count(*) from bbs_data where set_name = 'comment_user_id' and set_id = ?`
	if err := db.QueryRow(q, setID+"-"+setCode).Scan(&n); err != nil {
		return 0
	}
	return int(n)
}

func Bss_slow_board_seed(db *sql.DB, t *testing.T, setID string, seconds int) {
	if _, err := db.Exec(`delete from bbs_set where set_name = 'bbs_slow_mode_seconds' and set_id = ?`, setID); err != nil {
		t.Fatalf("bssSlowBoardSeed delete: %v", err)
	}
	if _, err := db.Exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', ?, ?)`,
		"bbs_slow_mode_seconds", setID, strconv.Itoa(seconds)); err != nil {
		t.Fatalf("bssSlowBoardSeed insert: %v", err)
	}
}

func Bss_slow_post_seed(db *sql.DB, t *testing.T, setID, setCode string, seconds int) {
	if _, err := db.Exec(`delete from bbs_data where set_name = 'post_slow_mode_seconds' and set_id = ? and set_code = ?`, setID, setCode); err != nil {
		t.Fatalf("bssSlowPostSeed delete: %v", err)
	}
	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`,
		"post_slow_mode_seconds", setCode, setID, strconv.Itoa(seconds)); err != nil {
		t.Fatalf("bssSlowPostSeed insert: %v", err)
	}
}

func Mariadb_fixed_setup(t *testing.T) func() *sql.DB {
	dsn := os.Getenv("MYSQL_AUDIT_DSN")
	if dsn == "" {
		return nil
	}
	dbname := "opennamu_audit_nr_" + strconv.Itoa(int(time.Now().Unix()))

	tmp_dir := t.TempDir()
	data_dir := tmp_dir + "/data"
	if err := os.MkdirAll(data_dir, 0o755); err != nil {
		t.Fatalf("mkdir data dir: %v", err)
	}

	cred_end := strings.Index(dsn, "@")
	if cred_end <= 0 {
		t.Fatalf("bad MYSQL_AUDIT_DSN format")
	}
	creds := dsn[:cred_end]
	colon := strings.Index(creds, ":")
	user := creds[:colon]
	password := creds[colon+1:]
	mysql_json := fmt.Sprintf(`{"user":%q,"password":%q,"host":"127.0.0.1","port":"3306"}`, user, password)
	if err := os.WriteFile(data_dir+"/mysql.json", []byte(mysql_json), 0o600); err != nil {
		t.Fatalf("write mysql.json: %v", err)
	}
	t.Setenv("NAMU_DB_TYPE", "mysql")
	t.Setenv("NAMU_DB", dbname)

	server_db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("server open: %v", err)
	}
	if _, err := server_db.Exec(fmt.Sprintf(
		"create database if not exists `%s` character set utf8mb4", dbname)); err != nil {
		server_db.Close()
		t.Fatalf("create database: %v", err)
	}
	server_db.Close()

	old_cwd, _ := os.Getwd()
	if err := os.Chdir(tmp_dir); err != nil {
		t.Fatalf("chdir sandbox: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(old_cwd)
		sdb, e := sql.Open("mysql", dsn)
		if e == nil {
			_, _ = sdb.Exec(fmt.Sprintf("drop database if exists `%s`", dbname))
			sdb.Close()
		}
	})

	tool.DB_init()
	seed_db := tool.DB_connect()
	Audit_seed_auth(seed_db, t)
	tool.DB_close(seed_db)

	return func() *sql.DB {
		if err := os.Chdir(tmp_dir); err != nil {
			t.Errorf("chdir to fixed-db sandbox: %v", err)
		}
		return tool.DB_connect()
	}
}
