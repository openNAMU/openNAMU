package route

import (
	"database/sql"

	"opennamu/route/tool"
)

// Api_history_hidden_result는 리비전 숨김 토글 결과다.
type Api_history_hidden_result struct {
	Response tool.Api_status `json:"response"`
	Hide     string          `json:"data,omitempty"`
}

func Api_history_hidden_post(config tool.Config, doc_name string, rev string) (Api_history_hidden_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_history_hidden_result{}
	if !tool.Check_permission(db, "hidel", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	revision, ok := History_revision_value(rev)
	if !ok || doc_name == "" {
		return return_data, tool.Api_error_general("invalid revision")
	}

	hide := ""
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		tool.QueryRow_DB(tx, "select hide from history where title = ? and id = ?", []any{&hide}, doc_name, revision)
		if hide == "" {
			hide = "O"
		} else {
			hide = ""
		}
		_, err := tx.Exec(tool.DB_change("update history set hide = ? where title = ? and id = ?"), hide, doc_name, revision)
		return err
	}); err != nil {
		panic(err)
	}

	return_data.Response = tool.Api_status_ok
	return_data.Hide = hide

	return return_data, nil
}
