package route

import (
	"opennamu/route/tool"
)

func View_edit_request_from(config tool.Config, doc_name string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	pending := tool.Edit_request_pending_exists(db, doc_name)
	request := tool.Edit_request_data{}
	if pending {
		request, _ = tool.Edit_request_get(db, doc_name)
	}
	if pending {
		if request.User != config.IP && !Edit_request_can_review(db, config, doc_name) {
			return tool.Get_error_page(db, config, "auth")
		}

		body := `<h2>` + lang("edit_request") + `</h2>` +
			`<p>` + lang("edit_request_pending_status") + `</p>` +
			`<div>` + lang("edit_request_requester") + ` : ` + tool.IP_parser(db, request.User, config.IP) + `</div>` +
			`<div>` + lang("edit_request_base") + ` : r` + tool.HTML_escape(request.Base_rev) + `</div>` +
			`<div>` + lang("date") + ` : ` + tool.HTML_escape(request.Date) + `</div>` +
			`<div>` + lang("why") + ` : ` + tool.HTML_escape(request.Send) + `</div><hr class="main_hr">` +
			`<textarea class="opennamu_textarea_500" readonly>` + tool.HTML_escape(request.Data) + `</textarea><hr class="main_hr">`
		if Edit_request_can_review(db, config, doc_name) {
			body += `<a href="/edit_request/` + tool.Url_parser(doc_name) + `">(` + lang("edit_request") + `)</a>`
		}

		return tool.Get_template(db, config, lang("edit_request"), body,
			[]any{},
			[][]any{{"w/" + tool.Url_parser(doc_name), lang("return")}},
			map[string]string{})
	}

	result, result_date, reason, reviewer, requester, has_result := tool.Edit_request_result_get(db, doc_name)
	if has_result {
		if requester != config.IP && reviewer != config.IP && !Edit_request_can_review(db, config, doc_name) {
			return tool.Get_error_page(db, config, "auth")
		}

		result_text := lang("edit_request_rejected")
		if result == "approved" {
			result_text = lang("edit_request_approved")
		} else if result == "discarded" {
			result_text = lang("edit_request_discarded")
		}
		body := `<h2>` + lang("edit_request") + `</h2>` +
			`<div>` + result_text + `</div>` +
			`<div>` + lang("date") + ` : ` + tool.HTML_escape(result_date) + `</div>`
		if reason != "" {
			body += `<div>` + lang("why") + ` : ` + tool.HTML_escape(reason) + `</div>`
		}

		return tool.Get_template(db, config, lang("edit_request"), body,
			[]any{},
			[][]any{{"w/" + tool.Url_parser(doc_name), lang("return")}},
			map[string]string{})
	}

	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	body := `<p>` + lang("edit_request_no_pending") + `</p>` +
		`<a href="/edit/` + tool.Url_parser(doc_name) + `">(` + lang("edit") + `)</a>`
	return tool.Get_template(db, config, lang("edit_request"), body,
		[]any{},
		[][]any{{"w/" + tool.Url_parser(doc_name), lang("return")}},
		map[string]string{})
}
