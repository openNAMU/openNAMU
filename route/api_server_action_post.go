package route

import "opennamu/route/tool"

func Api_server_action_post(config tool.Config, action string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "server_action", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if action != "restart" && action != "shutdown" && action != "update" {
		return tool.Api_error_general("")
	}
	tool.Do_insert_auth_history(db, config.IP, "server_"+action)

	return nil
}
