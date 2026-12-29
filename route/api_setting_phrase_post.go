package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_setting_phrase_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_phrase", config.IP) {
		return tool.Api_error_require_auth("")
	}
	for _, field := range Setting_phrase_fields() {
		if field.markup && !Setting_markup_trusted_value_valid(Setting_form_value(form, field.name+"_markup", "")) {
			return tool.Api_error_general("invalid data")
		}
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		for _, field := range Setting_phrase_fields() {
			Setting_save_value(tx, field.name, "", Setting_form_value(form, field.name, ""))
			if field.markup {
				Setting_save_value(tx, field.name+"_markup", "", Setting_markup_trusted_storage_value(Setting_form_value(form, field.name+"_markup", "")))
			}
		}
		tool.Do_insert_auth_history(tx, config.IP, "edit_set (phrase)")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
