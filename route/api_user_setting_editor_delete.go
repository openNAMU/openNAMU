package route

import (
	"opennamu/route/tool"
)

// Api_user_setting_editor_delete_result는 편집기 삭제 결과다.
type Api_user_setting_editor_delete_result struct {
	Response tool.Api_status   `json:"response"`
	Language map[string]string `json:"language"`
}

func Api_user_setting_editor_delete(config tool.Config, data string) Api_user_setting_editor_delete_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	ip := config.IP
	if !tool.IP_or_user(ip) {
		tool.Exec_DB(
			db,
			"delete from user_set where id = ? and name = 'user_editor_top' and data = ?",
			ip,
			data,
		)

		return Api_user_setting_editor_delete_result{
			Response: tool.Api_status_ok,
			Language: map[string]string{
				"delete": tool.Get_language(db, "delete", false),
			},
		}
	} else {
		return Api_user_setting_editor_delete_result{
			Response: tool.Api_status_require_auth,
			Language: map[string]string{
				"authority_error": tool.Get_language(db, "authority_error", false),
			},
		}
	}
}
