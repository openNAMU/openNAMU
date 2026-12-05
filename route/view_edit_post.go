package route

import (
	"opennamu/route/tool"
)

func View_edit_post(config tool.Config, doc_name string, data string, send string, agree string, captcha string, expected_revision string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)
	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return tool.Get_error_page(db, config, "recaptcha")
	}

	api_err := Api_edit_post(config, doc_name, data, send, agree, expected_revision)
	if api_err == nil {
		return tool.Get_redirect("/w/" + tool.Url_parser(doc_name))
	}

	return tool.Get_error_page(db, config, api_err.Code)
}
