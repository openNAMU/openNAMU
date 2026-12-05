package route

import (
	"opennamu/route/tool"
)

// Api_func_ip_result는 IP 표시 결과다.
type Api_func_ip_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_func_ip(config tool.Config, raw_ip string) Api_func_ip_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	ip_data := tool.IP_parser(db, raw_ip, config.IP)

	return Api_func_ip_result{Response: tool.Api_status_ok, Data: ip_data}
}
