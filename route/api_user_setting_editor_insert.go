package route

import (
	"opennamu/route/tool"
)

// Api_user_setting_editor_post_result는 편집기 저장 결과다.
type Api_user_setting_editor_post_result struct {
	Response tool.Api_status   `json:"response"`
	Language map[string]string `json:"language"`
}

func Api_user_setting_editor_post(config tool.Config, data string) Api_user_setting_editor_post_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	ip := config.IP

	if !tool.IP_or_user(ip) {
		// 같은 사용자/항목의 이전 행을 지우고 하나만 유지한다(중복 누적 방지).
		if _, err := db.Exec(tool.DB_change("delete from user_set where id = ? and name = 'user_editor_top'"), ip); err != nil {
			panic(err)
		}
		tool.Exec_DB(
			db,
			"insert into user_set (id, name, data) values (?, 'user_editor_top', ?)",
			ip,
			data,
		)

		return Api_user_setting_editor_post_result{
			Response: tool.Api_status_ok,
			Language: map[string]string{
				"save": tool.Get_language(db, "save", false),
			},
		}
	} else {
		return Api_user_setting_editor_post_result{
			Response: tool.Api_status_require_auth,
			Language: map[string]string{
				"authority_error": tool.Get_language(db, "authority_error", false),
			},
		}
	}
}
