package route

import (
	"opennamu/route/tool"
)

type Api_func_email_post_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
}

func Api_func_email_post(config tool.Config, who string, title string, data string) Api_func_email_post_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_email_test", config.IP) {
		return Api_func_email_post_result{Response: tool.Api_status_require_auth}
	}

	err := tool.Send_email(db, config.IP, who, title, data)
	if err == nil {
		return Api_func_email_post_result{Response: tool.Api_status_ok}
	}

	return Api_func_email_post_result{Response: tool.Api_status("err"), Data: err.Error()}
}
