package route

import (
	"strings"

	"opennamu/route/tool"
)

// Api_func_language_result는 언어 문자열 결과다.
type Api_func_language_result struct {
	Response tool.Api_status   `json:"response"`
	Data     map[string]string `json:"data"`
}

// Api_func_language_legacy_result는 레거시(목록형) 언어 문자열 결과다.
type Api_func_language_legacy_result struct {
	Data []string `json:"data"`
}

func Api_func_language(config tool.Config, data string, safe_string string) Api_func_language_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	temp_list := strings.Split(data, " ")
	safe := safe_string != ""

	data_list := map[string]string{}
	for _, language_name := range temp_list {
		data_list[language_name] = tool.Get_language(db, language_name, safe)
	}

	return Api_func_language_result{Response: tool.Api_status_ok, Data: data_list}
}

func Api_func_language_legacy(config tool.Config, data string, safe_string string) Api_func_language_legacy_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	temp_list := strings.Split(data, " ")
	safe := safe_string != ""

	data_list := []string{}
	for _, language_name := range temp_list {
		data_list = append(data_list, tool.Get_language(db, language_name, safe))
	}

	return Api_func_language_legacy_result{Data: data_list}
}
