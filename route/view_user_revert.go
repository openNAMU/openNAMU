package route

import (
	"database/sql"
	"net/url"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

// View_user_revert renders the bulk user revert tool. The preview step writes
// nothing; the run step requires the target to be typed again.
func View_user_revert(config tool.Config, values url.Values, prefill_user string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "history_manage", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	if values == nil {
		options := User_revert_options_parse(url.Values{})
		if prefill_user != "" {
			options.User = prefill_user
			options.Confirm = prefill_user
		}
		return User_revert_page(db, config, options, nil, nil, "")
	}

	options := User_revert_options_parse(values)
	if values.Get("step") == "run" {
		result, api_err := Api_user_revert_post(config, options)
		if api_err != nil {
			return User_revert_page(db, config, options, nil, nil, api_err.Code)
		}
		return User_revert_page(db, config, options, nil, &result, "")
	}

	preview, api_err := Api_user_revert_preview(config, options)
	if api_err != nil {
		return User_revert_page(db, config, options, nil, nil, api_err.Code)
	}

	return User_revert_page(db, config, options, &preview, nil, "")
}

func User_revert_page(db *sql.DB, config tool.Config, options User_revert_options, preview *Api_user_revert_preview_result, result *Api_user_revert_result, error_code string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	data := `<h2>` + lang("user_revert") + `</h2>`
	data += `<p>` + lang("user_revert_help") + `</p>`
	if error_code != "" {
		data += `<p><strong>` + tool.HTML_escape(User_revert_error_text(db, error_code)) + `</strong></p>`
	}
	data += User_revert_form(db, options)
	if preview != nil {
		data += `<hr class="main_hr">` + User_revert_preview_table(db, config, options, *preview)
	}
	if result != nil {
		data += `<hr class="main_hr">` + User_revert_result_box(db, config, options, *result)
	}

	return data
}

// User_revert_error_text maps an API error code to a user facing message.
func User_revert_error_text(db *sql.DB, error_code string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	switch error_code {
	case "confirm", "user":
		return lang("user_revert_confirm_help")
	case "confirm force":
		return lang("user_revert_confirm_force")
	case "slow edit limit":
		return lang("user_revert_help")
	}

	return error_code
}

func User_revert_form(db *sql.DB, options User_revert_options) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}
	radio := func(name string, value string, checked bool, label string) string {
		is_checked := ""
		if checked {
			is_checked = ` checked`
		}
		return `<label><input type="radio" name="` + name + `" value="` + value + `"` + is_checked + `> ` + label + `</label> `
	}
	checkbox := func(name string, checked bool, label string) string {
		is_checked := ""
		if checked {
			is_checked = ` checked`
		}
		return `<label><input type="checkbox" name="` + name + `" value="1"` + is_checked + `> ` + label + `</label>`
	}
	input := func(name string, value string, size string) string {
		return `<input type="text" name="` + name + `" value="` + tool.HTML_escape(value) + `" size="` + size + `">`
	}

	type_choice := func(name string) string {
		selected := len(options.Types) == 0
		for _, item := range options.Types {
			if item == name {
				selected = true
			}
		}
		return checkbox("types[]", selected, lang(name))
	}
	max_docs := strconv.Itoa(options.MaxDocs)
	if options.MaxDocs == 0 {
		max_docs = "0"
	}

	return `<form method="post" action="/user_revert">
<input type="hidden" name="step" value="preview">
<table class="table">
<tr><th>` + lang("user_revert_target") + `</th><td>` + input("user", options.User, "40") + `</td></tr>
<tr><th>` + lang("user_revert_confirm") + `</th><td>` + input("confirm", options.Confirm, "40") + `</td></tr>
<tr><th></th><td>` + lang("user_revert_confirm_help") + `</td></tr>
<tr><th>` + lang("period") + `</th><td>` + lang("start") + ` ` + input("since", options.Since, "20") + ` ` + lang("end") + ` ` + input("until", options.Until, "20") + ` ` + checkbox("all_time", options.All_time, lang("user_revert_all_time")) + `</td></tr>
<tr><th>` + lang("user_revert_prefix") + `</th><td><textarea name="prefix" rows="2" cols="40">` + tool.HTML_escape(strings.Join(options.Prefix, "\n")) + `</textarea></td></tr>
<tr><th>` + lang("user_revert_exclude_prefix") + `</th><td><textarea name="exclude_prefix" rows="2" cols="40">` + tool.HTML_escape(strings.Join(options.ExcludePrefix, "\n")) + `</textarea></td></tr>
<tr><th>` + lang("user_revert_only_doc") + `</th><td>` + input("only_doc", options.OnlyDoc, "40") + `</td></tr>
<tr><th>` + lang("user_revert_types") + `</th><td>` + type_choice("edit") + type_choice("move") + type_choice("delete") + type_choice("revert") + `</td></tr>
<tr><th>` + lang("user_revert_mode") + `</th><td>` + radio("mode", "before_first", options.Mode == "before_first", lang("user_revert_mode_before_first")) + radio("mode", "before_last", options.Mode == "before_last", lang("user_revert_mode_before_last")) + radio("mode", "keep_latest", options.Mode == "keep_latest", lang("user_revert_mode_keep_latest")) + `</td></tr>
<tr><th>` + lang("user_revert_conflict") + `</th><td>` + radio("conflict", "skip", options.Conflict != "force", lang("user_revert_conflict_skip")) + radio("conflict", "force", options.Conflict == "force", lang("user_revert_conflict_force")) + ` ` + checkbox("confirm_force", options.Confirm_force, lang("user_revert_confirm_force")) + `</td></tr>
<tr><th>` + lang("user_revert_deleted") + `</th><td>` + radio("deleted", "skip", options.Deleted != "restore", lang("user_revert_conflict_skip")) + radio("deleted", "restore", options.Deleted == "restore", lang("user_revert_deleted_restore")) + `</td></tr>
<tr><th>` + lang("user_revert_acl_denied") + `</th><td>` + radio("acl_denied", "skip", options.Acl_denied != "stop", lang("user_revert_conflict_skip")) + radio("acl_denied", "stop", options.Acl_denied == "stop", lang("user_revert_acl_stop")) + ` ` + checkbox("include_hidden", options.IncludeHidden, lang("user_revert_include_hidden")) + `</td></tr>
<tr><th>` + lang("user_revert_max_docs") + `</th><td>` + input("max_docs", max_docs, "6") + ` ` + lang("user_revert_batch_size") + ` ` + input("batch_size", strconv.Itoa(options.BatchSize), "6") + `</td></tr>
<tr><th>` + lang("send") + `</th><td>` + input("send", options.Send, "40") + ` ` + `<button type="submit">` + lang("preview") + `</button></td></tr>
</table>
</form>`
}

