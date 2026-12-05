package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

const post_slow_mode_name = "post_slow_mode_seconds"

// Api_bbs_w_post_slow_mode returns the current post-level slow-mode interval
// for a post. The value is empty when no post-level slow mode is set.
// Api_bbs_w_post_slow_mode_result는 글 단위 슬로우 모드 결과다.
type Api_bbs_w_post_slow_mode_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_bbs_w_post_slow_mode(config tool.Config, set_id string, set_code string) Api_bbs_w_post_slow_mode_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "bbs_post_manage", config.IP) {
		return Api_bbs_w_post_slow_mode_result{Response: tool.Api_status_require_auth}
	}
	value, _ := tool.Get_bbs_data_value(db, set_id, set_code, post_slow_mode_name)
	return Api_bbs_w_post_slow_mode_result{Response: tool.Api_status_ok, Data: value}
}

// Api_bbs_w_post_slow_mode_put validates and stores the post-level slow-mode
// interval. It requires bbs_post_manage permission and rejects any value that
// is not an integer in [0, 86400]. On failure the previous value is kept.
func Api_bbs_w_post_slow_mode_put(config tool.Config, set_id string, set_code string, data string) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "bbs_post_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if Bbs_is_special_board(set_id) && set_id != "0" && set_id != thread_bbs_id {
		return tool.Api_error_general("not allowed")
	}
	data = tool.Bbs_slow_mode_normalize(data)
	if !tool.Bbs_slow_mode_valid(data) {
		return tool.Api_error_general("invalid bbs slow mode")
	}
	if err := Bbs_board_write_transaction(db, set_id, set_code, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from bbs_data where set_name = ? and set_id = ? and set_code = ?"), post_slow_mode_name, set_id, set_code); err != nil {
			return err
		}
		if _, err := tx.Exec(tool.DB_change("insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)"), post_slow_mode_name, set_code, set_id, data); err != nil {
			return err
		}
		tool.Do_insert_auth_history(tx, config.IP, "bbs_set ("+set_id+"/"+set_code+"/"+post_slow_mode_name+")")
		return nil
	}); err != nil {
		if errors.Is(err, bbs_board_missing_error) {
			return tool.Api_error_not_exist("bbs")
		}
		panic(err)
	}
	return nil
}
