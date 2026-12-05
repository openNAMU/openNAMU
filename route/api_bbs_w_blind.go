package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

// Api_bbs_blind_result는 숨김 토글 결과다.
type Api_bbs_blind_result struct {
	Response tool.Api_status `json:"response"`
	Blind    *string         `json:"data,omitempty"`
}

func Api_bbs_w_blind_post(config tool.Config, set_id string, set_code string, blind bool) Api_bbs_blind_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_bbs_blind_result{Response: tool.Api_status_ok}
	if !tool.Check_permission(db, "bbs_post_manage", config.IP) {
		return_data.Response = tool.Api_status("require auth")
		return return_data
	}

	_, exists := tool.Get_bbs_data_value(db, set_id, set_code, "title")
	if !exists {
		return_data.Response = tool.Api_status("not exist")
		blind_value := "post"
		return_data.Blind = &blind_value
		return return_data
	}

	if err := Bbs_board_write_transaction(db, set_id, set_code, func(tx *sql.Tx) error {
		blind_value := ""
		blind_exists := tool.QueryRow_DB(tx, "select set_data from bbs_data where set_name = 'blind' and set_id = ? and set_code = ?", []any{&blind_value}, set_id, set_code)
		if blind {
			if blind_exists {
				_, err := tx.Exec(tool.DB_change("update bbs_data set set_data = 'O' where set_name = 'blind' and set_id = ? and set_code = ?"), set_id, set_code)
				return err
			}
			_, err := tx.Exec(tool.DB_change("insert into bbs_data (set_name, set_id, set_code, set_data) values ('blind', ?, ?, 'O')"), set_id, set_code)
			return err
		}
		_, err := tx.Exec(tool.DB_change("delete from bbs_data where set_name = 'blind' and set_id = ? and set_code = ?"), set_id, set_code)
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
