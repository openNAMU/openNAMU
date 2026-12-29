package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_filter_delete_post(config tool.Config, kind string, name string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	spec, ok := Get_filter_spec(kind)
	if !ok {
		return tool.Api_error_general("")
	}
	if !tool.Check_permission(db, "filter_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from html_filter where html = ? and kind = ?"), name, spec.db_kind); err != nil {
			return err
		}
		if kind == "inter_wiki" {
			if _, err := tx.Exec(tool.DB_change("delete from html_filter where html = ? and kind = 'inter_wiki_sub'"), name); err != nil {
				return err
			}
		}
		tool.Do_insert_auth_history(tx, config.IP, "filter_delete ("+kind+")")
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
