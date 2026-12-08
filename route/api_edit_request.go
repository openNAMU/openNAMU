package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

// Api_edit_request_manage_result is the outcome of approving a request.
// Conflict carries the texts for the reviewer's manual merge page.
type Api_edit_request_manage_result struct {
	Saved       bool
	Declined    bool
	Discarded   bool
	Base_rev    string
	Current_rev string
}

// Edit_request_can_review reports whether the requester may review this
// document's edit request.
func Edit_request_can_review(db *sql.DB, config tool.Config, doc_name string) bool {
	if tool.Get_document_revision(db, doc_name) == "0" {
		return tool.Check_acl(db, doc_name, "", "document_make_acl", config.IP)
	}
	return tool.Check_acl(db, doc_name, "", "document_edit", config.IP)
}

// Edit_request_notify_watchers sends a pending-request alarm to watchlist users.
func Edit_request_notify_watchers(db *sql.DB, config tool.Config, doc_name string) {
	rows := tool.Query_DB(
		db,
		"select id from user_set where name = 'watchlist' and data = ?",
		doc_name,
	)
	defer rows.Close()

	link := `<a href="/edit_request_from/` + tool.Url_parser(doc_name) + `">` + tool.HTML_escape(doc_name) + `</a>`
	for rows.Next() {
		user_name := ""
		if rows.Scan(&user_name) != nil || user_name == "" {
			continue
		}
		tool.Send_alarm(db, config.IP, user_name, link)
	}
}

func Edit_request_notify_requester(db *sql.DB, config tool.Config, doc_name string, requester string, result_key string) {
	if requester == "" || requester == config.IP {
		return
	}
	data := `<a href="/w/` + tool.Url_parser(doc_name) + `">` + tool.HTML_escape(doc_name) + `</a> ` +
		tool.Get_language(db, result_key, true)
	tool.Send_alarm(db, config.IP, requester, data)
}

// Api_edit_request_create stores a pending edit request.
func Api_edit_request_create(config tool.Config, doc_name string, data string, send string, agree string, base_rev string) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	data = Edit_post_normalize(db, data)

	if doc_name == "" {
		return tool.Api_error_general("empty title")
	}
	if !tool.Do_title_length_check(db, doc_name, "document") {
		return tool.Api_error_general("title length")
	}
	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if !tool.Check_permission(db, "edit_request", config.IP) {
		return tool.Api_error_require_auth("")
	}

	current_rev := tool.Get_document_revision(db, doc_name)
	if current_rev != "0" && tool.Check_acl(db, doc_name, "", "document_edit", config.IP) {
		return tool.Api_error_general("permission denied")
	}
	if current_rev == "0" && tool.Check_acl(db, doc_name, "", "document_make_acl", config.IP) {
		return tool.Api_error_general("permission denied")
	}
	if tool.Edit_request_pending_exists(db, doc_name) {
		return tool.Api_error_general("already requested")
	}

	if !tool.Check_edit_time(db, config.IP) {
		return tool.Api_error_general("edit time")
	}
	if !tool.Do_edit_slow_check(db, config, "edit") {
		return tool.Api_error_general("slow edit limit")
	}
	if !tool.Check_daily_limit(db, config.IP, "edit") {
		return tool.Api_error_general("daily limit")
	}
	if error_name := Edit_post_content_validation_error(db, config, doc_name, data, send, agree); error_name != "" {
		return tool.Api_error_general(error_name)
	}

	base := strings.TrimSpace(base_rev)
	if base != "" && base != "0" && base != current_rev {
		// The user edited a revision that is no longer current. Do not store a
		// stale request; ask them to reload and request again.
		return tool.Api_error_general("edit conflict")
	}
	base = current_rev

	old_data, _ := tool.Get_data_content(db, doc_name)
	if err := tool.Edit_request_save(db, doc_name, base, data, config.IP, tool.Get_time(), send, tool.Get_edit_length_diff(old_data, data)); err != nil {
		panic(err)
	}

	Edit_request_notify_watchers(db, config, doc_name)
	tool.Do_insert_auth_history(db, config.IP, "edit_request_create ("+doc_name+")")

	return nil
}

