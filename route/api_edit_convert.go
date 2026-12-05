package route

import "opennamu/route/tool"

// Api_edit_convert_result는 마크업 변환 결과다.
type Api_edit_convert_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_edit_convert(config tool.Config, doc_name string, markup string) (Api_edit_convert_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	data := Api_w_raw(config, doc_name, "", "")
	raw_data := ""
	if data.Response == tool.Api_status_ok {
		raw_data = data.Data_string()
	}

	return Api_edit_convert_result{Response: tool.Api_status_ok, Data: raw_data}, nil
}
