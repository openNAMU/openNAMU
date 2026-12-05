package route

import (
	"opennamu/route/tool"
)

// Api_func_ip_post_result는 IP 표시 목록 결과다.
type Api_func_ip_post_result struct {
	Response tool.Api_status   `json:"response"`
	Data     map[string]string `json:"data"`
}

func Api_func_ip_post(config tool.Config, data_list []string) Api_func_ip_post_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	ip_data := map[string]string{}

	for _, val := range data_list {
		if val != "" {
			ip_data[val] = tool.IP_parser(db, val, config.IP)
		}
	}

	return Api_func_ip_post_result{Response: tool.Api_status_ok, Data: ip_data}
}
