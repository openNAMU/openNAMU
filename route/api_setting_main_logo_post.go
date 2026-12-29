package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_setting_main_logo_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_main_logo", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		for _, skin := range Setting_logo_skins() {
			coverage := ""
			field_name := "main_css"
			if skin != "default" {
				coverage = skin
				field_name = skin
			}
			Setting_save_value(tx, "logo", coverage, Setting_form_value(form, field_name, ""))
		}
		tool.Do_insert_auth_history(tx, config.IP, "edit_set (logo)")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
