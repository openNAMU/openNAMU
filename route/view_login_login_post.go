package route

import "opennamu/route/tool"

func View_login_login_post(config tool.Config, id string, password string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if api_err := Api_login_login(config, id, password); api_err != nil {
		return tool.Get_error_page(db, config, api_err.Code)
	}

	return tool.Get_redirect("/user")
}
