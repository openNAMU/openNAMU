package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_setting_404_page_post(config tool.Config, page string, content string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_404", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		Setting_save_value(tx, "manage_404_page", "", page)
		Setting_save_value(tx, "manage_404_page_content", "", content)
		tool.Do_insert_auth_history(tx, config.IP, "edit_set (404_page)")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
