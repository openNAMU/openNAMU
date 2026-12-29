package route

import "opennamu/route/tool"

func Api_record_bbs_in(config tool.Config, user_name string, set_id string, page string) (Api_record_list_flat_result, *tool.Api_error) {
	if !Record_bbs_allowed(config, user_name) {
		return Api_record_list_flat_result{Data: []string{}}, tool.Api_error_require_auth("")
	}

	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if Bbs_is_special_board(set_id) && set_id != "0" && set_id != thread_bbs_id {
		return Api_record_list_flat_result{Data: []string{}}, tool.Api_error_require_auth("")
	}

	page_int := tool.Str_to_int(page)
	num := 0
	if page_int*50 > 0 {
		num = page_int*50 - 50
	}

	query := `select set_code from bbs_data where set_name = "user_id" and set_id = ? and set_data = ?`
	if !tool.Check_permission(db, "bbs_post_manage", config.IP) {
		query += ` and not exists (select 1 from bbs_data blind_data where blind_data.set_name = "blind" and blind_data.set_data = "O" and blind_data.set_id = bbs_data.set_id and blind_data.set_code = bbs_data.set_code)`
	}
	query += ` order by set_code + 0 desc limit ?, 50`
	rows := tool.Query_DB(
		db,
		query,
		set_id,
		user_name,
		num,
	)
	defer rows.Close()

	data_list := []string{}

	for rows.Next() {
		var set_code string

		err := rows.Scan(&set_code)
		if err != nil {
			panic(err)
		}

		data_list = append(data_list, set_code)
	}

	result_data := Api_record_list_flat_result{Data: []string{}}
	result_data.Response = tool.Api_status_ok
	result_data.Data = data_list

	return result_data, nil
}
