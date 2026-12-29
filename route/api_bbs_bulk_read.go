package route

import (
	"database/sql"

	"opennamu/route/tool"
)

type Api_bbs_bulk_board_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
}

func Bbs_bulk_any_permission(db *sql.DB, config tool.Config, set_id string) bool {
	if tool.Check_permission(db, "bbs_post_manage", config.IP) || tool.Check_permission(db, "bbs_pin", config.IP) {
		return true
	}
	if tool.Check_permission(db, "bbs_delete", config.IP) {
		return true
	}

	return set_id == report_bbs_id && tool.Check_permission(db, "bbs_manage", config.IP)
}

func Api_bbs_bulk_board(config tool.Config, set_id string) (Api_bbs_bulk_board_result, *tool.Api_error) {
	return_data := Api_bbs_bulk_board_result{}
	if set_id == "" {
		return return_data, tool.Api_error_general("invalid data")
	}

	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !Bbs_bulk_any_permission(db, config, set_id) {
		return return_data, tool.Api_error_require_auth("")
	}

	board_name := ""
	if !tool.Query_row_DB(db, "select set_data from bbs_set where set_id = ? and set_name = 'bbs_name'", []any{&board_name}, set_id) {
		return return_data, tool.Api_error_not_exist("")
	}

	return Api_bbs_bulk_board_result{Response: tool.Api_status_ok, Data: board_name}, nil
}

type Api_bbs_bulk_boards_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data,omitempty"`
}

func Api_bbs_bulk_boards(config tool.Config, set_id string) (Api_bbs_bulk_boards_result, *tool.Api_error) {
	return_data := Api_bbs_bulk_boards_result{}
	if set_id == "" {
		return return_data, tool.Api_error_general("invalid data")
	}

	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !Bbs_bulk_any_permission(db, config, set_id) {
		return return_data, tool.Api_error_require_auth("")
	}

	rows := tool.Query_DB(db, "select set_id, set_data from bbs_set where set_name = 'bbs_name' and set_id not in ('0', '-1', '-2') order by set_id + 0 asc")
	defer rows.Close()

	data_list := [][]string{}
	for rows.Next() {
		board_id := ""
		board_name := ""
		if err := rows.Scan(&board_id, &board_name); err != nil {
			continue
		}
		data_list = append(data_list, []string{board_id, board_name})
	}

	return Api_bbs_bulk_boards_result{Response: tool.Api_status_ok, Data: data_list}, nil
}
