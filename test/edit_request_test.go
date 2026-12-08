package test

import (
	"database/sql"
	"net/url"
	"strings"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"
)

func Setup_edit_request_db(t *testing.T) *sql.DB {
	t.Helper()

	db := Setup_rss_db(t, false)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec("insert into alist (name, acl) values ('owner', 'owner')")
	exec("insert into alist (name, acl) values ('reader', 'view')")
	exec("insert into alist (name, acl) values ('reader', 'captcha_pass')")
	exec("insert into alist (name, acl) values ('reader', 'edit_request')")
	exec("insert into user_set (name, id, data) values ('acl', 'admin_ip', 'owner')")
	exec("insert into user_set (name, id, data) values ('acl', 'requester_ip', 'reader')")
	exec("insert into data (title, data) values ('ReqDoc', 'a\nb\nc\nd')")

	return db
}

func Test_Edit_request_flow(t *testing.T) {
	db := Setup_edit_request_db(t)
	defer tool.DB_close(db)

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	requester := tool.Config{IP: "requester_ip", Session: &emptySession{}}

	base_rev := tool.Get_document_revision(db, "ReqDoc")
	if base_rev == "" || base_rev == "0" {
		// Ensure a history row exists for the seeded document.
		if api_err := route.Api_edit_post(admin, "ReqDoc", "a\nb\nc\nd", "", "", ""); api_err != nil {
			t.Fatalf("create base revision: %v", api_err)
		}
		base_rev = tool.Get_document_revision(db, "ReqDoc")
	}

	requested := "a\nb\nc\nD"
	if api_err := route.Api_edit_request_create(requester, "ReqDoc", requested, "request reason", "", base_rev); api_err != nil {
		t.Fatalf("create request: %v", api_err)
	}
	if !tool.Edit_request_pending_exists(db, "ReqDoc") {
		t.Fatal("request was not stored as pending")
	}

	request, ok := tool.Edit_request_get(db, "ReqDoc")
	if !ok || request.Data != requested || request.User != requester.IP || request.Base_rev != base_rev {
		t.Fatalf("stored request = %+v", request)
	}

	// Editing is blocked while a request is pending.
	if api_err := route.Api_edit_post(admin, "ReqDoc", "blocked edit", "", "", ""); api_err == nil || api_err.Code != "edit request pending" {
		t.Fatalf("edit while pending error = %v, want edit request pending", api_err)
	}
	if api_err := route.Api_edit_request_create(requester, "ReqDoc", "another", "again", "", base_rev); api_err == nil || api_err.Code != "already requested" {
		t.Fatalf("second request error = %v, want already requested", api_err)
	}

	// Reviewer approves the request.
	result, api_err := route.Api_edit_request_manage(admin, "ReqDoc", true, "ok")
	if api_err != nil || !result.Saved {
		t.Fatalf("approve = %+v, err %v", result, api_err)
	}
	content, _ := tool.Get_data_content(db, "ReqDoc")
	if content != requested {
		t.Fatalf("content after approve = %q", content)
	}
	if tool.Edit_request_pending_exists(db, "ReqDoc") {
		t.Fatal("pending request remained after approval")
	}

	last_ip := ""
	last_send := ""
	if err := db.QueryRow("select ip, send from history where title = 'ReqDoc' order by id + 0 desc limit 1").Scan(&last_ip, &last_send); err != nil {
		t.Fatalf("latest history: %v", err)
	}
	if last_ip != requester.IP {
		t.Fatalf("history author = %q, want requester %q", last_ip, requester.IP)
	}
	if !strings.Contains(last_send, "request reason") {
		t.Fatalf("history send = %q", last_send)
	}
	if status, _, _, _, requester_name, exists := tool.Edit_request_result_get(db, "ReqDoc"); !exists || status != "approved" || requester_name != requester.IP {
		t.Fatalf("result = %q/%q exists=%v", status, requester_name, exists)
	}
}

