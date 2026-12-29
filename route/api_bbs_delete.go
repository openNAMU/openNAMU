package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

func Api_bbs_delete(config tool.Config, set_id string) *tool.Api_error {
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

	if Bbs_is_special_board(set_id) {
		return tool.Api_error_general("not allowed")
	}

	if !tool.Check_permission(db, "bbs_delete", config.IP) {
		return tool.Api_error_require_auth("")
	}

	if err := Bbs_board_write_transaction(db, set_id, "", func(tx *sql.Tx) error {
		for _, value := range []struct {
			query string
			args  []any
		}{
			{
				"delete from user_set where name = 'bbs_watchlist' and data like ?",
				[]any{set_id + "-%"},
			},
			{
				"delete from user_set where name = 'bbs_bookmark' and data like ?",
				[]any{set_id + "-%"},
			},
			{
				"delete from user_set where name = 'bbs_board_watchlist' and data = ?",
				[]any{set_id},
			},
			{
				"delete from bbs_data where set_id = ?",
				[]any{set_id},
			},
			{
				"delete from bbs_set where set_id = ?",
				[]any{set_id},
			},
			{
				"delete from bbs_data where set_id like ?",
				[]any{set_id + "-%"},
			},
		} {
			if _, err := tx.Exec(tool.DB_change(value.query), value.args...); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		if errors.Is(err, bbs_board_missing_error) {
			return tool.Api_error_not_exist("bbs")
		}
		panic(err)
	}
	tool.Search_bbs_index_delete_set(db, set_id)

	return nil
}
