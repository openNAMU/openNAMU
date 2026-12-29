package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_user_field_delete_post(config tool.Config, field string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) {
		return tool.Api_error_require_auth("")
	}
	remove_email_2fa := field == "email" && User_value(db, config.IP, "2fa") == "email"
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		User_delete(tx, config.IP, field)
		if remove_email_2fa {
			User_delete(tx, config.IP, "2fa")
		}
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
