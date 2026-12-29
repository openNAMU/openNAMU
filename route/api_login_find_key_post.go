package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_login_find_key_post(config tool.Config, user_id string, password string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if user_id == "" || password == "" {
		return tool.Api_error_general("")
	}
	password_hash := tool.Password_encode(db, password, tool.Get_user_encode(db, user_id))
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		User_save(tx, user_id, "pw", password_hash)
		User_delete(tx, user_id, "2fa")
		User_delete(tx, user_id, "2fa_pw")
		User_delete(tx, user_id, "2fa_pw_encode")
		User_delete(tx, user_id, "random_key")
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
