package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

func Api_bbs_w_page_view_post(config tool.Config, set_id string, set_code string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if _, allowed := Bbs_post_view_auth(db, set_id, set_code, config.IP); !allowed {
		return tool.Api_error_require_auth("")
	}

	if err := Bbs_board_write_transaction(db, set_id, set_code, func(tx *sql.Tx) error {
		result, err := tx.Exec(
			tool.DB_change("update bbs_data set set_data = set_data + 1 where set_name = 'view_count' and set_id = ? and set_code = ?"),
			set_id,
			set_code,
		)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rows > 0 {
			return nil
		}
		_, err = tx.Exec(
			tool.DB_change("insert into bbs_data (set_name, set_id, set_code, set_data) values ('view_count', ?, ?, ?)"),
			set_id,
			set_code,
			"1",
		)
		return err
	}); err != nil {
		if errors.Is(err, bbs_board_missing_error) {
			return tool.Api_error_not_exist("bbs")
		}
		panic(err)
	}

	return nil
}
