package route

import "opennamu/route/tool"

// Api_user_setting_skin_set_main_result는 스킨 설정 결과다.
type Api_user_setting_skin_set_main_result struct {
	Response tool.Api_status   `json:"response"`
	Data     map[string]string `json:"data"`
}

func Api_user_setting_skin_set_main(config tool.Config) Api_user_setting_skin_set_main_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	set_list := Get_main_skin_set_list(db)

	db_set_list := map[string]string{}
	for k := range set_list {
		var data string
		tool.QueryRow_DB(
			db,
			"select data from user_set where name = ? and id = ?",
			[]any{&data},
			k,
			config.IP,
		)

		db_set_list[k] = data
	}

	return Api_user_setting_skin_set_main_result{Response: tool.Api_status_ok, Data: db_set_list}
}
