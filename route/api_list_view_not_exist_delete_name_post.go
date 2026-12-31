package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

func Api_list_view_not_exist_delete_name_post(config tool.Config, doc_name string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "owner", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if doc_name == "" {
		return tool.Api_error_general("invalid document")
	}
	lower_name := strings.ToLower(doc_name)
	if strings.HasPrefix(lower_name, "file:") || strings.HasPrefix(lower_name, "category:") || strings.HasPrefix(lower_name, "user:") || !tool.Document_view_name_suspicious(doc_name) {
		return tool.Api_error_not_exist("")
	}

	var api_err *tool.Api_error
	if err := tool.DB_transaction_retry(db, func(tx *sql.Tx) error {
		existing_title := ""
		err := tx.QueryRow(
			tool.DB_change("select title from data where title = ? limit 1"),
			doc_name,
		).Scan(&existing_title)
		if err == nil {
			api_err = tool.Api_error_general("not allowed")
			return nil
		}
		if err != sql.ErrNoRows {
			return err
		}

		result, err := tx.Exec(
			tool.DB_change("delete from data_set where doc_name = ? and set_name = 'view_count'"),
			doc_name,
		)
		if err != nil {
			return err
		}
		removed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if removed == 0 {
			api_err = tool.Api_error_not_exist("")
			return nil
		}
		tool.Do_insert_auth_history(tx, config.IP, "list_view_not_exist_suspicious_delete_one")
		return nil
	}); err != nil {
		panic(err)
	}

	return api_err
}
