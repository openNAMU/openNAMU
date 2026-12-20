package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Github_oauth_error_page(db *sql.DB, config tool.Config, api_err *tool.Api_error) string {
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

func View_login_github(config tool.Config, mode string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if mode == "login" && !tool.IP_or_user(config.IP) {
		return tool.Get_redirect("/user")
	}

	result, api_err := Api_oauth_github_start(config, mode)
	if api_err != nil {
		return Github_oauth_error_page(db, config, api_err)
	}

	return tool.Get_redirect(result.Url)
}

func View_login_github_callback(config tool.Config, code string, state string, oauth_error string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	result, api_err := Api_oauth_github_callback(config, code, state, oauth_error)
	if api_err != nil {
		return Github_oauth_error_page(db, config, api_err)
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

func View_login_github_unlink(config tool.Config) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if api_err := Api_oauth_github_unlink(config); api_err != nil {
		return Github_oauth_error_page(db, config, api_err)
	}

	return tool.Get_redirect("/change")
}
