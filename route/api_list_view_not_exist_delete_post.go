package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_list_view_not_exist_delete_post(config tool.Config) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "owner", config.IP) {
		return tool.Api_error_require_auth("")
	}

	suspicious_condition, suspicious_args := tool.Get_view_not_exist_suspicious_condition("data_set.doc_name")
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(
			tool.DB_change("delete from data_set where set_name = 'view_count' and not exists (select 1 from data d where d.title = data_set.doc_name) and "+suspicious_condition),
			suspicious_args...,
		); err != nil {
			return err
		}
		tool.Do_insert_auth_history(tx, config.IP, "list_view_not_exist_suspicious_delete")
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
