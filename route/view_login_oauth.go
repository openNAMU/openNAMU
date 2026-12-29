package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Oauth_error_page(db *sql.DB, config tool.Config, api_err *tool.Api_error) string {
	if api_err != nil && api_err.Status == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}
	error_name := ""
	if api_err != nil {
		error_name = api_err.Code
	}
	if error_name == "" {
		error_name = "error"
	}
	return tool.Get_error_page(db, config, error_name)
}

func View_login_oauth(config tool.Config, provider string, mode string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if mode == "login" && !tool.IP_or_user(config.IP) {
		return tool.Get_redirect("/user")
	}

	result, api_err := Api_oauth_start(config, provider, mode)
	if api_err != nil {
		return Oauth_error_page(db, config, api_err)
	}

	return tool.Get_redirect(result.Url)
}

func View_login_oauth_callback(config tool.Config, provider string, code string, state string, oauth_error string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	result, api_err := Api_oauth_callback(config, provider, code, state, oauth_error)
	if api_err != nil {
		return Oauth_error_page(db, config, api_err)
	}

	switch result.Next {
	case "2fa_email":
		return tool.Get_redirect("/login/2fa/email")
	case "2fa":
		return tool.Get_redirect("/login/2fa")
	case "change":
		return tool.Get_redirect("/change")
	}

	return tool.Get_redirect("/user")
}

func View_login_oauth_unlink(config tool.Config, provider string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if api_err := Api_oauth_unlink(config, provider); api_err != nil {
		return Oauth_error_page(db, config, api_err)
	}

	return tool.Get_redirect("/change")
}
