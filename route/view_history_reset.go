package route

import (
	"net/url"

	"opennamu/route/tool"
)

func View_history_reset(config tool.Config, doc_name string, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if values == nil && !tool.Check_permission(db, "history_manage", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}
	if doc_name == "" {
		return tool.Get_error_page(db, config, "error")
	}
	if values != nil {
		api_err := Api_history_reset_post(config, doc_name)
		return tool.Api_post_redirect_error(db, config, api_err, "/history/"+tool.Url_parser(doc_name))
	}
	return History_destructive_page(db, config, tool.Get_language(db, "history_reset", true), tool.Get_language(db, "reset", true), "history/"+tool.Url_parser(doc_name))
}
