package route

import "opennamu/route/tool"

type Api_acl_check_result struct {
	Response tool.Api_status `json:"response"`
	Data     bool            `json:"data"`
}

func Api_acl_check(config tool.Config, name string, tool_name string, topic_number string, target string) (Api_acl_check_result, *tool.Api_error) {
	return_data := Api_acl_check_result{}

	if name == "" || tool_name == "" {
		return return_data, tool.Api_error_general("invalid data")
	}

	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if target == "" {
		target = config.IP
	}
	if target != config.IP && !tool.Check_permission(db, "acl", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	return Api_acl_check_result{Response: tool.Api_status_ok, Data: tool.Check_acl(db, name, topic_number, tool_name, target)}, nil
}
