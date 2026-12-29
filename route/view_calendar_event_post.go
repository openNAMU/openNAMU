package route

import "opennamu/route/tool"

func View_calendar_event_add_post(config tool.Config, id string, date string, title string, memo string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_data, api_err := Api_calendar_event_add(config, id, date, title, memo)
	if api_err == nil {
		code := api_data.Code
		month := api_data.Month
		target := "/calendar/" + tool.Url_parser(id) + "/month/" + tool.Url_parser(month)
		if code != "" {
			target += "#event-" + tool.Url_parser(code)
		}

		return tool.Get_redirect(target)
	}
	if api_err.Status == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}
	if api_err.Status == tool.Api_status_not_exist {
		return tool.Get_redirect("/calendar")
	}

	return tool.Get_error_page(db, config, "error")
}

func View_calendar_event_edit_post(config tool.Config, id string, code string, date string, title string, memo string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_data, api_err := Api_calendar_event_edit(config, id, code, date, title, memo)
	if api_err == nil {
		month := api_data.Month
		target := "/calendar/" + tool.Url_parser(id) + "/month/" + tool.Url_parser(month)
		if code != "" {
			target += "#event-" + tool.Url_parser(code)
		}

		return tool.Get_redirect(target)
	}
	if api_err.Status == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}
	if api_err.Status == tool.Api_status_not_exist {
		return tool.Get_redirect("/calendar/" + tool.Url_parser(id))
	}

	return tool.Get_error_page(db, config, "error")
}
