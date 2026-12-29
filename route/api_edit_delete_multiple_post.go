package route

import (
	"strings"

	"opennamu/route/tool"
)

func Api_edit_delete_multiple_post(config tool.Config, content string, send string, agree string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "document_bulk_delete", config.IP) {
		return tool.Api_error_require_auth("")
	}

	for _, doc_name := range strings.Split(strings.ReplaceAll(content, "\r", ""), "\n") {
		if strings.TrimSpace(doc_name) == "" {
			continue
		}
		if api_err := Api_edit_delete_post(config, doc_name, send, agree); api_err != nil {
			if api_err.Status == tool.Api_status_not_exist {
				continue
			}
			return api_err
		}
	}

	return nil
}
