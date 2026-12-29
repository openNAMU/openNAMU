package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_user_head_reset_post(config tool.Config, skin_name string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) {
		return tool.Api_error_require_auth("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		User_save(tx, config.IP, "custom_css", "")
		User_save(tx, config.IP, "custom_css_"+skin_name, "")
		User_delete(tx, config.IP, "head")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
