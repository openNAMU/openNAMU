package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_setting_sitemap_set_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_sitemap", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		Setting_save_fields(tx, Setting_sitemap_fields(), form)
		tool.Do_insert_auth_history(tx, config.IP, "edit_set (sitemap)")
		return nil
	}); err != nil {
		panic(err)
	}
	Sync_indexnow_key(db)
	return nil
}
