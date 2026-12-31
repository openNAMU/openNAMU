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

	if err := tool.DB_transaction_retry(db, func(tx *sql.Tx) error {
		suspicious_condition, suspicious_args := tool.Get_view_not_exist_suspicious_condition("v.doc_name")
		rows, err := tx.Query(
			tool.DB_change(
				"select distinct v.doc_name from data_set v where v.set_name = 'view_count' and "+tool.Get_except_document_name_SQL("v.doc_name")+" and not exists (select 1 from data d where d.title = v.doc_name) and "+suspicious_condition,
			),
			suspicious_args...,
		)
		if err != nil {
			return err
		}
		doc_names := []string{}
		for rows.Next() {
			doc_name := ""
			if err := rows.Scan(&doc_name); err != nil {
				_ = rows.Close()
				return err
			}
			doc_names = append(doc_names, doc_name)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}

		for _, doc_name := range doc_names {
			if _, err := tx.Exec(
				tool.DB_change("delete from data_set where doc_name = ? and set_name = 'view_count'"),
				doc_name,
			); err != nil {
				return err
			}
		}
		tool.Do_insert_auth_history(tx, config.IP, "list_view_not_exist_suspicious_delete")
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
