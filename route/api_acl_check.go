package route

import "opennamu/route/tool"

// Api_acl_check_result는 요청자의 ACL 통과 여부다.
type Api_acl_check_result struct {
	Response tool.Api_status `json:"response"`
	Data     bool            `json:"data"`
}

// Api_acl_check answers whether the requester may perform tool_name on name.
// The evaluated identity is always the requester's own (config.IP) so the
// endpoint cannot probe another user's permissions.
func Api_acl_check(config tool.Config, name string, tool_name string, topic_number string) (Api_acl_check_result, *tool.Api_error) {
	return_data := Api_acl_check_result{}

	if name == "" || tool_name == "" {
		return return_data, tool.Api_error_general("invalid data")
	}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	return Api_acl_check_result{Response: tool.Api_status_ok, Data: tool.Check_acl(db, name, topic_number, tool_name, config.IP)}, nil
}
