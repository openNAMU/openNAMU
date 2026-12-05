package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

// Api_bbs_pin_result는 고정 토글 결과다.
type Api_bbs_pin_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
}

func Api_bbs_w_pinned(config tool.Config, set_id string, set_code string, toggle bool) Api_bbs_pin_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_bbs_pin_result{}

	bbs_name := ""
	if !tool.QueryRow_DB(
		db,
		"select set_data from bbs_set where set_id = ? and set_name = 'bbs_name'",
		[]any{&bbs_name},
		set_id,
	) {
		return_data.Response = tool.Api_status("not exist")
		return_data.Data = "bbs"

		return return_data
	}

	title := ""
	if !tool.QueryRow_DB(
		db,
		"select set_data from bbs_data where set_name = 'title' and set_id = ? and set_code = ?",
		[]any{&title},
		set_id,
		set_code,
	) {
		return_data.Response = tool.Api_status("not exist")
		return_data.Data = "post"

		return return_data
	}

	user_id := ""
	if !tool.QueryRow_DB(
		db,
		"select set_data from bbs_data where set_name = 'user_id' and set_id = ? and set_code = ?",
		[]any{&user_id},
		set_id,
		set_code,
	) {
		return_data.Response = tool.Api_status("not exist")
		return_data.Data = "post"

		return return_data
	}

	if !tool.Check_permission(db, "bbs_pin", config.IP) {
		return_data.Response = tool.Api_status("require auth")

		return return_data
	}

	if toggle {
		if err := Bbs_board_write_transaction(db, set_id, set_code, func(tx *sql.Tx) error {
			pinned := ""
			pinned_exist := tool.QueryRow_DB(tx, "select set_data from bbs_data where set_name = 'pinned' and set_id = ? and set_code = ?", []any{&pinned}, set_id, set_code)
			if pinned_exist {
				_, err := tx.Exec(tool.DB_change("delete from bbs_data where set_name = 'pinned' and set_id = ? and set_code = ?"), set_id, set_code)
				return err
			}
			_, err := tx.Exec(tool.DB_change("insert into bbs_data (set_name, set_code, set_id, set_data) values ('pinned', ?, ?, ?)"), set_code, set_id, tool.Get_time())
			return err
		}); err != nil {
			if errors.Is(err, bbs_board_missing_error) {
				return Api_bbs_pin_result{Response: tool.Api_status_not_exist, Data: "bbs"}
			}
			panic(err)
		}
	}

	pinned := ""
	pinned_exist := tool.QueryRow_DB(
		db,
		"select set_data from bbs_data where set_name = 'pinned' and set_id = ? and set_code = ?",
		[]any{&pinned},
		set_id,
		set_code,
	)

	return_data.Response = tool.Api_status("ok")
	if pinned_exist {
		return_data.Data = "pinned_release"
	} else {
		return_data.Data = "pinned"
	}

	return return_data
}