// User_revert_hidden_fields echoes the parsed options into a follow-up request.
func User_revert_hidden_fields(options User_revert_options) string {
	hidden := func(name string, value string) string {
		return `<input type="hidden" name="` + name + `" value="` + tool.HTML_escape(value) + `">`
	}

	data := hidden("user", options.User) + hidden("confirm", options.Confirm) + hidden("since", options.Since) + hidden("until", options.Until)
	data += hidden("only_doc", options.OnlyDoc) + hidden("mode", options.Mode) + hidden("conflict", options.Conflict)
	data += hidden("deleted", options.Deleted) + hidden("acl_denied", options.Acl_denied) + hidden("send", options.Send)
	data += hidden("max_docs", strconv.Itoa(options.MaxDocs)) + hidden("batch_size", strconv.Itoa(options.BatchSize))
	data += hidden("cursor", options.Cursor) + hidden("done", strconv.Itoa(options.Done))
	if options.All_time {
		data += hidden("all_time", "1")
	}
	if options.IncludeHidden {
		data += hidden("include_hidden", "1")
	}
	if options.Confirm_force {
		data += hidden("confirm_force", "1")
	}
	for _, prefix := range options.Prefix {
		data += hidden("prefix", prefix)
	}
	for _, prefix := range options.ExcludePrefix {
		data += hidden("exclude_prefix", prefix)
	}
	for _, item := range options.Types {
		data += hidden("types[]", item)
	}

	return data
}

