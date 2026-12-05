package route

import (
	"opennamu/route/tool"
)

// Api_func_level_result는 사용자 권한 등급 결과다.
type Api_func_level_result struct {
	Response tool.Api_status `json:"response"`
	Data     []string        `json:"data"`
}

func Api_func_level(config tool.Config, ip string) Api_func_level_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if ip == "" {
		ip = config.IP
	}

	level := tool.Get_level(db, ip)

	return Api_func_level_result{Response: tool.Api_status_ok, Data: level}
}