// Edit_request_apply commits the approved content with the requester as the
// history author. It bypasses the pending-request edit guard by design.
func Edit_request_apply(db *sql.DB, config tool.Config, doc_name string, data string, requester string, send string) {
	date := tool.Get_time()
	old_data, _ := tool.Get_data_content(db, doc_name)
	length := tool.Get_edit_length_diff(old_data, data)

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from data where title = ?"), doc_name); err != nil {
			return err
		}
		if _, err := tx.Exec(tool.DB_change("insert into data (title, data) values (?, ?)"), doc_name, data); err != nil {
			return err
		}
		tool.Do_add_history(tx, doc_name, data, date, requester, send, length, "", "")
		return nil
	}); err != nil {
		panic(err)
	}

	Edit_post_after_save(db, config, doc_name, data)
}

// Api_edit_request_manage approves or declines the pending request. If the
// document revision changed (for example through a path that bypassed the edit
// guard), the request is discarded instead of merged.
func Api_edit_request_manage(config tool.Config, doc_name string, approve bool, reason string) (Api_edit_request_manage_result, *tool.Api_error) {
	result := Api_edit_request_manage_result{}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	request, exists := tool.Edit_request_get(db, doc_name)
	if !exists {
		return result, tool.Api_error_not_exist("")
	}
	if !Edit_request_can_review(db, config, doc_name) {
		return result, tool.Api_error_require_auth("")
	}

	current_rev := tool.Get_document_revision(db, doc_name)
	result.Base_rev = request.Base_rev
	result.Current_rev = current_rev

	if !approve {
		tool.Edit_request_delete_pending(db, doc_name)
		tool.Edit_request_result_save(db, doc_name, "rejected", reason, config.IP, request.User, tool.Get_time())
		tool.Do_insert_auth_history(db, config.IP, "edit_request_decline ("+doc_name+")")
		Edit_request_notify_requester(db, config, doc_name, request.User, "edit_request_rejected")
		result.Declined = true
		return result, nil
	}

	if tool.Edit_request_is_stale(db, request) {
		tool.Edit_request_discard(db, request)
		tool.Do_insert_auth_history(db, config.IP, "edit_request_discard ("+doc_name+")")
		result.Discarded = true
		return result, nil
	}

	if !tool.Do_edit_max_length_check(db, config, request.Data) || !tool.Do_edit_filter(db, config, doc_name, request.Data) {
		return result, tool.Api_error_general("merged content rejected")
	}

	send := request.Send
	approve_note := tool.Get_language(db, "edit_request_approved", true)
	if send != "" {
		send += " (" + approve_note + ")"
	} else {
		send = "(" + approve_note + ")"
	}

	Edit_request_apply(db, config, doc_name, request.Data, request.User, send)
	tool.Edit_request_delete_pending(db, doc_name)
	tool.Edit_request_result_save(db, doc_name, "approved", reason, config.IP, request.User, tool.Get_time())
	tool.Do_insert_auth_history(db, config.IP, "edit_request_approve ("+doc_name+")")
	Edit_request_notify_requester(db, config, doc_name, request.User, "edit_request_approved")

	result.Saved = true
	return result, nil
}

// Api_edit_request_get returns the pending request for its owner or a reviewer.
func Api_edit_request_get(config tool.Config, doc_name string) (tool.Edit_request_data, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	request, exists := tool.Edit_request_get(db, doc_name)
	if !exists {
		return tool.Edit_request_data{}, tool.Api_error_not_exist("")
	}
	if tool.Edit_request_is_stale(db, request) {
		tool.Edit_request_discard(db, request)
		return tool.Edit_request_data{}, tool.Api_error_not_exist("")
	}
	if request.User != config.IP && !Edit_request_can_review(db, config, doc_name) {
		return tool.Edit_request_data{}, tool.Api_error_require_auth("")
	}
	return request, nil
}

// Api_edit_request_list returns pending requests for the review list.
func Api_edit_request_list(config tool.Config) ([]tool.Edit_request_data, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "manager_view", config.IP) {
		return []tool.Edit_request_data{}, tool.Api_error_require_auth("")
	}
	return tool.Edit_request_list(db), nil
}
