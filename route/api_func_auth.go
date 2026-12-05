package route

import (
	"opennamu/route/tool"
)

// Api_func_auth_result는 사용자 인증 정보 결과다.
type Api_func_auth_result struct {
	Response tool.Api_status `json:"response"`
	Name     string          `json:"name"`
	Info     map[string]bool `json:"info"`
}

func Api_func_auth(config tool.Config, ip string) Api_func_auth_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if ip == "" {
		ip = config.IP
	}

	auth_name := tool.Get_user_auth(db, ip)
	auth_info := tool.Get_auth_info(db, ip)

	return Api_func_auth_result{Response: tool.Api_status_ok, Name: auth_name, Info: auth_info}
}
