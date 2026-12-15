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

func Setup_bbs_bulk_board(t *testing.T, db *sql.DB) {
	t.Helper()

	Seed_bbs_identifier_board(t, db, "7", "Bulk board", "comment", 0)
	for _, code := range []string{"1", "2", "3"} {
		Seed_bbs_identifier_post(t, db, "7", code, "other_ip")
	}
	if _, err := db.Exec(
		"insert into bbs_data (set_name, set_code, set_id, set_data) values ('pinned', '3', '7', 'O')",
	); err != nil {
		t.Fatalf("seed pinned: %v", err)
	}
}

func Bbs_bulk_value(t *testing.T, db *sql.DB, code string, name string) string {
	t.Helper()

	value := ""
	tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = ? and set_id = '7' and set_code = ?",
		[]any{&value},
		name,
		code,
	)

	return value
}

func Bbs_bulk_post_exists(t *testing.T, db *sql.DB, code string) bool {
	t.Helper()

	return tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'title' and set_id = '7' and set_code = ?",
		[]any{new(string)},
		code,
	)
}

func Test_bbs_bulk_preview_and_run(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_bulk_board(t, db)

	config := Identifier_config("admin_ip")
	options := route.Bbs_bulk_options_parse("7", url.Values{
		"action": {"close"},
		"code":   {"1", "2"},
	})
	preview, api_err := route.Api_bbs_bulk_preview(config, options)
	if api_err != nil {
		t.Fatalf("preview: %v", api_err)
	}
	if preview.Runnable != 2 || len(preview.Rows) != 2 {
		t.Fatalf("preview = %+v", preview)
	}

	result, api_err := route.Api_bbs_bulk_post(config, options)
	if api_err != nil {
		t.Fatalf("run: %v", api_err)
	}
	if len(result.Changed) != 2 {
		t.Fatalf("changed = %v", result.Changed)
	}
	for _, code := range []string{"1", "2"} {
		if got := Bbs_bulk_value(t, db, code, "prefix"); got != "닫힘" {
			t.Fatalf("post %s prefix = %q", code, got)
		}
	}

	again, api_err := route.Api_bbs_bulk_post(config, options)
	if api_err != nil || len(again.Changed) != 0 || len(again.Skipped) != 2 {
		t.Fatalf("second run = %+v err %v", again, api_err)
	}

	open_options := route.Bbs_bulk_options_parse("7", url.Values{"action": {"open"}, "code": {"1", "2"}})
	if _, api_err := route.Api_bbs_bulk_post(config, open_options); api_err != nil {
		t.Fatalf("open: %v", api_err)
	}
	if got := Bbs_bulk_value(t, db, "1", "prefix"); got != "" {
		t.Fatalf("opened prefix = %q", got)
	}
}

func Test_bbs_bulk_rename_and_flags(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_bulk_board(t, db)
	config := Identifier_config("admin_ip")

	rename := route.Bbs_bulk_options_parse("7", url.Values{
		"action":       {"rename"},
		"code":         {"1", "2"},
		"title_prefix": {"[공지] "},
		"replace_from": {""},
		"replace_to":   {""},
	})
	if _, api_err := route.Api_bbs_bulk_post(config, rename); api_err != nil {
		t.Fatalf("rename: %v", api_err)
	}
	title := ""
	tool.Query_row_DB(db, "select set_data from bbs_data where set_name = 'title' and set_id = '7' and set_code = '1'", []any{&title})
	if title != "[공지] identifier test post" {
		t.Fatalf("renamed title = %q", title)
	}

	replace := route.Bbs_bulk_options_parse("7", url.Values{
		"action":       {"rename"},
		"code":         {"1"},
		"replace_from": {"post"},
		"replace_to":   {"글"},
	})
	if _, api_err := route.Api_bbs_bulk_post(config, replace); api_err != nil {
		t.Fatalf("replace: %v", api_err)
	}
	tool.Query_row_DB(db, "select set_data from bbs_data where set_name = 'title' and set_id = '7' and set_code = '1'", []any{&title})
	if title != "[공지] identifier test 글" {
		t.Fatalf("replaced title = %q", title)
	}

	blind := route.Bbs_bulk_options_parse("7", url.Values{"action": {"blind"}, "code": {"2"}})
	if _, api_err := route.Api_bbs_bulk_post(config, blind); api_err != nil {
		t.Fatalf("blind: %v", api_err)
	}
	if got := Bbs_bulk_value(t, db, "2", "blind"); got != "O" {
		t.Fatalf("blind = %q", got)
	}

	unpin := route.Bbs_bulk_options_parse("7", url.Values{"action": {"unpin"}, "code": {"3"}})
	if _, api_err := route.Api_bbs_bulk_post(config, unpin); api_err != nil {
		t.Fatalf("unpin: %v", api_err)
	}
	if got := Bbs_bulk_value(t, db, "3", "pinned"); got != "" {
		t.Fatalf("pinned = %q", got)
	}
}

