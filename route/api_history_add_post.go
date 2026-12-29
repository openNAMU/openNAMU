package route

import (
	"strings"

	"opennamu/route/tool"
)

func Api_history_add_post(config tool.Config, doc_name string, content string, get_ip string, send string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "history_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if doc_name == "" {
		return tool.Api_error_general("invalid document")
	}

	content = strings.ReplaceAll(content, "\r", "")
	tool.Do_add_history(
		db,
		doc_name,
		content,
		tool.Get_time(),
		"Add:"+get_ip,
		send,
		"+"+tool.Get_edit_length_diff("", content),
		"",
		"add",
	)

	return nil
}
