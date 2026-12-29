package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

func Api_bbs_w_comment_pinned(config tool.Config, set_id string, set_code string, comment_code string, toggle bool) Api_bbs_pin_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	return_data := Api_bbs_pin_result{}

	if comment_code == "" {
		return_data.Response = tool.Api_status("not exist")
		return_data.Data = "comment"

		return return_data
	}

	comment_set_id, comment_set_code, exists := Bbs_search_comment_location(set_id, set_code, comment_code)
	if !exists {
		return_data.Response = tool.Api_status("not exist")
		return_data.Data = "comment"

		return return_data
	}

	comment := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'comment' and set_id = ? and set_code = ?",
		[]any{&comment},
		comment_set_id,
		comment_set_code,
	) || comment == "" {
		return_data.Response = tool.Api_status("not exist")
		return_data.Data = "comment"

		return return_data
	}

	if !tool.Check_permission(db, "bbs_comment_manage", config.IP) {
		return_data.Response = tool.Api_status("require auth")

		return return_data
	}

	if toggle {
		if err := Bbs_board_write_transaction(db, set_id, set_code, func(tx *sql.Tx) error {
			pinned := ""
			pinned_exist := tool.Query_row_DB(tx, "select set_data from bbs_data where set_name = 'pinned' and set_id = ? and set_code = ?", []any{&pinned}, comment_set_id, comment_set_code)
			if pinned_exist {
				_, err := tx.Exec(tool.DB_change("delete from bbs_data where set_name = 'pinned' and set_id = ? and set_code = ?"), comment_set_id, comment_set_code)
				return err
			}
			_, err := tx.Exec(tool.DB_change("insert into bbs_data (set_name, set_code, set_id, set_data) values ('pinned', ?, ?, ?)"), comment_set_code, comment_set_id, tool.Get_time())
			return err
		}); err != nil {
			if errors.Is(err, bbs_board_missing_error) {
				return Api_bbs_pin_result{Response: tool.Api_status_not_exist, Data: "bbs"}
			}
			panic(err)
		}
	}

	pinned := ""
	pinned_exist := tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'pinned' and set_id = ? and set_code = ?",
		[]any{&pinned},
		comment_set_id,
		comment_set_code,
	)

	return_data.Response = tool.Api_status("ok")
	if pinned_exist {
		return_data.Data = "pinned_release"
	} else {
		return_data.Data = "pinned"
	}

	return return_data
}
