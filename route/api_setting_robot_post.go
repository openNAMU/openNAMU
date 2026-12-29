package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_setting_robot_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_robot", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		Setting_save_value(tx, "robot", "", Setting_form_value(form, "content", ""))
		Setting_save_value(tx, "robot_default", "", Setting_form_value(form, "default", ""))
		tool.Do_insert_auth_history(tx, config.IP, "edit_set (robot)")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
