package route

import (
	"database/sql"
	"net/url"
	"strconv"

	"opennamu/route/tool"
)

func View_bbs_bulk(config tool.Config, set_id string, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if set_id == "" {
		return tool.Get_error_page(db, config, "error")
	}
	board_result, api_err := Api_bbs_bulk_board(config, set_id)
	if api_err != nil {
		if api_err.Status == tool.Api_status_require_auth {
			return tool.Get_error_page(db, config, "auth")
		}
		return tool.Get_error_page(db, config, "bbs not exist")
	}
	board_name := board_result.Data
	boards_result, api_err := Api_bbs_bulk_boards(config, set_id)
	if api_err != nil {
		if api_err.Status == tool.Api_status_require_auth {
			return tool.Get_error_page(db, config, "auth")
		}
		return tool.Get_error_page(db, config, "error")
	}
	board_list := boards_result.Data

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

	return Bbs_bulk_page(db, options, board_name, board_list, preview, result, error_code)
}

func Bbs_bulk_page(db *sql.DB, options Bbs_bulk_options, board_name string, board_list [][]string, preview *Bbs_bulk_preview_result, result *Api_bbs_bulk_post_result, error_code string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	data := `<h2>` + lang("bbs_bulk") + `</h2>`
	data += `<p><a href="/bbs/in/` + tool.Url_parser(options.Set_id) + `">` + tool.HTML_escape(board_name) + `</a></p>`
	if error_code != "" {
		data += `<p><strong>` + tool.HTML_escape(Bbs_bulk_error_text(db, error_code)) + `</strong></p>`
	}

	data += Bbs_bulk_form(db, options, board_list)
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

func Bbs_bulk_form(db *sql.DB, options Bbs_bulk_options, board_list [][]string) string {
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
	data += `<tr><th>` + lang("bbs_bulk_move_to") + `</th><td>` + Bbs_bulk_board_select(board_list, options) + `</td></tr>`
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

func Bbs_bulk_board_select(board_list [][]string, options Bbs_bulk_options) string {
	data := `<select name="move_to">`
	for _, board := range board_list {
		set_id := board[0]
		name := board[1]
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
