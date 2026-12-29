package route

import "opennamu/route/tool"

type Api_user_setting_skin_set_main_result struct {
	Response tool.Api_status   `json:"response"`
	Data     map[string]string `json:"data,omitempty"`
}

func Api_user_setting_skin_set_main(config tool.Config) Api_user_setting_skin_set_main_result {
	if tool.IP_or_user(config.IP) {
		return Api_user_setting_skin_set_main_result{Response: tool.Api_status_require_auth}
	}

	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	set_list := Get_main_skin_set_list(db)
	data_map := map[string]string{}
	for key := range set_list {
		data_map[key] = User_value(db, config.IP, key)
	}

	return Api_user_setting_skin_set_main_result{Response: tool.Api_status_ok, Data: data_map}
}
