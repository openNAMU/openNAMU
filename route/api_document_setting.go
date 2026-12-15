package route

import "opennamu/route/tool"

// Api_document_setting_result는 문서 설정 값 조회 결과다.
type Api_document_setting_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

// Api_document_setting_get returns one document setting the renderer uses.
// Only the editable setting list is readable; internal data_set keys are not.
func Api_document_setting_get(config tool.Config, doc_name string, set_name string) (Api_document_setting_result, *tool.Api_error) {
	return_data := Api_document_setting_result{}

	if doc_name == "" {
		return return_data, tool.Api_error_general("invalid document")
	}
	if _, ok := Document_set_list()[set_name]; !ok {
		return return_data, tool.Api_error_not_exist("")
	}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	return Api_document_setting_result{
		Response: tool.Api_status_ok,
		Data:     tool.Get_document_setting_value(db, doc_name, set_name, ""),
	}, nil
}
