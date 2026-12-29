package route

import (
	"strings"

	"opennamu/route/tool"
)

func Api_func_search_related(config tool.Config, doc_name string) (Api_w_related_result, *tool.Api_error) {
	doc_name = strings.TrimSpace(doc_name)
	if doc_name == "" {
		return Empty_related_result(), nil
	}

	db := tool.DB_shared_connect()
	enabled := Related_document_enabled(db)
	tool.DB_close(db)
	if !enabled {
		return Empty_related_result(), nil
	}

	raw_api := Api_w_raw(config, doc_name, "", "")
	if raw_api.Response == tool.Api_status_require_auth {
		return Api_w_related_result{}, tool.Api_error_require_auth("")
	}
	raw_data := raw_api.Data_string()
	if raw_api.Response != tool.Api_status_ok || raw_data == "" {
		return Empty_related_result(), nil
	}

	return Api_w_related(config, doc_name, raw_data)
}
