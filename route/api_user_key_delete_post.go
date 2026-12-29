package route

import "opennamu/route/tool"

func Api_user_key_delete_post(config tool.Config) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) {
		return tool.Api_error_require_auth("")
	}
	User_delete(db, config.IP, "random_key")
	return nil
}
