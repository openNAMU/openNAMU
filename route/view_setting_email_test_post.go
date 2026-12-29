package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func View_setting_email_test_post(config tool.Config, form map[string]string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_data := Api_func_email_post(
		config,
		Setting_form_value(form, "email", ""),
		Setting_form_value(form, "title", ""),
		Setting_form_value(form, "data", ""),
	)
	if api_data.Response == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}
	message := tool.Get_language(db, "error", true)
	if api_data.Response == tool.Api_status_ok {
		message = tool.Get_language(db, "ok", true)
	}

	return View_setting_email_test_result(db, config, message)
}

func View_setting_email_test_result(db *sql.DB, config tool.Config, message string) string {
	return Setting_page(db, config, tool.Get_language(db, "email_test", true), message, "setting/external")
}