func Test_Edit_request_decline_and_new_document(t *testing.T) {
	db := Setup_edit_request_db(t)
	defer tool.DB_close(db)

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	requester := tool.Config{IP: "requester_ip", Session: &emptySession{}}

	if api_err := route.Api_edit_request_create(requester, "NewReqDoc", "new content", "new", "", "0"); api_err != nil {
		t.Fatalf("new document request: %v", api_err)
	}
	result, api_err := route.Api_edit_request_manage(admin, "NewReqDoc", false, "no")
	if api_err != nil || !result.Declined {
		t.Fatalf("decline = %+v, err %v", result, api_err)
	}
	if _, exists := tool.Get_data_content(db, "NewReqDoc"); exists {
		t.Fatal("declined new document request created the document")
	}
	if status, _, reason, _, _, exists := tool.Edit_request_result_get(db, "NewReqDoc"); !exists || status != "rejected" || reason != "no" {
		t.Fatalf("decline result = %q/%q exists=%v", status, reason, exists)
	}

	// A new document request can be approved and creates the document.
	if api_err := route.Api_edit_request_create(requester, "NewReqDoc2", "created content", "create", "", "0"); api_err != nil {
		t.Fatalf("second new document request: %v", api_err)
	}
	result, api_err = route.Api_edit_request_manage(admin, "NewReqDoc2", true, "")
	if api_err != nil || !result.Saved {
		t.Fatalf("approve new document = %+v, err %v", result, api_err)
	}
	content, exists := tool.Get_data_content(db, "NewReqDoc2")
	if !exists || content != "created content" {
		t.Fatalf("created content = %q exists=%v", content, exists)
	}
}

func Test_Edit_request_stale_is_discarded(t *testing.T) {
	db := Setup_edit_request_db(t)
	defer tool.DB_close(db)

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	requester := tool.Config{IP: "requester_ip", Session: &emptySession{}}

	if api_err := route.Api_edit_post(admin, "ReqDoc", "a\nb\nc\nd", "", "", ""); api_err != nil {
		t.Fatalf("create base revision: %v", api_err)
	}
	base_rev := tool.Get_document_revision(db, "ReqDoc")

	if api_err := route.Api_edit_request_create(requester, "ReqDoc", "a\nb\nc\nD", "request", "", base_rev); api_err != nil {
		t.Fatalf("create request: %v", api_err)
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("update data set data = ? where title = 'ReqDoc'"), "a\nB\nc\nd"); err != nil {
			return err
		}
		tool.Do_add_history(tx, "ReqDoc", "a\nB\nc\nd", tool.Get_time(), "other_ip", "", "0", "", "")
		return nil
	}); err != nil {
		t.Fatalf("simulate revision change: %v", err)
	}

	result, api_err := route.Api_edit_request_manage(admin, "ReqDoc", true, "")
	if api_err != nil || !result.Discarded || result.Saved {
		t.Fatalf("stale approve = %+v, err %v", result, api_err)
	}
	if tool.Edit_request_pending_exists(db, "ReqDoc") {
		t.Fatal("stale request was not removed")
	}
	content, _ := tool.Get_data_content(db, "ReqDoc")
	if content != "a\nB\nc\nd" {
		t.Fatalf("stale request changed content: %q", content)
	}
	if status, _, _, _, _, exists := tool.Edit_request_result_get(db, "ReqDoc"); !exists || status != "discarded" {
		t.Fatalf("stale result = %q exists=%v", status, exists)
	}
}

func Test_Edit_request_blocks_move_delete_revert(t *testing.T) {
	db := Setup_edit_request_db(t)
	defer tool.DB_close(db)

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	requester := tool.Config{IP: "requester_ip", Session: &emptySession{}}

	if api_err := route.Api_edit_post(admin, "ReqDoc", "a\nb\nc", "", "", ""); api_err != nil {
		t.Fatalf("create base revision: %v", api_err)
	}
	base_rev := tool.Get_document_revision(db, "ReqDoc")
	if api_err := route.Api_edit_request_create(requester, "ReqDoc", "a\nb\nc\nD", "request", "", base_rev); api_err != nil {
		t.Fatalf("create request: %v", api_err)
	}

	move_values := url.Values{"title": {"MovedDoc"}, "send": {"move"}}
	if _, api_err := route.Api_edit_move_post(admin, "ReqDoc", move_values); api_err == nil || api_err.Code != "edit request pending" {
		t.Fatalf("move error = %v", api_err)
	}
	if api_err := route.Api_edit_delete_post(admin, "ReqDoc", "delete", ""); api_err == nil || api_err.Code != "edit request pending" {
		t.Fatalf("delete error = %v", api_err)
	}
	if api_err := route.Api_edit_revert_post(admin, "ReqDoc", base_rev, "revert", ""); api_err == nil || api_err.Code != "edit request pending" {
		t.Fatalf("revert error = %v", api_err)
	}
}