func Test_bbs_bulk_delete_confirm_and_limits(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_bulk_board(t, db)
	config := Identifier_config("admin_ip")

	bad := route.Bbs_bulk_options_parse("7", url.Values{"action": {"delete"}, "code": {"1", "2"}, "confirm": {"1"}})
	if _, api_err := route.Api_bbs_bulk_post(config, bad); api_err == nil {
		t.Fatalf("delete with wrong confirm must fail")
	}
	if !Bbs_bulk_post_exists(t, db, "1") || !Bbs_bulk_post_exists(t, db, "2") {
		t.Fatalf("posts deleted despite confirm mismatch")
	}

	good := route.Bbs_bulk_options_parse("7", url.Values{"action": {"delete"}, "code": {"1", "2"}, "confirm": {"2"}})
	result, api_err := route.Api_bbs_bulk_post(config, good)
	if api_err != nil {
		t.Fatalf("delete: %v", api_err)
	}
	if len(result.Deleted) != 2 || Bbs_bulk_post_exists(t, db, "1") || Bbs_bulk_post_exists(t, db, "2") {
		t.Fatalf("delete result = %+v", result)
	}

	missing := route.Bbs_bulk_options_parse("7", url.Values{"action": {"close"}, "code": {"3", "99"}})
	preview, api_err := route.Api_bbs_bulk_preview(config, missing)
	if api_err != nil {
		t.Fatalf("preview missing: %v", api_err)
	}
	if preview.Skipped != 1 || preview.Runnable != 1 {
		t.Fatalf("missing preview = %+v", preview)
	}

	too_many := map[string][]string{"action": {"close"}}
	codes := []string{}
	for index := 1; index <= 101; index++ {
		codes = append(codes, strconv.Itoa(index))
	}
	too_many["code"] = codes
	if _, api_err := route.Api_bbs_bulk_preview(config, route.Bbs_bulk_options_parse("7", url.Values(too_many))); api_err == nil {
		t.Fatalf("over the limit must be rejected")
	}
}

func Test_bbs_bulk_permissions(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Setup_bbs_bulk_board(t, db)

	regular := Identifier_config("regular_ip")
	for _, action := range []string{"close", "rename", "pin", "blind", "delete"} {
		values := url.Values{"action": {action}, "code": {"1"}, "confirm": {"1"}}
		if action == "rename" {
			values.Set("title_prefix", "x")
		}
		if _, api_err := route.Api_bbs_bulk_post(regular, route.Bbs_bulk_options_parse("7", values)); api_err == nil {
			t.Fatalf("action %s must be rejected", action)
		}
	}

	if page := route.View_bbs_bulk(regular, "7", nil); page == "" || strings.Contains(page, `name="code"`) {
		t.Fatalf("regular user must not see the bulk form")
	}
}
