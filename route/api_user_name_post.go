package route

import "opennamu/route/tool"

func Api_user_name_post(config tool.Config, target string, value string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if target == "" {
		target = config.IP
	}
	if target == config.IP && tool.IP_or_user(config.IP) {
		return tool.Api_error_require_auth("")
	}
	if target != config.IP && !tool.Check_permission(db, "user_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	current := User_value(db, target, "user_name")
	if value == "" || (!tool.Get_user_name_check(db, value) && value != current) {
		return tool.Api_error_general("user name error")
	}
	User_save(db, target, "user_name", value)
	return nil
}
