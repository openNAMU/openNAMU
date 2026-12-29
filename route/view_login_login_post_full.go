package route

import "opennamu/route/tool"

func View_login_login_post_full(config tool.Config, id string, password string, captcha string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	result, api_err := Api_login_post(config, id, password, captcha)
	if api_err != nil {
		return tool.Get_error_page(db, config, api_err.Code)
	}

	switch result.Next {
	case "2fa_email":
		return tool.Get_redirect("/login/2fa/email")
	case "2fa":
		return tool.Get_redirect("/login/2fa")
	}

	return tool.Get_redirect("/user")
}
