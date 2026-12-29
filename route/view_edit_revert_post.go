package route

import "opennamu/route/tool"

func View_edit_revert_post(config tool.Config, doc_name string, rev string, send string, agree string, captcha string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return tool.Get_error_page(db, config, "recaptcha")
	}

	api_err := Api_edit_revert_post(config, doc_name, rev, send, agree)
	if api_err == nil || api_err.Status == tool.Api_status_not_exist {
		return tool.Get_redirect("/w/" + tool.Url_parser(doc_name))
	}
	if api_err.Status == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}

	error_name := api_err.Code
	if error_name == "" {
		error_name = "error"
	}

	return tool.Get_error_page(db, config, error_name)
}