func User_revert_preview_table(db *sql.DB, config tool.Config, options User_revert_options, preview Api_user_revert_preview_result) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	data := `<h3>` + lang("preview") + `</h3>`
	data += `<p>` + lang("user_revert") + `: ` + strconv.Itoa(preview.Total) + ` / ` + lang("user_revert_reverted") + ` ` + strconv.Itoa(preview.Revert) + ` / ` + lang("user_revert_skipped") + ` ` + strconv.Itoa(preview.Skipped) + `</p>`

	if len(preview.Rows) == 0 {
		return data + `<p>` + lang("user_revert_no_target") + `</p>`
	}

	data += `<table class="table"><tr><th>` + lang("document") + `</th><th>` + lang("history") + `</th><th>` + lang("edit") + `</th><th>` + lang("user_revert_column_last_editor") + `</th><th>` + lang("user_revert_column_status") + `</th></tr>`
	for _, row := range preview.Rows {
		data += `<tr><td>` + tool.HTML_escape(row.Title) + `</td><td>` + tool.HTML_escape(row.Current_rev) + ` &rarr; ` + tool.HTML_escape(row.Target_rev) + `</td><td>` + strconv.Itoa(row.Edit_count) + `</td><td>` + tool.HTML_escape(row.Last_editor) + `</td><td>` + User_revert_status_text(db, row.Reason) + `</td></tr>`
	}
	data += `</table>`
	if preview.More {
		data += `<p>` + lang("user_revert_more_rows") + `</p>`
	}

	data += `<form method="post" action="/user_revert">` + User_revert_hidden_fields(options) + `<input type="hidden" name="step" value="run">`
	data += `<p>` + lang("user_revert_confirm_help") + `</p><p><button type="submit">` + lang("user_revert_run") + `</button></p></form>`

	return data
}

// User_revert_status_text renders one preview status label.
func User_revert_status_text(db *sql.DB, reason string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	switch reason {
	case "":
		return lang("user_revert_status_ok")
	case "conflict":
		return lang("user_revert_conflict")
	case "deleted":
		return lang("user_revert_deleted")
	case "acl", "acl stop":
		return lang("user_revert_acl_denied")
	case "hidden":
		return lang("hide")
	case "created":
		return lang("user_revert_status_created")
	case "same":
		return lang("user_revert_status_same")
	}

	return reason
}

func User_revert_result_box(db *sql.DB, config tool.Config, options User_revert_options, result Api_user_revert_result) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	data := `<h3>` + lang("user_revert_result") + `</h3>`
	data += `<p>` + lang("user_revert_reverted") + ` ` + strconv.Itoa(len(result.Reverted)) + ` / ` + lang("user_revert_skipped") + ` ` + strconv.Itoa(len(result.Skipped)) + ` / ` + lang("user_revert_failed") + ` ` + strconv.Itoa(len(result.Failed)) + `</p>`
	if result.Stopped {
		data += `<p>` + lang("user_revert_acl_stop") + `</p>`
	}
	for _, title := range result.Reverted {
		data += `<p>` + tool.HTML_escape(title) + `</p>`
	}
	for _, row := range result.Skipped {
		data += `<p>` + tool.HTML_escape(row.Title) + ` (` + User_revert_status_text(db, row.Reason) + `)</p>`
	}
	for _, row := range result.Failed {
		data += `<p>` + tool.HTML_escape(row.Title) + ` (` + lang("user_revert_failed") + `: ` + tool.HTML_escape(row.Reason) + `)</p>`
	}

	if result.More && !result.Stopped {
		next := options
		next.Cursor = result.Cursor
		next.Done = result.Done
		data += `<hr class="main_hr"><form method="post" action="/user_revert">` + User_revert_hidden_fields(next) + `<input type="hidden" name="step" value="run">`
		data += `<p><button type="submit">` + lang("user_revert_continue") + `</button></p></form>`
	}

	return data
}
