package route

import "opennamu/route/tool"

func Api_easter_egg_post(config tool.Config) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) {
		return nil
	}
	found := ""
	if !tool.Query_row_DB(db, "select id from user_set where id = ? and name = 'get_🥚' limit 1", []any{&found}, config.IP) {
		tool.Exec_DB(db, "delete from user_set where name = 'get_🥚' and id = ?", config.IP)
		tool.Exec_DB(db, "insert into user_set (name, id, data) values ('get_🥚', ?, 'Y')", config.IP)
	}
	return nil
}
