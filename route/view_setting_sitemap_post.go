package route

import "opennamu/route/tool"

func View_setting_sitemap_post(config tool.Config) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	_, api_err := Api_setting_sitemap_post(config)
	if api_err == nil {
		return tool.Get_redirect("/setting/sitemap")
	}
	if api_err.Code != "" {
		return tool.Get_error_page(db, config, api_err.Code)
	}

	return tool.Api_post_redirect_error(db, config, api_err, "/setting/sitemap")
}
