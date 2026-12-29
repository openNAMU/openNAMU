package route

import (
	"opennamu/route/tool"
)

type Api_func_ip_menu_result struct {
	Response tool.Api_status       `json:"response"`
	Data     map[string][][]string `json:"data"`
}

func Api_func_ip_menu(config tool.Config, ip string, option string) Api_func_ip_menu_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	ip_data := tool.IP_menu(db, ip, config.IP, option)

	return Api_func_ip_menu_result{Response: tool.Api_status_ok, Data: ip_data}
}
