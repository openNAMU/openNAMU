package route

import "opennamu/route/tool"

func View_bbs_make_post(config tool.Config, bbs_name string, bbs_type string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_err := Api_bbs_make(config, bbs_name, bbs_type)
	if api_err != nil {
		return tool.Get_error_page(
			db,
			config,
			"auth",
		)
	}

	return tool.Get_redirect("/bbs/main")
}
