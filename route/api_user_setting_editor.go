package route

import (
	"opennamu/route/tool"
)

// Api_user_setting_editor_result는 편집기 목록 결과다.
type Api_user_setting_editor_result struct {
	Response tool.Api_status    `json:"response"`
	Data     *[]string          `json:"data,omitempty"`
	Language *map[string]string `json:"language,omitempty"`
}

func Api_user_setting_editor(config tool.Config) Api_user_setting_editor_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	ip := config.IP
	if !tool.IP_or_user(ip) {
		rows := tool.Query_DB(
			db,
			"select data from user_set where id = ? and name = 'user_editor_top'",
			ip,
		)
		defer rows.Close()

		data_list := []string{}

		for rows.Next() {
			var data string

			err := rows.Scan(&data)
			if err != nil {
				panic(err)
			}

			data_list = append(data_list, data)
		}

		return Api_user_setting_editor_result{Response: tool.Api_status_ok, Data: &data_list}
	} else {
		language := map[string]string{
			"authority_error": tool.Get_language(db, "authority_error", false),
		}
		return Api_user_setting_editor_result{Response: tool.Api_status_require_auth, Language: &language}
	}
}
