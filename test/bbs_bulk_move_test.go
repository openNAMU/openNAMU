package test

import (
	"database/sql"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Setup_bbs_move_boards creates a source board (2 posts with a comment) and a
// target board of the same type.
func Setup_bbs_move_boards(t *testing.T, db *sql.DB) {
	t.Helper()

	Seed_bbs_identifier_board(t, db, "10", "Source", "comment", 0)
	Seed_bbs_identifier_board(t, db, "11", "Target", "comment", 0)
	Seed_bbs_identifier_board(t, db, "20", "Thread target", "thread", 0)
	Seed_bbs_identifier_post(t, db, "10", "1", "other_ip")
	Seed_bbs_identifier_post(t, db, "10", "2", "other_ip")
	if _, err := db.Exec(
		"insert into bbs_data (set_name, set_code, set_id, set_data) values ('comment', '1', '10-1', 'comment body')",
	); err != nil {
		t.Fatalf("seed comment: %v", err)
	}
	if _, err := db.Exec(
		"insert into user_set (name, id, data) values ('bbs_watchlist', 'watcher', ?)",
		"10-1",
	); err != nil {
		t.Fatalf("seed watchlist: %v", err)
	}
	if _, err := db.Exec(
		"insert into bbs_data (set_name, set_code, set_id, set_data) values ('report_target', '1', '-2', ?)",
		"/bbs/w/10/1",
	); err != nil {
		t.Fatalf("seed report: %v", err)
	}
}

func Bbs_move_post_exists(t *testing.T, db *sql.DB, board string, code string) bool {
	t.Helper()

	return tool.QueryRow_DB(
		db,
		"select set_data from bbs_data where set_name = 'title' and set_id = ? and set_code = ?",
		[]any{new(string)},
		board,
		code,
	)
}

func Test_bbs_bulk_move_same_type(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_move_boards(t, db)
	config := Identifier_config("admin_ip")

	options := route.Bbs_bulk_options_parse("10", url.Values{
		"action":  {"move"},
		"move_to": {"11"},
		"code":    {"1", "2"},
	})
	preview, api_err := route.Api_bbs_bulk_preview(config, options)
	if api_err != nil {
		t.Fatalf("preview: %v", api_err)
	}
	if preview.Runnable != 2 {
		t.Fatalf("preview = %+v", preview)
	}
	if preview.Rows[0].Move_code != "1" || preview.Rows[1].Move_code != "2" {
		t.Fatalf("move codes = %q, %q", preview.Rows[0].Move_code, preview.Rows[1].Move_code)
	}

	result, api_err := route.Api_bbs_bulk_post(config, options)
	if api_err != nil {
		t.Fatalf("move: %v", api_err)
	}
	if len(result.Changed) != 2 {
		t.Fatalf("changed = %v", result.Changed)
	}
	if Bbs_move_post_exists(t, db, "10", "1") || Bbs_move_post_exists(t, db, "10", "2") {
		t.Fatalf("source posts must be gone")
	}
	if !Bbs_move_post_exists(t, db, "11", "1") || !Bbs_move_post_exists(t, db, "11", "2") {
		t.Fatalf("target posts missing")
	}
	// 댓글도 글과 함께 이동한다.
	if !tool.QueryRow_DB(
		db,
		"select set_data from bbs_data where set_name = 'comment' and set_id = '11-1' and set_code = '1'",
		[]any{new(string)},
	) {
		t.Fatalf("comment did not move")
	}
	// 주시 목록과 신고 경로가 새 위치를 가리킨다.
	watch := ""
	tool.QueryRow_DB(db, "select data from user_set where name = 'bbs_watchlist' and id = 'watcher'", []any{&watch})
	if watch != "11-1" {
		t.Fatalf("watchlist = %q", watch)
	}
	target := ""
	tool.QueryRow_DB(db, "select set_data from bbs_data where set_name = 'report_target' and set_code = '1'", []any{&target})
	if target != "/bbs/w/11/1" {
		t.Fatalf("report target = %q", target)
	}
}

func Test_bbs_bulk_move_warnings(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_move_boards(t, db)
	config := Identifier_config("admin_ip")

	// 유형이 다른 게시판으로 이동: 경고가 붙고, 경고 확인이 없으면 건너뛴다.
	cross := route.Bbs_bulk_options_parse("10", url.Values{
		"action":  {"move"},
		"move_to": {"20"},
		"code":    {"1"},
	})
	cross_preview, api_err := route.Api_bbs_bulk_preview(config, cross)
	if api_err != nil {
		t.Fatalf("preview: %v", api_err)
	}
	if len(cross_preview.Rows[0].Warnings) == 0 || cross_preview.Rows[0].Reason != "warning" {
		t.Fatalf("cross type row = %+v", cross_preview.Rows[0])
	}

	// 경고 확인을 체크하면 admin은 진행할 수 있다.
	acked := route.Bbs_bulk_options_parse("10", url.Values{
		"action":  {"move"},
		"move_to": {"20"},
		"code":    {"1"},
		"ack":     {"1"},
	})
	acked_preview, api_err := route.Api_bbs_bulk_preview(config, acked)
	if api_err != nil {
		t.Fatalf("acked preview: %v", api_err)
	}
	if acked_preview.Rows[0].Reason != "" || acked_preview.Runnable != 1 {
		t.Fatalf("acked row = %+v", acked_preview.Rows[0])
	}
}

func Test_bbs_bulk_move_document_conflict(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_move_boards(t, db)
	config := Identifier_config("admin_ip")

	// 토론 게시판 글에 문서 연결을 심는다.
	Seed_bbs_identifier_post(t, db, "20", "5", "other_ip")
	if _, err := db.Exec(
		"insert into bbs_data (set_name, set_code, set_id, set_data) values ('document', '5', '20', '문서A')",
	); err != nil {
		t.Fatalf("seed document: %v", err)
	}
	Seed_bbs_identifier_post(t, db, "10", "3", "other_ip")
	if _, err := db.Exec(
		"insert into bbs_data (set_name, set_code, set_id, set_data) values ('document', '3', '10', '문서A')",
	); err != nil {
		t.Fatalf("seed document: %v", err)
	}

	options := route.Bbs_bulk_options_parse("10", url.Values{
		"action":  {"move"},
		"move_to": {"20"},
		"code":    {"3"},
		"ack":     {"1"},
	})
	preview, api_err := route.Api_bbs_bulk_preview(config, options)
	if api_err != nil {
		t.Fatalf("preview: %v", api_err)
	}
	found := false
	for _, warning := range preview.Rows[0].Warnings {
		if warning == "bbs bulk warn document conflict" {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %v", preview.Rows[0].Warnings)
	}
	if _, api_err := route.Api_bbs_bulk_post(config, options); api_err != nil {
		t.Fatalf("move: %v", api_err)
	}
	// 충돌 시 문서 연결은 해제된다.
	if tool.QueryRow_DB(
		db,
		"select set_data from bbs_data where set_name = 'document' and set_id = '20' and set_code = '1'",
		[]any{new(string)},
	) {
		t.Fatalf("conflicting document link must be cleared")
	}
}

func Test_bbs_bulk_move_permissions_and_target(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_move_boards(t, db)

	// bbs_post_manage가 없으면 이동 불가.
	regular := Identifier_config("regular_ip")
	options := route.Bbs_bulk_options_parse("10", url.Values{"action": {"move"}, "move_to": {"11"}, "code": {"1"}})
	if _, api_err := route.Api_bbs_bulk_post(regular, options); api_err == nil {
		t.Fatalf("regular user must not move posts")
	}

	// 대상 게시판 id가 잘못되면 거부.
	admin := Identifier_config("admin_ip")
	bad := route.Bbs_bulk_options_parse("10", url.Values{"action": {"move"}, "move_to": {"abc"}, "code": {"1"}})
	if _, api_err := route.Api_bbs_bulk_post(admin, bad); api_err == nil {
		t.Fatalf("invalid target must be rejected")
	}

	// 최대 100건 제한
	codes := map[string][]string{"action": {"move"}, "move_to": {"11"}}
	list := []string{}
	for index := 1; index <= 101; index++ {
		list = append(list, strconv.Itoa(index))
	}
	codes["code"] = list
	if _, api_err := route.Api_bbs_bulk_post(admin, route.Bbs_bulk_options_parse("10", url.Values(codes))); api_err == nil {
		t.Fatalf("over the limit must be rejected")
	}
}

// Test_bbs_bulk_form_exposes_move locks the UI wiring: the screen must offer the
// move action, the target board select and the warning acknowledgement.
func Test_bbs_bulk_form_exposes_move(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_move_boards(t, db)

	page := route.View_bbs_bulk(Identifier_config("admin_ip"), "10", nil)
	for _, want := range []string{`value="move"`, `name="move_to"`, `name="ack"`, `<option value="11"`} {
		if !strings.Contains(page, want) {
			t.Fatalf("bulk form is missing %s", want)
		}
	}
	// 원본 게시판은 이동 대상 목록에서 제외한다.
	if strings.Contains(page, `<option value="10"`) {
		t.Fatalf("source board must not be a move target")
	}
}

// Test_bbs_bulk_move_target_validation rejects self moves and missing boards.
func Test_bbs_bulk_move_target_validation(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_move_boards(t, db)
	config := Identifier_config("admin_ip")

	same := route.Bbs_bulk_options_parse("10", url.Values{"action": {"move"}, "move_to": {"10"}, "code": {"1"}, "ack": {"1"}})
	if _, api_err := route.Api_bbs_bulk_preview(config, same); api_err == nil {
		t.Fatalf("moving to the same board must be rejected")
	}

	missing := route.Bbs_bulk_options_parse("10", url.Values{"action": {"move"}, "move_to": {"99"}, "code": {"1"}, "ack": {"1"}})
	if _, api_err := route.Api_bbs_bulk_post(config, missing); api_err == nil {
		t.Fatalf("moving to a missing board must be rejected")
	}
	// 거부된 뒤에도 원본 글은 그대로다.
	if !Bbs_move_post_exists(t, db, "10", "1") {
		t.Fatalf("source post disappeared after rejected move")
	}
}

// Test_bbs_bulk_delete_confirm_counts_runnable makes the delete confirmation
// match the posts that are actually deleted, not every selected code.
func Test_bbs_bulk_delete_confirm_counts_runnable(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_bulk_board(t, db)
	config := Identifier_config("admin_ip")

	// 1번은 존재, 99번은 없는 글이므로 실제 삭제 대상은 1건이다.
	if _, api_err := route.Api_bbs_bulk_post(config, route.Bbs_bulk_options_parse("7", url.Values{
		"action": {"delete"}, "code": {"1", "99"}, "confirm": {"2"},
	})); api_err == nil {
		t.Fatalf("confirm must count runnable posts only")
	}
	result, api_err := route.Api_bbs_bulk_post(config, route.Bbs_bulk_options_parse("7", url.Values{
		"action": {"delete"}, "code": {"1", "99"}, "confirm": {"1"},
	}))
	if api_err != nil {
		t.Fatalf("delete: %v", api_err)
	}
	if len(result.Deleted) != 1 || Bbs_move_post_exists(t, db, "7", "1") {
		t.Fatalf("delete result = %+v", result)
	}
}

// Test_bbs_bulk_select_all_truncation reports when a board has more posts than
// one run can handle, instead of silently processing only the first 100.
func Test_bbs_bulk_select_all_truncation(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Seed_bbs_identifier_board(t, db, "30", "Many", "comment", 0)
	for index := 1; index <= 105; index++ {
		if _, err := db.Exec(
			"insert into bbs_data (set_name, set_code, set_id, set_data) values ('title', ?, '30', ?)",
			strconv.Itoa(index), "post "+strconv.Itoa(index),
		); err != nil {
			t.Fatalf("seed post: %v", err)
		}
	}

	config := Identifier_config("admin_ip")
	preview, api_err := route.Api_bbs_bulk_preview(config, route.Bbs_bulk_options_parse("30", url.Values{
		"action": {"close"}, "all": {"1"},
	}))
	if api_err != nil {
		t.Fatalf("preview: %v", api_err)
	}
	if len(preview.Rows) != 100 || !preview.Truncated {
		t.Fatalf("rows=%d truncated=%v, want 100/true", len(preview.Rows), preview.Truncated)
	}
}
