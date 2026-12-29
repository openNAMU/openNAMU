package route

import "opennamu/route/tool"

func View_setting_main_logo_post(config tool.Config, form map[string]string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_err := Api_setting_main_logo_post(config, form)
	return tool.Api_post_redirect_error(db, config, api_err, "/setting/main/logo")
}
