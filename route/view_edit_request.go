package route

import (
	"net/url"
	"strings"

	"opennamu/route/tool"
)

func View_edit_request(config tool.Config, doc_name string, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	if !Edit_request_can_review(db, config, doc_name) {
		return tool.Get_error_page(db, config, "auth")
	}

	if !tool.Edit_request_pending_exists(db, doc_name) {
		return tool.Get_redirect("/edit/" + tool.Url_parser(doc_name))
	}
	request, exists := tool.Edit_request_get(db, doc_name)
	if !exists {
		return tool.Get_redirect("/edit/" + tool.Url_parser(doc_name))
	}

	current_data, _ := tool.Get_data_content(db, doc_name)

	if values != nil {
		action := values.Get("action")
		reason := strings.TrimSpace(values.Get("reason"))

		if action == "decline" {
			_, api_err := Api_edit_request_manage(config, doc_name, false, reason)
			if api_err != nil {
				if api_err.Status == tool.Api_status_require_auth {
					return tool.Get_error_page(db, config, "auth")
				}
				return tool.Get_error_page(db, config, api_err.Code)
			}
			return tool.Get_redirect("/w/" + tool.Url_parser(doc_name))
		}

		if action == "approve" {
			result, api_err := Api_edit_request_manage(config, doc_name, true, reason)
			if api_err != nil {
				if api_err.Status == tool.Api_status_require_auth {
					return tool.Get_error_page(db, config, "auth")
				}
				return tool.Get_error_page(db, config, api_err.Code)
			}

			body := ""
			if result.Discarded {
				body = `<p>` + lang("edit_request_discarded") + `</p>`
			} else if result.Saved {
				body = `<p>` + lang("edit_request_approved") + `</p>`
			} else {
				body = `<p>` + lang("edit_request_rejected") + `</p>`
			}
			return tool.Get_template(db, config, lang("edit_request"), body,
				[]any{},
				[][]any{{"w/" + tool.Url_parser(doc_name), lang("return")}},
				map[string]string{})
		}

		return tool.Get_error_page(db, config, "error")
	}

	body := `<h2>` + lang("edit_request") + `</h2>` +
		`<div>` + lang("edit_request_requester") + ` : ` + tool.IP_parser(db, request.User, config.IP) + `</div>` +
		`<div>` + lang("edit_request_base") + ` : r` + tool.HTML_escape(request.Base_rev) + `</div>` +
		`<div>` + lang("date") + ` : ` + tool.HTML_escape(request.Date) + `</div>` +
		`<div>` + lang("why") + ` : ` + tool.HTML_escape(request.Send) + `</div><hr class="main_hr">` +
		Edit_merge_diff_html(db, lang("edit_request"), current_data, request.Data) +
		`<hr class="main_hr"><textarea class="opennamu_textarea_500" readonly>` + tool.HTML_escape(request.Data) + `</textarea>` +
		`<hr class="main_hr"><form method="post">` +
		`<label for="edit_request_reason">` + lang("why") + `</label>` +
		`<input id="edit_request_reason" name="reason"><hr class="main_hr">` +
		`<button type="submit" name="action" value="approve">` + lang("approve") + `</button> ` +
		`<button type="submit" name="action" value="decline">` + lang("decline") + `</button>` +
		`</form>`

	return tool.Get_template(db, config, lang("edit_request"), body,
		[]any{},
		[][]any{{"w/" + tool.Url_parser(doc_name), lang("return")}},
		map[string]string{})
}
