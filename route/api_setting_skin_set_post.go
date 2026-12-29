package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_setting_skin_set_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_skin", config.IP) {
		return tool.Api_error_require_auth("")
	}
	fields, set_list := Setting_skin_fields(db)
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		for _, field := range fields {
			default_value := ""
			if choices := set_list[field.name]; len(choices) > 0 {
				default_value = choices[0][0]
			}
			Setting_save_value(tx, field.name, "", Setting_form_value(form, field.name, default_value))
		}
		tool.Do_insert_auth_history(tx, config.IP, "edit_set (skin_set)")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
