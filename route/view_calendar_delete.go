package route

import "opennamu/route/tool"

func View_calendar_delete(config tool.Config, id string, do_delete bool) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !do_delete {
		api_data, api_err := Api_calendar_view(config, id, "")
		if api_err != nil {
			if api_err.Status == tool.Api_status_require_auth {
				return tool.Get_error_page(db, config, "auth")
			}
			return tool.Get_redirect("/calendar")
		}

		calendar_data := api_data.Data
		if calendar_data == nil {
			return tool.Get_redirect("/calendar")
		}
		if calendar_data["owner"] != config.IP && !tool.Check_permission(db, "calendar_manage", config.IP) {
			return tool.Get_error_page(db, config, "auth")
		}

		data_html := `<form method="post">
            <span>` + tool.Get_language(db, "delete_warning", true) + `</span>
            <hr class="main_hr">
            <button class="__ON_BUTTON__" type="submit">` + tool.Get_language(db, "delete", true) + `</button>
        </form>`

		return tool.Get_template(
			db,
			config,
			tool.Get_language(db, "delete", true),
			data_html,
			[]any{calendar_data["name"]},
			[][]any{
				{"calendar/" + tool.Url_parser(id), tool.Get_language(db, "return", true)},
			},
			map[string]string{},
		)
	}

	api_err := Api_calendar_delete(config, id)
	if api_err == nil || api_err.Status == tool.Api_status_not_exist {
		return tool.Get_redirect("/calendar")
	}
	if api_err.Status == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}

	return tool.Get_error_page(db, config, "error")
}
