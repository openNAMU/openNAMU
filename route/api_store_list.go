package route

import "opennamu/route/tool"

// Api_store_list_data는 상점 데이터다.
type Api_store_list_data struct {
	Point int                 `json:"point"`
	Items []map[string]string `json:"items"`
}

// Api_store_list_result는 상점 조회 결과다.
type Api_store_list_result struct {
	Response tool.Api_status     `json:"response"`
	Data     Api_store_list_data `json:"data"`
}

func Api_store_list(config tool.Config) Api_store_list_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return Api_store_list_result{
		Response: tool.Api_status_ok,
		Data: Api_store_list_data{
			Point: tool.Get_user_point(db, config.IP),
			Items: []map[string]string{},
		},
	}
}
