package route

import (
	"net/url"

	"opennamu/route/tool"
)

func View_point_give(config tool.Config, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "admin", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	if values != nil {
		_, api_err := Api_point_give_post(config, values.Get("user_name"), values.Get("amount"))
		if api_err != nil {
			if api_err.Status == tool.Api_status_require_auth {
				return tool.Get_error_page(db, config, "auth")
			}
			return tool.Get_error_page(db, config, "error")
		}
		return tool.Get_redirect("/point/give")
	}

	data := `<form method="post"><div><label for="user_name">` + tool.Get_language(db, "user_name", true) + `</label><input id="user_name" name="user_name"></div><hr class="main_hr"><div><label for="amount">` + tool.Get_language(db, "point", true) + `</label><input id="amount" type="number" step="1" name="amount"></div><hr class="main_hr"><button type="submit">` + tool.Get_language(db, "send", true) + `</button></form>`
	return tool.Get_template(
		db,
		config,
		tool.Get_language(db, "point_give", true),
		data,
		[]any{},
		[][]any{{"manager", tool.Get_language(db, "return", true)}},
		map[string]string{},
	)
}
