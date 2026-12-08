package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

const edit_auto_merge_setting = "edit_auto_merge"

// Edit_auto_merge_enabled reports whether non-overlapping line edits are merged
// instead of rejected with "edit conflict".
func Edit_auto_merge_enabled(db *sql.DB) bool {
	return tool.Get_setting_value_exact(db, edit_auto_merge_setting, "", "1") != "0"
}

// Api_edit_post_result is the web-edit outcome. Saved is a normal commit;
// Merged carries a merge preview; Conflict carries the texts needed by the
// conflict page. The caller decides whether to save a merged result.
type Api_edit_post_result struct {
	Saved           bool
	Merged          bool
	Conflict        bool
	Conflict_reason string
	Base_rev        string
	Current_rev     string
	Base            string
	Current         string
	Mine            string
	Merged_data     string
}

func Edit_post_content_validation_error(db *sql.DB, config tool.Config, doc_name string, data string, send string, agree string) string {
	if !tool.Do_edit_filter(db, config, doc_name, data) {
		return "edit filter (content)"
	}
	if !tool.Do_edit_filter(db, config, doc_name, send) {
		return "edit filter (send)"
	}
	if !tool.Do_edit_send_require_check(db, config, send) {
		return "send require"
	}
	if !tool.Do_edit_text_checkbox_check(db, config, agree) {
		return "checkbox check require"
	}
	if !tool.Do_edit_max_length_check(db, config, data) {
		return "overflow max length"
	}
	return ""
}

// Edit_post_validate performs the checks that do not depend on the commit-time
// revision. Both the strict API and the web merge path share it.
func Edit_post_validate(db *sql.DB, config tool.Config, doc_name string, data string, send string, agree string) *tool.Api_error {
	current_revision := tool.Get_document_revision(db, doc_name)

	if doc_name == "" {
		return tool.Api_error_general("empty title")
	}
	if !tool.Do_title_length_check(db, doc_name, "document") {
		return tool.Api_error_general("title length")
	}
	if !tool.Check_acl(db, doc_name, "", "document_edit", config.IP) {
		return tool.Api_error_general("permission denied")
	}
	if current_revision == "0" && !tool.Check_acl(db, doc_name, "", "document_make_acl", config.IP) {
		return tool.Api_error_general("permission denied")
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
	return nil
}

func Edit_post_normalize(db *sql.DB, data string) string {
	data = strings.ReplaceAll(data, "\r", "")
	return tool.Do_edit_replace(db, data)
}

func Edit_post_after_save(db *sql.DB, config tool.Config, doc_name string, data string) {
	tool.Search_index_sync(db, doc_name)
	tool.Do_watchlist_alarm_send(db, config, doc_name)
	tool.Event_notice_milestone_safe(db, config.IP, "edit", tool.Str_to_int(tool.Get_history_count(db, config.IP)))
	markup.Get_render(db, doc_name, data, "backlink")
	Notify_indexnow(db, doc_name)
}

// Edit_text_is_redirect reports whether the first non-empty line is a redirect.
func Edit_text_is_redirect(data string) bool {
	for _, line := range strings.Split(strings.ReplaceAll(data, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		return strings.HasPrefix(lower, "#redirect ") || strings.HasPrefix(lower, "#넘겨주기 ")
	}
	return false
}

// Api_edit_post keeps the strict optimistic-concurrency behavior used by the
// JSON API and existing callers.
func Api_edit_post(config tool.Config, doc_name string, data string, send string, agree string, expected_revision string) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if tool.Edit_request_pending_exists(db, doc_name) {
		return tool.Api_error_general("edit request pending")
	}

	date := tool.Get_time()
	data = Edit_post_normalize(db, data)

	if api_err := Edit_post_validate(db, config, doc_name, data, send, agree); api_err != nil {
		return api_err
	}

	backlink_mutex.Lock()
	defer backlink_mutex.Unlock()

	current_revision := tool.Get_document_revision(db, doc_name)
	if expected_revision != "" && expected_revision != current_revision {
		return tool.Api_error_general("edit conflict")
	}

	old_data := ""
	tool.QueryRow_DB(db, `select data from data where title = ?`, []any{&old_data}, doc_name)
	length := tool.Get_edit_length_diff(old_data, data)

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change(`delete from data where title = ?`), doc_name); err != nil {
			return err
		}
		if _, err := tx.Exec(tool.DB_change(`insert into data (title, data) values (?, ?)`), doc_name, data); err != nil {
			return err
		}
		tool.Do_add_history(tx, doc_name, data, date, config.IP, send, length, "", "")
		return nil
	}); err != nil {
		panic(err)
	}

	Edit_post_after_save(db, config, doc_name, data)
	return nil
}