func Test_Recent_change_edit_request_option(t *testing.T) {
	db := Setup_edit_request_db(t)
	defer tool.DB_close(db)

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	output := route.View_list_recent_change(admin, "normal", "50", "1")
	if !strings.Contains(output, "/recent_edit_request") {
		t.Fatal("recent changes do not link to the edit request list")
	}
}

func Test_Edit_request_views(t *testing.T) {
	db := Setup_edit_request_db(t)
	defer tool.DB_close(db)

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	requester := tool.Config{IP: "requester_ip", Session: &emptySession{}}

	base_rev := tool.Get_document_revision(db, "ReqDoc")

	// Requester sees the request editor instead of the normal editor.
	output := route.View_edit(requester, "ReqDoc", "")
	if !strings.Contains(output, `name="request"`) {
		t.Fatal("request editor did not include the request marker")
	}

	// Submitting the editor creates a request.
	output = route.View_edit_post(requester, "ReqDoc", "a\nb\nc\nD", "view request", "", "", base_rev, "")
	if !strings.Contains(output, "/edit_request_from/ReqDoc") {
		t.Fatalf("request redirect = %q", output)
	}

	// Editing is blocked and redirected to the request status page.
	output = route.View_edit(admin, "ReqDoc", "")
	if !strings.Contains(output, "/edit_request_from/ReqDoc") {
		t.Fatalf("pending edit redirect = %q", output)
	}

	// Reviewer page and requester status page.
	output = route.View_edit_request(admin, "ReqDoc", nil)
	if !strings.Contains(output, "approve") || !strings.Contains(output, "decline") {
		t.Fatal("review page is missing approve/decline")
	}
	output = route.View_edit_request_from(requester, "ReqDoc")
	if !strings.Contains(output, "view request") {
		t.Fatal("requester status page does not show the request")
	}

	// Recent list (manager_view permission).
	output = route.View_recent_edit_request(admin)
	if !strings.Contains(output, "ReqDoc") {
		t.Fatal("recent request list does not show the pending request")
	}
}

func Test_Edit_request_cleanup(t *testing.T) {
	db := Setup_edit_request_db(t)
	defer tool.DB_close(db)

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	requester := tool.Config{IP: "requester_ip", Session: &emptySession{}}

	base_rev := tool.Get_document_revision(db, "ReqDoc")
	if api_err := route.Api_edit_request_create(requester, "ReqDoc", "a\nb\nc\nD", "expire", "", base_rev); api_err != nil {
		t.Fatalf("create request: %v", api_err)
	}

	if _, err := db.Exec("insert into other (name, data, coverage) values ('edit_request_keep_days', '1', '')"); err != nil {
		t.Fatalf("set keep days: %v", err)
	}
	old := time.Now().AddDate(0, 0, -2).Format("2006-01-02 15:04:05")
	if _, err := db.Exec("update data_set set set_data = ? where set_name = 'edit_request_date'", old); err != nil {
		t.Fatalf("age request: %v", err)
	}

	if _, err := tool.Edit_request_cleanup(db); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if tool.Edit_request_pending_exists(db, "ReqDoc") {
		t.Fatal("expired request was not removed")
	}

	_ = admin
}

func Test_Edit_request_permission_hierarchy(t *testing.T) {
	db := Setup_edit_request_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec("insert into alist (name, acl) values ('editor', 'edit')")
	exec("insert into user_set (name, id, data) values ('acl', 'editor_ip', 'editor')")
	exec("insert into alist (name, acl) values ('no_request', 'view')")
	exec("insert into alist (name, acl) values ('no_request', 'captcha_pass')")
	exec("insert into user_set (name, id, data) values ('acl', 'no_request_ip', 'no_request')")

	editor_auth := tool.Get_auth_info(db, "editor_ip")
	if !editor_auth["edit"] || !editor_auth["edit_request"] {
		t.Fatalf("editor permissions = %v, want edit+edit_request", editor_auth)
	}

	reader_auth := tool.Get_auth_info(db, "requester_ip")
	if reader_auth["edit"] || !reader_auth["edit_request"] {
		t.Fatalf("reader permissions = %v, want edit_request without edit", reader_auth)
	}

	config := tool.Config{IP: "no_request_ip", Session: &emptySession{}}
	if api_err := route.Api_edit_request_create(config, "ReqDoc", "a\nb\nc\nD", "no permission", "", ""); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("request without permission error = %v", api_err)
	}
	output := route.View_edit(config, "ReqDoc", "")
	if !strings.Contains(output, tool.Get_language(db, "authority_error", true)) {
		t.Fatal("request editor was shown without the edit_request permission")
	}
}
