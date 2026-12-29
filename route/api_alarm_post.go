package route

import "opennamu/route/tool"

func Api_alarm_delete_post(config tool.Config, user_name string, id string, all bool) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if user_name == "" {
		user_name = config.IP
	}
	if user_name != config.IP && !tool.Check_permission(db, "owner", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if all {
		tool.Exec_DB(db, "delete from user_notice where name = ?", user_name)
	} else if id != "" {
		tool.Exec_DB(db, "delete from user_notice where name = ? and id = ?", user_name, id)
	}
	return nil
}

func Api_alarm_read_post(config tool.Config, user_name string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if user_name == "" {
		user_name = config.IP
	}
	if user_name != config.IP && !tool.Check_permission(db, "owner", config.IP) {
		return tool.Api_error_require_auth("")
	}
	tool.Exec_DB(db, "update user_notice set readme = '1' where name = ?", user_name)
	return nil
}
