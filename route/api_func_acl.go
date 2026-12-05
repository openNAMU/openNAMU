package route

import (
	"opennamu/route/tool"
)

// Api_func_acl_result는 ACL 검사 결과다.
type Api_func_acl_result struct {
	Response tool.Api_status `json:"response"`
	Data     bool            `json:"data"`
}

func Api_func_acl(config tool.Config, name string, topic_number string, tool_name string, ip string) Api_func_acl_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if ip == "" {
		ip = config.IP
	}

	return Api_func_acl_result{Response: tool.Api_status_ok, Data: tool.Check_acl(db, name, topic_number, tool_name, ip)}
}
