package route

import (
	"database/sql"
	"net/url"
	"strconv"

	"opennamu/route/tool"
)

// View_bbs_bulk renders the board bulk management screen: options, a
// read-only preview, and the result of one run.
func View_bbs_bulk(config tool.Config, set_id string, values url.Values) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if set_id == "" {
		return tool.Get_error_page(db, config, "error")
	}
	if !Bbs_bulk_any_permission(db, config, set_id) {
		return tool.Get_error_page(db, config, "auth")
	}
	board_name := ""
	if !tool.QueryRow_DB(db, "select set_data from bbs_set where set_id = ? and set_name = 'bbs_name'", []any{&board_name}, set_id) {
		return tool.Get_error_page(db, config, "bbs not exist")
	}

	options := Bbs_bulk_options_parse(set_id, url.Values{})
	var preview *Bbs_bulk_preview_result
	var result *Api_bbs_bulk_post_result
	error_code := ""

	if values != nil {
		options = Bbs_bulk_options_parse(set_id, values)
		if values.Get("run") != "" {
			run_result, api_err := Api_bbs_bulk_post(config, options)
			if api_err != nil {
				error_code = api_err.Code
			} else {
				result = &run_result
			}
		} else {
			preview_result, api_err := Api_bbs_bulk_preview(config, options)
			if api_err != nil {
				error_code = api_err.Code
			} else {
				preview = &preview_result
			}
		}
	}

	return Bbs_bulk_page(db, config, options, board_name, preview, result, error_code)
}

// Bbs_bulk_any_permission reports whether the requester may use the tool.
func Bbs_bulk_any_permission(db *sql.DB, config tool.Config, set_id string) bool {
	if tool.Check_permission(db, "bbs_post_manage", config.IP) || tool.Check_permission(db, "bbs_pin", config.IP) {
		return true
	}
	if tool.Check_permission(db, "bbs_delete", config.IP) {
		return true
	}

	return set_id == report_bbs_id && tool.Check_permission(db, "bbs_manage", config.IP)
}

func Bbs_bulk_page(db *sql.DB, config tool.Config, options Bbs_bulk_options, board_name string, preview *Bbs_bulk_preview_result, result *Api_bbs_bulk_post_result, error_code string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	data := `<h2>` + lang("bbs_bulk") + `</h2>`
	data += `<p><a href="/bbs/in/` + tool.Url_parser(options.Set_id) + `">` + tool.HTML_escape(board_name) + `</a></p>`
	if error_code != "" {
		data += `<p><strong>` + tool.HTML_escape(Bbs_bulk_error_text(db, error_code)) + `</strong></p>`
	}

	data += Bbs_bulk_form(db, config, options)
	if preview != nil {
		data += `<hr class="main_hr">` + Bbs_bulk_preview_table(db, options, *preview)
	}
	if result != nil {
		data += `<hr class="main_hr">` + Bbs_bulk_result_box(db, *result)
	}

	return data
}

func Bbs_bulk_error_text(db *sql.DB, error_code string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	switch error_code {
	case "bbs bulk empty":
		return lang("bbs_bulk_empty")
	case "bbs bulk too many":
		return lang("bbs_bulk_too_many") + " " + strconv.Itoa(bbs_bulk_max_post)
	case "bbs bulk action":
		return lang("bbs_bulk_action")
	case "bbs bulk confirm":
		return lang("bbs_bulk_confirm_error")
	case "bbs bulk rename empty":
		return lang("bbs_bulk_rename_empty")
	case "bbs bulk target":
		return lang("bbs_bulk_target_error")
	}

	return error_code
}

