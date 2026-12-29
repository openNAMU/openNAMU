package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_history_delete_post(config tool.Config, doc_name string, rev string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "history_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}

	revision, ok := History_revision_value(rev)
	if !ok || doc_name == "" {
		return tool.Api_error_general("invalid revision")
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from history where id = ? and title = ?"), revision, doc_name); err != nil {
			return err
		}
		tool.Do_insert_auth_history(tx, config.IP, "history_delete ("+doc_name+" r"+revision+")")
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
