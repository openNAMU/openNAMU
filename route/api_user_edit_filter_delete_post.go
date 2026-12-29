package route

import "opennamu/route/tool"

func Api_user_edit_filter_delete_post(config tool.Config, user_name string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "user_edit_filter_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	tool.Exec_DB(db, "delete from user_set where name = 'edit_filter' and id = ?", user_name)
	return nil
}
