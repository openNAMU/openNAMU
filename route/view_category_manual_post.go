package route

import (
	"net/url"

	"opennamu/route/tool"
)

func View_category_manual_post(config tool.Config, action string, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	captcha := tool.Captcha_response(
		values.Get("g-recaptcha"),
		values.Get("g-recaptcha-response"),
		values.Get("h-captcha-response"),
		values.Get("cf-turnstile-response"),
		values.Get("altcha"),
	)
	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return tool.Get_error_page(db, config, "recaptcha")
	}

	category_name := values.Get("category")
	doc_name := values.Get("document")
	return_name := values.Get("return")
	if return_name == "" {
		return_name = doc_name
	}

	api_err := Api_category_manual_post(config, action, category_name, doc_name)
	if api_err == nil {
		return tool.Get_redirect("/w/" + tool.Url_parser(return_name))
	}
	if api_err.Status == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}
	if api_err.Status == tool.Api_status_not_exist {
		return tool.Get_error_page(db, config, "not found")
	}

	error_name := api_err.Code
	if error_name == "" {
		error_name = "error"
	}
	return tool.Get_error_page(db, config, error_name)
}
