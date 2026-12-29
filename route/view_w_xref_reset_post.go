package route

import (
	"opennamu/route/tool"
)

func View_w_xref_reset_post(config tool.Config, doc_name string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_data := Api_w_raw(config, doc_name, "", "")
	if api_data.Response == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	} else if api_data.Response != tool.Api_status_ok {
		return tool.Get_redirect("/w/" + tool.Url_parser(doc_name))
	}

	if api_data.Data == nil {
		return tool.Get_redirect("/w/" + tool.Url_parser(doc_name))
	}
	raw_data := api_data.Data_string()
	_, render_err := Api_w_render(config, doc_name, raw_data, "backlink", "")
	if render_err != nil && render_err.Status == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}
	if render_err != nil {
		return tool.Get_redirect("/w/" + tool.Url_parser(doc_name))
	}

	return tool.Get_redirect("/xref/" + tool.Url_parser(doc_name))
}
