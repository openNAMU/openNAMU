package test

import (
	"strconv"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_Api_bbs_w_comment_page_preserves_offset(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)

	const board_id = "43"
	Bbs_comment_seed_board(db, t, board_id, "1", "topic", "admin_ip")
	for comment_number := 1; comment_number <= 52; comment_number++ {
		Bbs_comment_seed_parent(db, t, board_id, "1", strconv.Itoa(comment_number), "admin_ip")
	}

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	page := route.Api_bbs_w_comment_page(config, board_id+"-1", true, "around", 2)
	comments := page.Data
	if page.Response != tool.Api_status_ok || len(comments) != 2 {
		t.Fatalf("page 2 = response %v, count %d; want ok and 2 comments", page.Response, len(comments))
	}
	if comments[0]["code"] != "51" || comments[1]["code"] != "52" {
		t.Fatalf("page 2 comment codes = %q, %q; want 51, 52", comments[0]["code"], comments[1]["code"])
	}
}

func Test_Api_bbs_w_comment_traversal_preserves_nested_branch_order(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)

	const board_id = "44"
	Bbs_comment_seed_board(db, t, board_id, "1", "topic", "admin_ip")
	for _, comment := range []struct {
		parent_id   string
		parent_code string
		code        string
	}{
		{parent_id: board_id, parent_code: "1", code: "1"},
		{parent_id: board_id, parent_code: "1", code: "2"},
		{parent_id: board_id + "-1", parent_code: "1", code: "1"},
		{parent_id: board_id + "-1", parent_code: "1", code: "2"},
		{parent_id: board_id + "-1-1", parent_code: "1", code: "1"},
		{parent_id: board_id + "-1-1", parent_code: "2", code: "1"},
		{parent_id: board_id + "-1", parent_code: "2", code: "1"},
		{parent_id: board_id + "-1", parent_code: "2", code: "2"},
		{parent_id: board_id + "-1-2", parent_code: "2", code: "1"},
	} {
		Bbs_comment_seed_parent(db, t, comment.parent_id, comment.parent_code, comment.code, "admin_ip")
	}
	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values ('blind', '1', ?, 'O')`, board_id+"-1-1-1"); err != nil {
		t.Fatalf("seed blind nested comment: %v", err)
	}

	config := tool.Config{IP: "unprivileged_ip", Session: &emptySession{}}
	result := route.Api_bbs_w_comment_all(config, board_id+"-1", true, "around")
	comments := result.Data
	if result.Response != tool.Api_status_ok || len(comments) != 9 {
		t.Fatalf("nested comments = response %v, count %d; want ok and 9 comments", result.Response, len(comments))
	}
	want := []struct {
		id   string
		code string
	}{
		{id: board_id + "-1", code: "1"},
		{id: board_id + "-1-1", code: "1"},
		{id: board_id + "-1-1-1", code: "1"},
		{id: board_id + "-1-1", code: "2"},
		{id: board_id + "-1-1-2", code: "1"},
		{id: board_id + "-1", code: "2"},
		{id: board_id + "-1-2", code: "1"},
		{id: board_id + "-1-2", code: "2"},
		{id: board_id + "-1-2-2", code: "1"},
	}
	for index, expected := range want {
		if comments[index]["id"] != expected.id || comments[index]["code"] != expected.code {
			t.Errorf("comment %d = id %q code %q, want id %q code %q", index, comments[index]["id"], comments[index]["code"], expected.id, expected.code)
		}
	}
	if comments[2]["comment"] != "" {
		t.Errorf("blind nested comment content = %q, want empty for non-manager", comments[2]["comment"])
	}
}

func Test_Api_bbs_w_comment_traversal_is_depth_first(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)

	const board_id = "42"
	Bbs_comment_seed_board(db, t, board_id, "1", "topic", "admin_ip")
	Bbs_comment_seed_parent(db, t, board_id, "1", "1", "admin_ip")
	Bbs_comment_seed_parent(db, t, board_id+"-1", "1", "1", "admin_ip")
	Bbs_comment_seed_parent(db, t, board_id, "1", "2", "admin_ip")

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	one := route.Api_bbs_w_comment_one(config, true, "", board_id+"-1-1")
	one_comments := one.Data
	if one.Response != tool.Api_status_ok || len(one_comments) != 1 || one_comments[0]["code"] != "1" {
		t.Fatalf("single-comment API = response %v, count %d; want one comment with code 1", one.Response, len(one_comments))
	}

	result := route.Api_bbs_w_comment_all(config, board_id+"-1", true, "around")
	if result.Response != tool.Api_status_ok {
		t.Fatalf("Api_bbs_w_comment_all response = %v, want ok", result.Response)
	}
	comments := result.Data
	if len(comments) != 3 {
		t.Fatalf("Api_bbs_w_comment_all data = %v, want 3 comments", result.Data)
	}
	want := []struct {
		id   string
		code string
	}{
		{id: board_id + "-1", code: "1"},
		{id: board_id + "-1-1", code: "1"},
		{id: board_id + "-1", code: "2"},
	}
	for index, expected := range want {
		if comments[index]["id"] != expected.id || comments[index]["code"] != expected.code {
			t.Errorf("comment %d = id %q code %q, want id %q code %q", index, comments[index]["id"], comments[index]["code"], expected.id, expected.code)
		}
	}

	page := route.Api_bbs_w_comment_page(config, board_id+"-1", true, "around", 1)
	page_comments := page.Data
	if page.Response != tool.Api_status_ok || len(page_comments) != len(want) {
		t.Fatalf("Api_bbs_w_comment_page = response %v, count %d; want ok and 3 comments", page.Response, len(page_comments))
	}
	for index, expected := range want {
		if page_comments[index]["id"] != expected.id || page_comments[index]["code"] != expected.code {
			t.Errorf("page comment %d = id %q code %q, want id %q code %q", index, page_comments[index]["id"], page_comments[index]["code"], expected.id, expected.code)
		}
	}

	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values ('pinned', '1', ?, '1')`, board_id+"-1"); err != nil {
		t.Fatalf("seed pinned comment: %v", err)
	}
	pinned_comments := route.Api_bbs_w_comment_pinned_data(config, board_id, "1")
	if len(pinned_comments) != 1 || pinned_comments[0]["code"] != "1" {
		t.Fatalf("pinned comments = %v, want comment code 1", pinned_comments)
	}

	if _, err := db.Exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values ('bbs_view_acl', '', ?, 'owner')`, board_id); err != nil {
		t.Fatalf("seed board view ACL: %v", err)
	}
	denied_config := tool.Config{IP: "unprivileged_ip", Session: &emptySession{}}
	denied_one := route.Api_bbs_w_comment_one(denied_config, false, "around", board_id+"-1")
	if denied_one.Response != tool.Api_status_require_auth {
		t.Errorf("unauthorized comment response = %v, want require auth", denied_one.Response)
	}
	denied_all := route.Api_bbs_w_comment_all(denied_config, board_id+"-1", false, "around")
	if denied_all.Response != tool.Api_status_ok || len(denied_all.Data) != 0 {
		t.Errorf("unauthorized all-comments response = %v, count %d; want legacy ok with an empty slice", denied_all.Response, len(denied_all.Data))
	}
	denied_page := route.Api_bbs_w_comment_page(denied_config, board_id+"-1", false, "around", 1)
	if denied_page.Response != tool.Api_status_ok || len(denied_page.Data) != 0 {
		t.Errorf("unauthorized comment page response = %v, count %d; want ok with an empty slice", denied_page.Response, len(denied_page.Data))
	}
}
