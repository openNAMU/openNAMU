package route

import (
	"opennamu/route/tool"
)

// Api_func_ip_menu_result는 IP 메뉴 결과다.
type Api_func_ip_menu_result struct {
	Response tool.Api_status       `json:"response"`
	Data     map[string][][]string `json:"data"`
}

func Api_func_ip_menu(config tool.Config, ip string, option string) Api_func_ip_menu_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	ip_data := tool.IP_menu(db, ip, config.IP, option)

	return Api_func_ip_menu_result{Response: tool.Api_status_ok, Data: ip_data}
}
