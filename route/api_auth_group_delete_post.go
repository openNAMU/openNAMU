package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_auth_group_delete_post(config tool.Config, name string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.Auth_group_name_default(name) {
		return tool.New_api_error(tool.Api_status("default"), "")
	}
	if !tool.Check_permission(db, "auth_group_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if !tool.Check_permission(db, "owner", config.IP) {
		existing_owner := ""
		if tool.Query_row_DB(db, "select acl from alist where name = ? and acl = 'owner' limit 1", []any{&existing_owner}, name) {
			return tool.Api_error_require_auth("")
		}
	}
	if tool.Auth_group_in_use(db, name) {
		return tool.Api_error_general("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from alist where name = ?"), name); err != nil {
			return err
		}
		tool.Do_insert_auth_history(tx, config.IP, "auth_group_delete ("+name+")")
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
