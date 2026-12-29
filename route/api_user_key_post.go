package route

import "opennamu/route/tool"

func Api_user_key_post(config tool.Config) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) {
		return tool.Api_error_require_auth("")
	}

	value := ""
	for value == "" {
		value = tool.Get_random_key(128)
		existing := ""
		if tool.Query_row_DB(db, "select data from user_set where name = ? and data = ?", []any{&existing}, "random_key", value) {
			value = ""
		}
	}
	User_save(db, config.IP, "random_key", value)

	return nil
}