func Bbs_bulk_form(db *sql.DB, config tool.Config, options Bbs_bulk_options) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}
	radio := func(value string, label string) string {
		checked := ""
		if options.Action == value {
			checked = ` checked`
		}
		return `<label><input type="radio" name="action" value="` + value + `"` + checked + `> ` + label + `</label> `
	}
	input := func(name string, value string, size string) string {
		return `<input type="text" name="` + name + `" value="` + tool.HTML_escape(value) + `" size="` + size + `">`
	}

	codes_html := ""
	for _, code := range options.Codes {
		codes_html += `<input type="hidden" name="code" value="` + tool.HTML_escape(code) + `">`
	}

	data := `<form method="post" action="/bbs/bulk/` + tool.Url_parser(options.Set_id) + `">` + codes_html
	data += `<table class="table">`
	data += `<tr><th>` + lang("bbs_bulk_action") + `</th><td>` +
		radio("close", lang("bbs_bulk_close")) + radio("open", lang("bbs_bulk_open")) +
		radio("rename", lang("bbs_bulk_rename")) + radio("pin", lang("bbs_bulk_pin")) +
		radio("unpin", lang("bbs_bulk_unpin")) + radio("blind", lang("bbs_bulk_blind")) +
		radio("unblind", lang("bbs_bulk_unblind")) + radio("move", lang("bbs_bulk_move")) +
		radio("delete", lang("bbs_bulk_delete")) + `</td></tr>`
	data += `<tr><th>` + lang("bbs_bulk_move_to") + `</th><td>` + Bbs_bulk_board_select(db, options) + `</td></tr>`
	data += `<tr><th>` + lang("bbs_bulk_rename") + `</th><td>` +
		input("title_prefix", options.Prefix, "12") + ` + ` + input("title_suffix", options.Suffix, "12") +
		` / ` + input("replace_from", options.From, "16") + ` &rarr; ` + input("replace_to", options.To, "16") + `</td></tr>`
	data += `<tr><th>` + lang("bbs_bulk_confirm") + `</th><td>` + input("confirm", options.Confirm, "6") +
		` <label><input type="checkbox" name="all" value="1"` + Bbs_bulk_checked(options.SelectAll) + `> ` + lang("bbs_bulk_all") + `</label>
		<label><input type="checkbox" name="ack" value="1"` + Bbs_bulk_checked(options.Ack) + `> ` + lang("bbs_bulk_ack") + `</label></td></tr>`
	data += `<tr><th>` + lang("bbs_bulk_codes") + `</th><td>` + lang("bbs_bulk_codes_help") + `</td></tr>`
	data += `</table><p><button type="submit">` + lang("bbs_bulk_preview") + `</button></p></form>`

	return data
}

func Bbs_bulk_checked(value bool) string {
	if value {
		return ` checked`
	}

	return ""
}

func Bbs_bulk_preview_table(db *sql.DB, options Bbs_bulk_options, preview Bbs_bulk_preview_result) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	data := `<h3>` + lang("bbs_bulk_preview") + `</h3>`
	data += `<p>` + lang("bbs_bulk_runnable") + ` ` + strconv.Itoa(preview.Runnable) + ` / ` +
		lang("bbs_bulk_skipped") + ` ` + strconv.Itoa(preview.Skipped) + `</p>`
	if preview.Truncated {
		data += `<p><strong>` + lang("bbs_bulk_truncated") + `</strong></p>`
	}

	if len(preview.Rows) == 0 {
		return data + `<p>` + lang("bbs_bulk_empty") + `</p>`
	}

	data += `<table class="table"><tr><th>` + lang("date") + `</th><th>` + lang("title") + `</th><th>` + lang("bbs_bulk_status") + `</th><th>` + lang("bbs_bulk_warning") + `</th></tr>`
	for _, row := range preview.Rows {
		title := tool.HTML_escape(row.Title)
		if options.Action == "rename" && row.Reason == "" {
			title += ` &rarr; ` + tool.HTML_escape(row.New_title)
		}
		status := lang("bbs_bulk_status_ok")
		if row.Reason != "" {
			status = Bbs_bulk_reason_text(db, row.Reason)
		}
		warnings := ""
		for _, warning := range row.Warnings {
			warnings += `<div>` + tool.HTML_escape(Bbs_bulk_warning_text(db, warning)) + `</div>`
		}
		data += `<tr><td>` + tool.HTML_escape(row.Code) + `</td><td>` + title + `</td><td>` + status + `</td><td>` + warnings + `</td></tr>`
	}
	data += `</table>`

	form := `<form method="post" action="/bbs/bulk/` + tool.Url_parser(options.Set_id) + `">`
	form += `<input type="hidden" name="run" value="1"><input type="hidden" name="action" value="` + tool.HTML_escape(options.Action) + `">`
	for _, code := range options.Codes {
		form += `<input type="hidden" name="code" value="` + tool.HTML_escape(code) + `">`
	}
	for _, field := range [][2]string{
		{"title_prefix", options.Prefix}, {"title_suffix", options.Suffix},
		{"replace_from", options.From}, {"replace_to", options.To}, {"confirm", options.Confirm},
		{"move_to", options.Move_to},
	} {
		if field[1] != "" {
			form += `<input type="hidden" name="` + field[0] + `" value="` + tool.HTML_escape(field[1]) + `">`
		}
	}
	if options.SelectAll {
		form += `<input type="hidden" name="all" value="1">`
	}
	if options.Ack {
		form += `<input type="hidden" name="ack" value="1">`
	}
	form += `<p><button type="submit">` + lang("bbs_bulk_run") + `</button></p></form>`

	return data + form
}

