package route

import (
	"opennamu/route/tool"
)

// Api_list_acl_result는 권한 목록 결과다.
type Api_list_acl_result struct {
	Response tool.Api_status `json:"response"`
	Data     []string        `json:"data"`
}

func Api_list_acl(config tool.Config, func_type string) Api_list_acl_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)
	data := tool.List_acl(func_type)
	for _, group := range tool.List_auth(db) {
		if !tool.Arr_in_str(data, group) {
			data = append(data, group)
		}
	}

	return Api_list_acl_result{Response: tool.Api_status_ok, Data: data}
}
