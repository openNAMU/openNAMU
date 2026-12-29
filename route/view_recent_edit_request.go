package route

import (
	"opennamu/route/tool"
)

func View_recent_edit_request(config tool.Config) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	requests, api_err := Api_edit_request_list(config)
	if api_err != nil {
		if api_err.Status == tool.Api_status_require_auth {
			return tool.Get_error_page(db, config, "auth")
		}
		return tool.Get_error_page(db, config, api_err.Code)
	}

	body := `<h2>` + lang("edit_request") + `</h2><ul>`
	if len(requests) == 0 {
		body += `<li>` + lang("edit_request_no_pending") + `</li>`
	}
	for _, request := range requests {
		body += `<li><a href="/edit_request/` + tool.Url_parser(request.Doc_name) + `">` + tool.HTML_escape(request.Doc_name) + `</a>`
		body += ` | ` + lang("edit_request_requester") + ` : ` + tool.IP_parser(db, request.User, config.IP)
		body += ` | r` + tool.HTML_escape(request.Base_rev)
		body += ` | ` + tool.HTML_escape(request.Date)
		if request.Send != "" {
			body += ` | ` + tool.HTML_escape(request.Send)
		}
		body += `</li>`
	}
	body += `</ul>`

	return tool.Get_template(db, config, lang("edit_request"), body,
		[]any{},
		[][]any{{"recent_change", lang("return")}},
		map[string]string{})
}
