package test

import (
	"database/sql"
	"net/url"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Seed_user_revert_document stores current content plus the revisions of one
// document. Revisions are given in ascending id order.
func Seed_user_revert_document(t *testing.T, db *sql.DB, title string, current string, revisions []User_revert_seed) {
	t.Helper()

	if current != "" {
		if _, err := db.Exec("insert into data (title, data) values (?, ?)", title, current); err != nil {
			t.Fatalf("seed data %q: %v", title, err)
		}
	}
	for _, revision := range revisions {
		if _, err := db.Exec(
			"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, 'save', '0', ?, ?)",
			revision.id, title, revision.data, revision.date, revision.ip, revision.hide, revision.kind,
		); err != nil {
			t.Fatalf("seed history %q/%s: %v", title, revision.id, err)
		}
	}
}

type User_revert_seed struct {
	id, data, ip, date, hide, kind string
}

// User_revert_seed_default seeds the documents used by the bulk revert tests.
func User_revert_seed_default(t *testing.T, db *sql.DB) {
	t.Helper()

	// 다른 사용자가 이후에 편집한 문서(충돌).
	Seed_user_revert_document(t, db, "Vandal_A", "다른 사용자 최신", []User_revert_seed{
		{id: "1", data: "원본 A", ip: "other_ip", date: "2026-01-01 00:00:00"},
		{id: "2", data: "훼손 A", ip: "vandal_ip", date: "2026-01-02 00:00:00"},
		{id: "3", data: "다른 사용자 최신", ip: "other_ip", date: "2026-01-03 00:00:00"},
	})
	// 이후 편집이 없는 문서(정상 복원 대상).
	Seed_user_revert_document(t, db, "Vandal_B", "훼손 B", []User_revert_seed{
		{id: "1", data: "원본 B", ip: "other_ip", date: "2026-01-01 00:00:00"},
		{id: "2", data: "훼손 B", ip: "vandal_ip", date: "2026-01-02 00:00:00"},
	})
	// 대상이 문서를 만든 경우(복원할 이전 리비전 없음).
	Seed_user_revert_document(t, db, "Vandal_C", "새 문서", []User_revert_seed{
		{id: "1", data: "새 문서", ip: "vandal_ip", date: "2026-01-02 00:00:00"},
	})
}

func User_revert_options_for(user string) route.User_revert_options {
	options := route.User_revert_options_parse(nil)
	options.User = user
	options.Confirm = user
	options.All_time = true
	options.MaxDocs = 100
	options.BatchSize = 25

	return options
}

func User_revert_row_by_title(rows []route.User_revert_row, title string) (route.User_revert_row, bool) {
	for _, row := range rows {
		if row.Title == title {
			return row, true
		}
	}

	return route.User_revert_row{}, false
}

func Test_user_revert_preview_policies(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	User_revert_seed_default(t, db)

	config := Identifier_config("admin_ip")
	options := User_revert_options_for("vandal_ip")
	preview, api_err := route.Api_user_revert_preview(config, options)
	if api_err != nil {
		t.Fatalf("preview error: %v", api_err)
	}
	if preview.Total != 3 || len(preview.Rows) != 3 {
		t.Fatalf("preview rows = %d total = %d, want 3/3", len(preview.Rows), preview.Total)
	}
	if preview.Revert != 1 || preview.Skipped != 2 {
		t.Fatalf("revert/skip = %d/%d, want 1/2", preview.Revert, preview.Skipped)
	}

	conflict, ok := User_revert_row_by_title(preview.Rows, "Vandal_A")
	if !ok || !conflict.Conflict || conflict.Reason != "conflict" {
		t.Fatalf("conflict row = %+v, want conflict", conflict)
	}
	target, _ := User_revert_row_by_title(preview.Rows, "Vandal_B")
	if target.Reason != "" || target.Target_rev != "1" || target.Current_rev != "2" {
		t.Fatalf("target row = %+v, want revert to r1", target)
	}
	created, _ := User_revert_row_by_title(preview.Rows, "Vandal_C")
	if !created.Created || created.Reason != "created" {
		t.Fatalf("created row = %+v, want created skip", created)
	}

	// 문서 하나만 / 기간 / 편집 유형 / 접두 필터.
	only := options
	only.OnlyDoc = "Vandal_B"
	only_preview, _ := route.Api_user_revert_preview(config, only)
	if len(only_preview.Rows) != 1 || only_preview.Rows[0].Title != "Vandal_B" {
		t.Fatalf("only doc rows = %+v", only_preview.Rows)
	}

	typed := options
	typed.Types = []string{"move"}
	typed_preview, _ := route.Api_user_revert_preview(config, typed)
	if len(typed_preview.Rows) != 0 {
		t.Fatalf("move filter rows = %+v, want none", typed_preview.Rows)
	}

	prefix := options
	prefix.ExcludePrefix = []string{"Vandal_A", "Vandal_C"}
	prefix_preview, _ := route.Api_user_revert_preview(config, prefix)
	if len(prefix_preview.Rows) != 1 || prefix_preview.Rows[0].Title != "Vandal_B" {
		t.Fatalf("exclude prefix rows = %+v", prefix_preview.Rows)
	}

	// 미리보기는 아무 것도 쓰지 않는다.
	if content, _ := Get_user_revert_data(t, db, "Vandal_B"); content != "훼손 B" {
		t.Fatalf("preview changed content = %q", content)
	}
}

func Get_user_revert_data(t *testing.T, db *sql.DB, title string) (string, bool) {
	t.Helper()

	content := ""
	exists := tool.QueryRow_DB(db, "select data from data where title = ?", []any{&content}, title)

	return content, exists
}

func Test_user_revert_run_needs_confirm(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	User_revert_seed_default(t, db)

	config := Identifier_config("admin_ip")
	options := User_revert_options_for("vandal_ip")
	options.Confirm = "vandal"

	if _, api_err := route.Api_user_revert_post(config, options); api_err == nil || api_err.Code != "confirm" {
		t.Fatalf("confirm mismatch error = %v, want confirm", api_err)
	}
	if content, _ := Get_user_revert_data(t, db, "Vandal_B"); content != "훼손 B" {
		t.Fatalf("confirm mismatch changed content = %q", content)
	}

	// force 는 확인 체크박스 없이는 실행되지 않는다.
	forced := User_revert_options_for("vandal_ip")
	forced.Conflict = "force"
	if _, api_err := route.Api_user_revert_post(config, forced); api_err == nil || api_err.Code != "confirm force" {
		t.Fatalf("force confirm error = %v, want confirm force", api_err)
	}
}

func Test_user_revert_run_reverts_safe_documents(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	User_revert_seed_default(t, db)

	config := Identifier_config("admin_ip")
	result, api_err := route.Api_user_revert_post(config, User_revert_options_for("vandal_ip"))
	if api_err != nil {
		t.Fatalf("run error: %v", api_err)
	}
	if len(result.Reverted) != 1 || result.Reverted[0] != "Vandal_B" {
		t.Fatalf("reverted = %v, want [Vandal_B]", result.Reverted)
	}
	if len(result.Skipped) != 2 {
		t.Fatalf("skipped = %+v, want 2", result.Skipped)
	}
	if content, _ := Get_user_revert_data(t, db, "Vandal_B"); content != "원본 B" {
		t.Fatalf("reverted content = %q, want 원본 B", content)
	}

	// 복원은 역사에 revert 로 남는다.
	kind := ""
	tool.QueryRow_DB(db, "select type from history where title = ? order by id + 0 desc limit 1", []any{&kind}, "Vandal_B")
	if kind != "revert" {
		t.Fatalf("latest history type = %q, want revert", kind)
	}

	// 다시 실행하면 대상이 없다(멱등).
	again, _ := route.Api_user_revert_post(config, User_revert_options_for("vandal_ip"))
	if len(again.Reverted) != 0 {
		t.Fatalf("second run reverted = %v, want none", again.Reverted)
	}
}

func Test_user_revert_force_and_deleted(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	User_revert_seed_default(t, db)

	// 대상이 삭제한 문서.
	Seed_user_revert_document(t, db, "Vandal_D", "", []User_revert_seed{
		{id: "1", data: "삭제 전 내용", ip: "other_ip", date: "2026-01-01 00:00:00"},
		{id: "2", data: "", ip: "vandal_ip", date: "2026-01-02 00:00:00", kind: "delete"},
	})

	config := Identifier_config("admin_ip")
	options := User_revert_options_for("vandal_ip")
	preview, _ := route.Api_user_revert_preview(config, options)
	deleted, ok := User_revert_row_by_title(preview.Rows, "Vandal_D")
	if !ok || !deleted.Deleted || deleted.Reason != "deleted" {
		t.Fatalf("deleted row = %+v, want deleted skip", deleted)
	}

	// force + 이중 확인이면 충돌 문서도 복원되고, restore 옵션이면 삭제 문서도 복원된다.
	forced := User_revert_options_for("vandal_ip")
	forced.Conflict = "force"
	forced.Confirm_force = true
	forced.Deleted = "restore"
	result, api_err := route.Api_user_revert_post(config, forced)
	if api_err != nil {
		t.Fatalf("force run error: %v", api_err)
	}
	if len(result.Reverted) != 3 {
		t.Fatalf("force reverted = %v, want Vandal_A/B/D", result.Reverted)
	}
	if content, _ := Get_user_revert_data(t, db, "Vandal_A"); content != "원본 A" {
		t.Fatalf("forced content = %q, want 원본 A", content)
	}
	if content, _ := Get_user_revert_data(t, db, "Vandal_D"); content != "삭제 전 내용" {
		t.Fatalf("restored deleted content = %q, want 삭제 전 내용", content)
	}
}

func Test_user_revert_permission_and_batch(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	User_revert_seed_default(t, db)

	// history_manage 권한이 없으면 미리보기/실행 모두 거부된다.
	regular := User_revert_options_for("vandal_ip")
	if _, api_err := route.Api_user_revert_preview(Identifier_config("regular_ip"), regular); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("preview without permission = %v, want require auth", api_err)
	}
	if _, api_err := route.Api_user_revert_post(Identifier_config("regular_ip"), regular); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("run without permission = %v, want require auth", api_err)
	}

	// 배치 단위로 나뉘고 커서로 이어진다.
	config := Identifier_config("admin_ip")
	batch := User_revert_options_for("vandal_ip")
	batch.Conflict = "force"
	batch.Confirm_force = true
	batch.Deleted = "restore"
	batch.BatchSize = 1
	first, api_err := route.Api_user_revert_post(config, batch)
	if api_err != nil {
		t.Fatalf("batch run error: %v", api_err)
	}
	if !first.More || first.Cursor == "" || len(first.Reverted) != 1 {
		t.Fatalf("first batch = %+v, want one revert with cursor", first)
	}

	next := batch
	next.Cursor = first.Cursor
	second, api_err := route.Api_user_revert_post(config, next)
	if api_err != nil {
		t.Fatalf("second batch error: %v", api_err)
	}
	if len(second.Reverted) != 1 || second.Cursor <= first.Cursor {
		t.Fatalf("second batch = %+v, want next document", second)
	}
}

