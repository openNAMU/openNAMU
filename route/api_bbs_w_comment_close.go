package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

func Api_bbs_w_comment_close(config tool.Config, set_id string, set_code string, closed bool) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	title := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'title' and set_id = ? and set_code = ?",
		[]any{&title},
		set_id,
		set_code,
	) {
		return tool.Api_error_not_exist("post")
	}

	if !tool.Check_permission(db, "bbs_comment_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if set_id == thread_bbs_id || (Bbs_is_special_board(set_id) && set_id != "0") {
		return tool.Api_error_general("not allowed")
	}

	if err := Bbs_board_write_transaction(db, set_id, set_code, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from bbs_data where set_name = 'comment_close' and set_id = ? and set_code = ?"), set_id, set_code); err != nil {
			return err
		}
		if closed {
			if _, err := tx.Exec(tool.DB_change("insert into bbs_data (set_name, set_code, set_id, set_data) values ('comment_close', ?, ?, '1')"), set_code, set_id); err != nil {
				return err
			}
		}
		Bbs_post_last_activity_update(tx, set_id, set_code, tool.Get_time())
		return nil
	}); err != nil {
		if errors.Is(err, bbs_board_missing_error) {
			return tool.Api_error_not_exist("bbs")
		}
		panic(err)
	}

	return nil
}
