package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_bbs_w_delete(config tool.Config, set_id string, set_code string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	bbs_name := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_set where set_id = ? and set_name = 'bbs_name'",
		[]any{&bbs_name},
		set_id,
	) {
		return tool.Api_error_not_exist("bbs")
	}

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

	user_id := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'user_id' and set_id = ? and set_code = ?",
		[]any{&user_id},
		set_id,
		set_code,
	) {
		return tool.Api_error_not_exist("post")
	}

	delete_allowed := tool.Check_permission(db, "bbs_delete", config.IP)
	if set_id == report_bbs_id && tool.Check_permission(db, "bbs_manage", config.IP) {
		delete_allowed = true
	}
	if !delete_allowed {
		return tool.Api_error_require_auth("")
	}

	if err := Bbs_board_write_transaction(db, set_id, set_code, func(tx *sql.Tx) error {
		for _, value := range []struct {
			query string
			args  []any
		}{
			{
				"delete from user_set where name = 'bbs_watchlist' and data = ?",
				[]any{Bbs_watch_key(set_id, set_code)},
			},
			{
				"delete from user_set where name = 'bbs_bookmark' and data = ?",
				[]any{Bbs_watch_key(set_id, set_code)},
			},
			{
				"delete from bbs_data where set_id = ? and set_code = ?",
				[]any{set_id, set_code},
			},
			{
				"delete from bbs_set where set_id = ? and set_code = ?",
				[]any{set_id, set_code},
			},
			{
				"delete from bbs_data where set_id = ? or set_id like ?",
				[]any{set_id + "-" + set_code, set_id + "-" + set_code + "-%"},
			},
		} {
			if _, err := tx.Exec(tool.DB_change(value.query), value.args...); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		if err == bbs_board_missing_error {
			return tool.Api_error_not_exist("bbs")
		}
		panic(err)
	}
	tool.Search_bbs_index_update(db, set_id, set_code)

	return nil
}
