package route

import "opennamu/route/tool"

func Api_history_send_post(config tool.Config, doc_name string, rev string, send string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "history_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}

	revision, ok := History_revision_value(rev)
	if !ok || doc_name == "" {
		return tool.Api_error_general("invalid revision")
	}

	tool.Exec_DB(db, "update history set send = ? where title = ? and id = ?", send, doc_name, revision)

	return nil
}
