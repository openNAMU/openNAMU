package route

import "opennamu/route/tool"

func Api_user_top_menu_post(config tool.Config, content string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) {
		return tool.Api_error_require_auth("")
	}
	User_save(db, config.IP, "top_menu", content)
	return nil
}
