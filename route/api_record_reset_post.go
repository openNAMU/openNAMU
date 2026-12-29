package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_record_reset_post(config tool.Config, user_name string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "record_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if user_name == "" {
		return tool.Api_error_general("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from history where ip = ?"), user_name); err != nil {
			return err
		}
		tool.Do_insert_auth_history(tx, config.IP, "record_reset ("+user_name+")")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
