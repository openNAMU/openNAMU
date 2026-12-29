package route

import (
	"net/url"

	"opennamu/route/tool"
)

func View_thread_setting(config tool.Config, topic_num string, values url.Values) string {
	if values == nil {
		return tool.Get_redirect("/bbs/tool/" + tool.Url_parser(thread_bbs_id) + "/" + tool.Url_parser(topic_num))
	}

	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_err := Api_thread_setting_post(config, topic_num, values.Get("stop"), values.Get("agree"), values.Get("why"))
	if api_err != nil {
		if api_err.Status == tool.Api_status_require_auth {
			return tool.Get_error_page(db, config, "auth")
		}
		return tool.Get_redirect("/bbs/main")
	}
	return tool.Get_redirect("/bbs/tool/" + tool.Url_parser(thread_bbs_id) + "/" + tool.Url_parser(topic_num))
}
