package route

import (
	"database/sql"
	"net/url"

	"opennamu/route/tool"
)

func Api_auth_group_post(config tool.Config, name string, values url.Values) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "auth_group_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if name == "" {
		return tool.Api_error_general("")
	}
	if !tool.Check_permission(db, "owner", config.IP) {
		existing_owner := ""
		if values.Get("owner") != "" || tool.Query_row_DB(db, "select acl from alist where name = ? and acl = 'owner' limit 1", []any{&existing_owner}, name) {
			return tool.Api_error_require_auth("")
		}
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from alist where name = ?"), name); err != nil {
			return err
		}
		for _, choice := range tool.Auth_choices() {
			if values.Get(choice.Key) != "" {
				if _, err := tx.Exec(tool.DB_change("insert into alist (name, acl) values (?, ?)"), name, choice.Key); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(tool.DB_change("insert into alist (name, acl) values (?, 'nothing')"), name); err != nil {
			return err
		}
		tool.Do_insert_auth_history(tx, config.IP, "auth_group_save ("+name+")")
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