// Api_edit_post_with_merge is the web edit path. On a stale revision it tries a
// conservative line-based 3-way merge and returns a preview instead of saving;
// the caller must ask the user to approve the merged text.
func Api_edit_post_with_merge(config tool.Config, doc_name string, data string, send string, agree string, expected_revision string, merge_note string) (Api_edit_post_result, *tool.Api_error) {
	result := Api_edit_post_result{}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if tool.Edit_request_pending_exists(db, doc_name) {
		return result, tool.Api_error_general("edit request pending")
	}

	date := tool.Get_time()
	data = Edit_post_normalize(db, data)

	if api_err := Edit_post_validate(db, config, doc_name, data, send, agree); api_err != nil {
		return result, api_err
	}

	backlink_mutex.Lock()
	defer backlink_mutex.Unlock()

	current_revision := tool.Get_document_revision(db, doc_name)
	current_data := ""
	current_exists := tool.QueryRow_DB(db, `select data from data where title = ?`, []any{&current_data}, doc_name)

	if expected_revision == "" || expected_revision == current_revision {
		saved_send := send
		if merge_note != "" {
			if saved_send != "" {
				saved_send += " (" + merge_note + ")"
			} else {
				saved_send = "(" + merge_note + ")"
			}
		}
		length := tool.Get_edit_length_diff(current_data, data)
		if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
			if _, err := tx.Exec(tool.DB_change(`delete from data where title = ?`), doc_name); err != nil {
				return err
			}
			if _, err := tx.Exec(tool.DB_change(`insert into data (title, data) values (?, ?)`), doc_name, data); err != nil {
				return err
			}
			tool.Do_add_history(tx, doc_name, data, date, config.IP, saved_send, length, "", "")
			return nil
		}); err != nil {
			panic(err)
		}
		Edit_post_after_save(db, config, doc_name, data)
		result.Saved = true
		return result, nil
	}

	result.Conflict = true
	result.Base_rev = expected_revision
	result.Current_rev = current_revision
	result.Current = current_data
	result.Mine = data

	if current_revision == "0" || !current_exists {
		result.Conflict_reason = "document changed"
		return result, nil
	}

	base_data, base_hide, base_exists := tool.Get_history_content(db, doc_name, expected_revision)
	if !base_exists {
		result.Conflict_reason = "base revision unavailable"
		return result, nil
	}
	if base_hide != "" {
		// Do not expose a hidden revision in the conflict page.
		result.Conflict_reason = "base revision is hidden"
		return result, nil
	}
	result.Base = base_data

	if !Edit_auto_merge_enabled(db) {
		result.Conflict_reason = "auto merge is disabled"
		return result, nil
	}
	if Edit_text_is_redirect(base_data) || Edit_text_is_redirect(current_data) || Edit_text_is_redirect(data) {
		result.Conflict_reason = "redirect document"
		return result, nil
	}

	merged, ok := tool.Edit_merge_lines(base_data, current_data, data)
	if !ok {
		result.Conflict_reason = "overlapping changes"
		return result, nil
	}
	if !tool.Do_edit_max_length_check(db, config, merged) {
		result.Conflict_reason = "merged content is too long"
		return result, nil
	}
	if !tool.Do_edit_filter(db, config, doc_name, merged) {
		result.Conflict_reason = "merged content was rejected by the edit filter"
		return result, nil
	}

	result.Merged = true
	result.Merged_data = merged
	result.Conflict_reason = ""
	return result, nil
}
