package route

import "opennamu/route/tool"

func View_setting_external_post(config tool.Config, form map[string]string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_err := Api_setting_external_post(config, form)
	if api_err != nil && api_err.Code == "captcha configuration" {
		return tool.Get_error_page(db, config, "captcha configuration")
	}
	if api_err != nil && api_err.Code == "smtp configuration" {
		return tool.Get_error_page(db, config, "smtp configuration")
	}
	return tool.Api_post_redirect_error(db, config, api_err, "/setting/external")
}
