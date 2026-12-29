package route

import (
	"strconv"

	"opennamu/route/tool"
)

func History_tool_revision(value string) (string, int, bool) {
	revision, err := strconv.Atoi(value)
	if err != nil {
		return "", 0, false
	}
	return strconv.Itoa(revision), revision, true
}

func View_history_tool(config tool.Config, doc_name string, rev string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	auth_info := tool.Get_auth_info(db, config.IP)
	config.Auth_info = auth_info

	if !tool.Check_permission_with_auth("history_view", auth_info) {
		return tool.Get_error_page(db, config, "auth")
	}

	revision, revision_number, ok := History_tool_revision(rev)
	if !ok || doc_name == "" {
		return tool.Get_error_page(db, config, "error")
	}

	hidden_auth := tool.Check_permission_with_auth("hidel", auth_info)
	hide := tool.Get_history_hide(db, doc_name, revision)
	if hide != "" && !hidden_auth {
		return tool.Get_error_page(db, config, "auth")
	}

	doc_name_url := tool.Url_parser(doc_name)
	data := `<h2>` + tool.Get_language(db, "tool", true) + `</h2><ul>`
	data += `<li><a href="/render/` + revision + `/` + doc_name_url + `">` + tool.Get_language(db, "view", true) + `</a></li>`
	data += `<li><a href="/raw_rev/` + revision + `/` + doc_name_url + `">` + tool.Get_language(db, "raw", true) + `</a></li>`
	data += `<li><a href="/revert/` + revision + `/` + doc_name_url + `">` + tool.Get_language(db, "revert", true) + ` (r` + revision + `)</a></li>`

	if revision_number > 1 {
		previous := tool.Get_previous_history_revision(db, doc_name, revision_number, hidden_auth)
		if previous != "" {
			data += `<li><a href="/revert/` + previous + `/` + doc_name_url + `">` + tool.Get_language(db, "revert", true) + ` (r` + previous + `)</a></li>`
			data += `<li><a href="/diff/` + previous + `/` + revision + `/` + doc_name_url + `">` + tool.Get_language(db, "compare", true) + `</a></li>`
		}
	}

	data += `<li><a href="/history/` + doc_name_url + `">` + tool.Get_language(db, "history", true) + `</a></li>`
	if tool.Check_permission_with_auth("bbs_comment", auth_info) {
		data += `<li><a href="/history_report/` + revision + `/` + doc_name_url + `">` + tool.Get_language(db, "report", true) + `</a></li>`
	}
	data += `</ul>`

	if hidden_auth {
		hide := tool.Get_history_hide(db, doc_name, revision)
		hide_name := "hide"
		if hide == "O" {
			hide_name = "hide_release"
		}
		data += `<h3>` + tool.Get_language(db, "admin", true) + `</h3><ul><li><a href="/history_hidden/` + revision + `/` + doc_name_url + `">` + tool.Get_language(db, hide_name, true) + `</a></li></ul>`
	}

	if tool.Check_permission_with_auth("history_manage", auth_info) {
		data += `<h3>` + tool.Get_language(db, "owner", true) + `</h3><ul>`
		data += `<li><a href="/history_delete/` + revision + `/` + doc_name_url + `">` + tool.Get_language(db, "history_delete", true) + `</a></li>`
		data += `<li><a href="/history_send/` + revision + `/` + doc_name_url + `">` + tool.Get_language(db, "send_edit", true) + `</a></li>`
		author := tool.Get_history_author(db, doc_name, revision)
		if author != "" {
			data += `<li><a href="/user_revert/` + tool.Url_parser(author) + `">` + tool.Get_language(db, "user_revert", true) + ` ("` + tool.HTML_escape(author) + `")</a></li>`
		}
		data += `</ul>`
	}

	return tool.Get_template(
		db,
		config,
		doc_name,
		data,
		[]any{`(r` + revision + `)`},
		[][]any{{`history/` + tool.Url_parser(doc_name), tool.Get_language(db, "return", true)}},
		map[string]string{},
	)
}
