package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_user_email_check_post(config tool.Config, key string, email string, input_key string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) {
		return tool.Api_error_require_auth("")
	}
	if key == "" || email == "" || !tool.Secure_compare(key, input_key) {
		return tool.Api_error_general("key error")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		User_delete(tx, config.IP, "email")
		User_save(tx, config.IP, "email", email)
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