func Test_view_user_revert_page(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	User_revert_seed_default(t, db)

	title := tool.Get_language(db, "user_revert", true)

	// 권한이 없으면 폼 대신 오류 페이지가 나온다.
	if page := route.View_user_revert(Identifier_config("regular_ip"), nil, ""); strings.Contains(page, title) {
		t.Fatalf("regular user saw the bulk revert page")
	}

	page := route.View_user_revert(Identifier_config("admin_ip"), nil, "vandal_ip")
	if !strings.Contains(page, title) || !strings.Contains(page, `name="confirm"`) {
		t.Fatalf("admin page missing form: %q", page)
	}

	values := url.Values{
		"step":     {"preview"},
		"user":     {"vandal_ip"},
		"confirm":  {"vandal_ip"},
		"all_time": {"1"},
		"mode":     {"before_first"},
	}
	preview_page := route.View_user_revert(Identifier_config("admin_ip"), values, "")
	if !strings.Contains(preview_page, "Vandal_B") || !strings.Contains(preview_page, `value="run"`) {
		t.Fatalf("preview page missing rows or run button: %q", preview_page)
	}

	// 실행 단계에서 확인 필드가 다르면 쓰지 않는다.
	values.Set("step", "run")
	values.Set("confirm", "other")
	if bad_page := route.View_user_revert(Identifier_config("admin_ip"), values, ""); !strings.Contains(bad_page, tool.Get_language(db, "user_revert_confirm_help", true)) {
		t.Fatalf("confirm mismatch page = %q", bad_page)
	}
	if content, _ := Get_user_revert_data(t, db, "Vandal_B"); content != "훼손 B" {
		t.Fatalf("confirm mismatch changed content = %q", content)
	}

	values.Set("confirm", "vandal_ip")
	run_page := route.View_user_revert(Identifier_config("admin_ip"), values, "")
	if !strings.Contains(run_page, tool.Get_language(db, "user_revert_result", true)) {
		t.Fatalf("run page missing result: %q", run_page)
	}
	if content, _ := Get_user_revert_data(t, db, "Vandal_B"); content != "원본 B" {
		t.Fatalf("view run content = %q, want 원본 B", content)
	}
}

