package route

import (
	"net/url"
	"opennamu/route/tool"
)

func View_user_key(config tool.Config, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	api_data := Api_user_key_post(config)
	if api_data != nil {
		if api_data.Status == tool.Api_status_require_auth {
			return tool.Get_redirect("/user")
		}
		return tool.Get_error_page(db, config, "error")
	}
	return tool.Get_redirect("/change")
}
