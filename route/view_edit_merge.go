package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func View_edit_merge(db *sql.DB, config tool.Config, doc_name string, result Api_edit_post_result, send string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	note := lang("edit_auto_merge") + ": r" + result.Base_rev + " \u2192 r" + result.Current_rev

	header := `<h2>` + lang("edit_auto_merge") + `</h2>` +
		`<p>` + lang("edit_merge_notice") + `</p>`

	header += Edit_merge_diff_html(db, lang("edit_merge_current"), result.Base, result.Current)
	header += Edit_merge_diff_html(db, lang("edit_merge_mine"), result.Base, result.Mine)

	return Edit_merge_page_html(db, config, doc_name, header, result.Merged_data, result.Current_rev, send, note, lang("edit_merge_save"))
}

func View_edit_conflict(db *sql.DB, config tool.Config, doc_name string, result Api_edit_post_result, send string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	header := `<h2>` + lang("edit_merge_manual") + `</h2>` +
		`<p>` + lang("edit_conflict_notice") + `</p>`

	reason := Edit_conflict_reason_text(db, result.Conflict_reason)
	if reason != "" {
		header += `<p>` + reason + `</p>`
	}

	header += Edit_merge_diff_html(db, lang("edit_merge_current"), result.Base, result.Current)
	header += Edit_merge_diff_html(db, lang("edit_merge_mine"), result.Base, result.Mine)

	return Edit_merge_page_html(db, config, doc_name, header, result.Mine, result.Current_rev, send, "", lang("save"))
}

func Edit_merge_page_html(db *sql.DB, config tool.Config, doc_name string, header string, content string, current_rev string, send string, merge_note string, save_label string) string {
	action := "/edit/" + tool.Url_parser(doc_name)
	manual_action := "/edit_merge_manual/" + tool.Url_parser(doc_name)

	form := header + `<form method="post" action="` + action + `">` +
		`<input type="hidden" name="ver" value="` + tool.HTML_escape(current_rev) + `">`
	if merge_note != "" {
		form += `<input type="hidden" name="merge_note" value="` + tool.HTML_escape(merge_note) + `">`
	}
	form += `<label for="edit_merge_send">` + tool.Get_language(db, "why", true) + `</label>` +
		`<input id="edit_merge_send" class="__ON_INPUT__" type="text" name="send" value="` + tool.HTML_escape(send) + `"><hr class="main_hr">` +
		`<textarea id="edit_merge_content" class="opennamu_textarea_100" name="content">` + tool.HTML_escape(content) + `</textarea><hr class="main_hr">` +
		tool.Get_captcha_ui(db, config) +
		tool.Get_IP_warning_ui(db, config) +
		tool.Get_edit_check_box_ui(db) +
		tool.Get_edit_bottom_text_ui(db, "edit") +
		`<button type="submit">` + save_label + `</button> ` +
		`<button type="submit" formaction="` + manual_action + `">` + tool.Get_language(db, "edit_merge_manual", true) + `</button> ` +
		`<a href="/w/` + tool.Url_parser(doc_name) + `">(` + tool.Get_language(db, "cancel", true) + `)</a>` +
		`</form>`

	return tool.Get_template(
		db,
		config,
		doc_name,
		form,
		[]any{"(" + tool.Get_language(db, "edit", true) + ")"},
		[][]any{
			{"w/" + tool.Url_parser(doc_name), tool.Get_language(db, "return", true)},
		},
		map[string]string{},
	)
}

func Edit_merge_diff_html(db *sql.DB, title string, before string, after string) string {
	if before == "" {
		return ""
	}

	diff_lines := Get_diff_line_list(Diff_data(before, after))
	if len(diff_lines) == 0 {
		return `<h3>` + title + `</h3><p>` + tool.Get_language(db, "diff_no_changes", true) + `</p>`
	}

	return `<h3>` + title + `</h3><table style="width: 100%; white-space: pre-wrap;">` +
		Diff_table_rows(diff_lines) + `</table>`
}

func Edit_conflict_reason_text(db *sql.DB, reason string) string {
	key := ""
	switch reason {
	case "overlapping changes":
		key = "edit_conflict_overlap"
	case "auto merge is disabled":
		key = "edit_merge_disabled"
	case "document changed":
		key = "edit_conflict_document_changed"
	case "base revision unavailable", "base revision is hidden":
		key = "edit_conflict_base_missing"
	case "redirect document":
		key = "edit_conflict_redirect"
	case "merged content is too long", "merged content was rejected by the edit filter":
		key = "edit_conflict_merged_rejected"
	}
	if key == "" {
		return ""
	}
	return tool.Get_language(db, key, true)
}
