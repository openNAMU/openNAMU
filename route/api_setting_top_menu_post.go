package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_setting_top_menu_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_top_menu", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		Setting_save_value(tx, "top_menu", "", Setting_form_value(form, "content", ""))
		tool.Do_insert_auth_history(tx, config.IP, "edit_set (top_menu)")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
