package route

import "opennamu/route/tool"

func View_alarm_read(config tool.Config, user_name string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if user_name == "" {
		user_name = config.IP
	}
	api_err := Api_alarm_read_post(config, user_name)
	if api_err != nil {
		if api_err.Status == tool.Api_status_require_auth {
			return tool.Get_error_page(db, config, "auth")
		}
		return tool.Get_error_page(db, config, "error")
	}
	return_path := "/alarm"
	if user_name != config.IP {
		return_path = "/alarm_user/" + tool.Url_parser(user_name)
	}
	return tool.Get_redirect(return_path)
}
