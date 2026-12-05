package route

import (
	"opennamu/route/tool"
)

// Api_list_auth_result는 권한 그룹 목록 결과다.
type Api_list_auth_result struct {
	Response tool.Api_status   `json:"response"`
	Language map[string]string `json:"language"`
	Data     []string          `json:"data"`
}

func Api_list_auth(config tool.Config) Api_list_auth_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	data := tool.List_auth(db)

	return Api_list_auth_result{
		Response: tool.Api_status_ok,
		Language: map[string]string{
			"send":             tool.Get_language(db, "send", false),
			"many_delete_help": tool.Get_language(db, "many_delete_help", false),
		},
		Data: data,
	}
}
