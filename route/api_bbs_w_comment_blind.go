package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

func Api_bbs_w_comment_blind_post(config tool.Config, set_id string, set_code string, comment_code string, blind bool) Api_bbs_blind_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	return_data := Api_bbs_blind_result{Response: tool.Api_status_ok}
	if !tool.Check_permission(db, "bbs_comment_manage", config.IP) {
		return_data.Response = tool.Api_status("require auth")
		return return_data
	}

	comment_set_id, comment_set_code, exists := Bbs_search_comment_location(set_id, set_code, comment_code)
	if !exists {
		return_data.Response = tool.Api_status("not exist")
		blind_value := "comment"
		return_data.Blind = &blind_value
		return return_data
	}

	comment, comment_exists := tool.Get_bbs_data_value(db, comment_set_id, comment_set_code, "comment")
	if !comment_exists || comment == "" {
		return_data.Response = tool.Api_status("not exist")
		blind_value := "comment"
		return_data.Blind = &blind_value
		return return_data
	}

	if err := Bbs_board_write_transaction(db, set_id, set_code, func(tx *sql.Tx) error {
		blind_value := ""
		blind_exists := tool.Query_row_DB(tx, "select set_data from bbs_data where set_name = 'blind' and set_id = ? and set_code = ?", []any{&blind_value}, comment_set_id, comment_set_code)
		if blind {
			if blind_exists {
				_, err := tx.Exec(tool.DB_change("update bbs_data set set_data = 'O' where set_name = 'blind' and set_id = ? and set_code = ?"), comment_set_id, comment_set_code)
				return err
			}
			_, err := tx.Exec(tool.DB_change("insert into bbs_data (set_name, set_id, set_code, set_data) values ('blind', ?, ?, 'O')"), comment_set_id, comment_set_code)
			return err
		}
		_, err := tx.Exec(tool.DB_change("delete from bbs_data where set_name = 'blind' and set_id = ? and set_code = ?"), comment_set_id, comment_set_code)
		return err
	}); err != nil {
		if errors.Is(err, bbs_board_missing_error) {
			missing := "bbs"
			return Api_bbs_blind_result{Response: tool.Api_status_not_exist, Blind: &missing}
		}
		panic(err)
	}

	return_data.Response = tool.Api_status("ok")
	if blind {
		blind_value := "O"
		return_data.Blind = &blind_value
	} else {
		blind_value := ""
		return_data.Blind = &blind_value
	}
	return return_data
}
