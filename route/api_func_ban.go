package route

import (
	"opennamu/route/tool"
)

// Api_func_ban_result는 차단 상태 결과다.
type Api_func_ban_result struct {
	Response tool.Api_status `json:"response"`
	Ban      string          `json:"ban"`
	Ban_type string          `json:"ban_type"`
}

func Api_func_ban(config tool.Config, ip string, ban_type string) Api_func_ban_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if ip == "" {
		ip = config.IP
	}

	auth_name := tool.Get_user_auth(db, ip)
	auth_info := tool.Get_auth_info(db, ip)
	blocked := tool.Auth_group_name_ban(auth_name)
	if ban_type == "login" {
		blocked = !auth_info["login_available"]
	} else if ban_type == "register" {
		blocked = !auth_info["register_available"]
	}

	new_data := Api_func_ban_result{Response: tool.Api_status_ok, Ban: "", Ban_type: ""}
	if blocked {
		new_data.Ban = "true"
		new_data.Ban_type = auth_name
	}

	return new_data
}
