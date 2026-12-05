package route

import (
	"database/sql"

	"opennamu/route/tool"
)

// Api_w_set_reset_result는 문서 설정 초기화 결과다.
type Api_w_set_reset_result struct {
	Response tool.Api_status   `json:"response"`
	Language map[string]string `json:"language"`
}

func Api_w_set_reset(config tool.Config, doc_name string) Api_w_set_reset_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	ip := config.IP

	if tool.Check_permission(db, "owner", ip) {
		if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
			if _, err := tx.Exec(tool.DB_change("delete from acl where title = ?"), doc_name); err != nil {
				return err
			}
			if _, err := tx.Exec(tool.DB_change("delete from data_set where doc_name = ? and set_name = 'acl_date'"), doc_name); err != nil {
				return err
			}
			for _, set_name := range []string{"document_markup", "document_top", "document_top_markup", "document_editor_top", "document_editor_top_markup"} {
				if _, err := tx.Exec(tool.DB_change("delete from data_set where doc_name = ? and set_name = ?"), doc_name, set_name); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			panic(err)
		}

		return Api_w_set_reset_result{
			Response: tool.Api_status_ok,
			Language: map[string]string{
				"reset": tool.Get_language(db, "reset", false),
			},
		}
	} else {
		return Api_w_set_reset_result{
			Response: tool.Api_status_require_auth,
			Language: map[string]string{
				"authority_error": tool.Get_language(db, "authority_error", false),
			},
		}
	}
}
