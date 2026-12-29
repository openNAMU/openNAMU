package route

import (
	"database/sql"
	"strconv"

	"opennamu/route/tool"
)

func Api_bbs_make(config tool.Config, bbs_name string, bbs_type string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "bbs_create", config.IP) {
		return tool.Api_error_require_auth("")
	}

	if !tool.Arr_in_str([]string{"comment", "thread"}, bbs_type) {
		bbs_type = "comment"
	}
	set_id := ""
	if err := Bbs_board_id_allocation_transaction(db, func(tx *sql.Tx) error {
		last_id := "1"
		tool.Query_row_DB(
			tx,
			`select set_id from bbs_set where set_name = "bbs_name" order by set_id + 0 desc`,
			[]any{&last_id},
		)
		new_id := tool.Str_to_int(last_id) + 1
		if new_id <= 0 {
			new_id = 1
		}
		set_id = strconv.Itoa(new_id)
		for _, value := range [][]any{
			{"bbs_name", bbs_name},
			{"bbs_type", bbs_type},
		} {
			if _, err := tx.Exec(
				tool.DB_change("insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', ?, ?)"),
				value[0],
				set_id,
				value[1],
			); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
