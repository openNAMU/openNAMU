package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_user_check_delete_post(config tool.Config, user_name string, user_ip string, today string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "user_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from ua_d where name = ? and ip = ? and today = ?"), user_name, user_ip, today); err != nil {
			return err
		}
		tool.Do_insert_auth_history(tx, config.IP, "user_check_delete ("+user_name+")")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
