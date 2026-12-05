package route

import "opennamu/route/tool"

func Api_user_skin_post(config tool.Config, skin string) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) {
		return tool.Api_error_require_auth("")
	}
	if !tool.Arr_in_str(tool.Get_skin_list("ringo", true), skin) {
		return tool.Api_error_general("")
	}
	User_save(db, config.IP, "skin", skin)
	return nil
}
