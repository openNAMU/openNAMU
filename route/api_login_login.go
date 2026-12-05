package route

import "opennamu/route/tool"

func Api_login_login(config tool.Config, id string, password string) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Get_auth_info(db, config.IP)["login_available"] {
		return tool.Api_error_general("ban")
	}

	if !tool.Password_check(db, id, password) {
		return tool.Api_error_general("password error")
	}
	if !tool.Get_auth_info(db, id)["login_available"] {
		return tool.Api_error_general("ban")
	}

	config.Session.Set("id", id)

	if err := config.Session.Save(); err != nil {
		return tool.Api_error_general("session save error")
	}
	tool.Record_user_agent(db, id, config.IP, config.UserAgent, tool.Get_time())

	return nil
}