func Test_user_revert_option_parsing(t *testing.T) {
	// 존재하지 않는 값은 기본 100건, 0 은 무제한.
	if options := route.User_revert_options_parse(url.Values{}); options.MaxDocs != 100 {
		t.Fatalf("default max docs = %d, want 100", options.MaxDocs)
	}
	if options := route.User_revert_options_parse(url.Values{"max_docs": {"0"}}); options.MaxDocs != 0 {
		t.Fatalf("unlimited max docs = %d, want 0", options.MaxDocs)
	}

	// types[]/prefix 는 반복 제출된 값을 모두 읽어야 한다(미리보기→실행 유지).
	options := route.User_revert_options_parse(url.Values{
		"user":           {"vandal_ip"},
		"types[]":        {"edit", "move"},
		"prefix":         {"A/", "B/"},
		"exclude_prefix": {"A/test"},
	})
	if len(options.Types) != 2 || options.Types[0] != "edit" || options.Types[1] != "move" {
		t.Fatalf("types = %v, want [edit move]", options.Types)
	}
	if len(options.Prefix) != 2 || len(options.ExcludePrefix) != 1 {
		t.Fatalf("prefix = %v exclude = %v", options.Prefix, options.ExcludePrefix)
	}

	// 잘못된 날짜/역전된 기간은 조용히 기본값으로 바꾸지 않고 오류로 돌려준다.
	bad := route.User_revert_options_parse(url.Values{"since": {"2026-13-99"}, "user": {"vandal_ip"}})
	if api_err := route.User_revert_options_validate(bad, false); api_err == nil || api_err.Code != "since" {
		t.Fatalf("invalid since error = %v, want since", api_err)
	}
	reversed := route.User_revert_options_parse(url.Values{"since": {"2026-05-05"}, "until": {"2026-01-01"}, "user": {"vandal_ip"}})
	if api_err := route.User_revert_options_validate(reversed, false); api_err == nil || api_err.Code != "period" {
		t.Fatalf("reversed period error = %v, want period", api_err)
	}
	unknown := route.User_revert_options_parse(url.Values{"mode": {"bogus"}, "user": {"vandal_ip"}})
	if api_err := route.User_revert_options_validate(unknown, false); api_err == nil || api_err.Code != "mode" {
		t.Fatalf("unknown mode error = %v, want mode", api_err)
	}
}