func Bbs_bulk_reason_text(db *sql.DB, reason string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	switch reason {
	case "already":
		return lang("bbs_bulk_status_already")
	case "not exist":
		return lang("bbs_bulk_status_missing")
	case "filter":
		return lang("edit_filter_error")
	case "empty title":
		return lang("bbs_bulk_rename_empty")
	case "warning":
		return lang("bbs_bulk_warning_block")
	}

	return reason
}

func Bbs_bulk_result_box(db *sql.DB, result Api_bbs_bulk_post_result) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	data := `<h3>` + lang("bbs_bulk_result") + `</h3>`
	data += `<p>` + lang("bbs_bulk_changed") + ` ` + strconv.Itoa(len(result.Changed)+len(result.Deleted)) + ` / ` +
		lang("bbs_bulk_skipped") + ` ` + strconv.Itoa(len(result.Skipped)) + `</p>`
	for _, code := range result.Changed {
		data += `<p>` + tool.HTML_escape(code) + `</p>`
	}
	for _, code := range result.Deleted {
		data += `<p>` + tool.HTML_escape(code) + ` (` + lang("delete") + `)</p>`
	}
	for _, row := range result.Skipped {
		data += `<p>` + tool.HTML_escape(row.Code) + ` (` + Bbs_bulk_reason_text(db, row.Reason) + `)</p>`
	}

	return data
}

// Bbs_bulk_board_select renders the target board list for the move action.
func Bbs_bulk_board_select(db *sql.DB, options Bbs_bulk_options) string {
	rows := tool.Query_DB(db, "select set_id, set_data from bbs_set where set_name = 'bbs_name' and set_id not in ('0', '-1', '-2') order by set_id + 0 asc")
	defer rows.Close()

	data := `<select name="move_to">`
	for rows.Next() {
		set_id := ""
		name := ""
		if err := rows.Scan(&set_id, &name); err != nil {
			continue
		}
		if set_id == options.Set_id {
			continue
		}
		selected := ""
		if set_id == options.Move_to {
			selected = ` selected`
		}
		data += `<option value="` + tool.HTML_escape(set_id) + `"` + selected + `>` + tool.HTML_escape(name) + ` (` + tool.HTML_escape(set_id) + `)</option>`
	}

	return data + `</select>`
}

// Bbs_bulk_warning_text localizes one move warning code.
func Bbs_bulk_warning_text(db *sql.DB, warning string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	switch warning {
	case "bbs bulk warn type":
		return lang("bbs_bulk_warn_type")
	case "bbs bulk warn special":
		return lang("bbs_bulk_warn_special")
	case "bbs bulk warn document":
		return lang("bbs_bulk_warn_document")
	case "bbs bulk warn document conflict":
		return lang("bbs_bulk_warn_document_conflict")
	case "bbs bulk warn prefix":
		return lang("bbs_bulk_warn_prefix")
	case "bbs bulk warn target acl":
		return lang("bbs_bulk_warn_target_acl")
	}

	return warning
}
