package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_setting_head_post(config tool.Config, name string, coverage string, content string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_head", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if name == "" {
		return tool.Api_error_general("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		Setting_save_value(tx, name, coverage, content)
		tool.Do_insert_auth_history(tx, config.IP, "edit_set ("+name+")")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