func Test_user_revert_hidden_and_same_policy(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	// 숨김 리비전만 있는 문서.
	Seed_user_revert_document(t, db, "Vandal_H", "숨김 훼손", []User_revert_seed{
		{id: "1", data: "원본 H", ip: "other_ip", date: "2026-01-01 00:00:00"},
		{id: "2", data: "숨김 훼손", ip: "vandal_ip", date: "2026-01-02 00:00:00", hide: "O"},
	})

	config := Identifier_config("admin_ip")
	options := User_revert_options_for("vandal_ip")
	preview, _ := route.Api_user_revert_preview(config, options)
	hidden, ok := User_revert_row_by_title(preview.Rows, "Vandal_H")
	if !ok || !hidden.Hidden || hidden.Reason != "hidden" {
		t.Fatalf("hidden row = %+v, want hidden skip", hidden)
	}

	// include_hidden(권한 보유) 이면 대상이 된다.
	included := options
	included.IncludeHidden = true
	included_preview, _ := route.Api_user_revert_preview(config, included)
	included_row, _ := User_revert_row_by_title(included_preview.Rows, "Vandal_H")
	if included_row.Reason != "" || included_row.Hidden {
		t.Fatalf("included row = %+v, want revert", included_row)
	}

	// 대상 리비전과 현재 내용이 같으면 변경 없음으로 건너뛴다.
	Seed_user_revert_document(t, db, "Vandal_S", "원본 S", []User_revert_seed{
		{id: "1", data: "원본 S", ip: "other_ip", date: "2026-01-01 00:00:00"},
		{id: "2", data: "원본 S", ip: "vandal_ip", date: "2026-01-02 00:00:00"},
	})
	same_preview, _ := route.Api_user_revert_preview(config, options)
	same_row, _ := User_revert_row_by_title(same_preview.Rows, "Vandal_S")
	if !same_row.Same || same_row.Reason != "same" {
		t.Fatalf("same row = %+v, want same skip", same_row)
	}
	result, api_err := route.Api_user_revert_post(config, options)
	if api_err != nil {
		t.Fatalf("run error: %v", api_err)
	}
	for _, title := range result.Reverted {
		if title == "Vandal_S" {
			t.Fatalf("same document reverted = %v", result.Reverted)
		}
	}
}
