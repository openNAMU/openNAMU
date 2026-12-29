package route

import "opennamu/route/tool"

func View_bbs_in_w_tabom_post(config tool.Config, set_id string, set_code string, vote_type string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	_, api_err := Api_bbs_w_tabom_post(config, set_id, set_code, vote_type)
	if api_err != nil && api_err.Status == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}
	if api_err != nil && (api_err.Status == tool.Api_status_not_exist || api_err.Status == "not allowed") {
		return tool.Get_error_page(db, config, "not found")
	}
	if api_err != nil {
		return tool.Get_error_page(db, config, "error")
	}

	return tool.Get_redirect("/bbs/w/" + tool.Url_parser(set_id) + "/" + tool.Url_parser(set_code))
}
