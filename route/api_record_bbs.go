package route

import "opennamu/route/tool"

// Api_record_list_result는 기록 목록 조회 결과다.
type Api_record_list_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data"`
}

// Api_record_list_flat_result는 한 줄짜리 기록 목록 결과다.
type Api_record_list_flat_result struct {
	Response tool.Api_status `json:"response"`
	Data     []string        `json:"data"`
}

func Api_record_bbs(config tool.Config, user_name string, page string) (Api_record_list_result, *tool.Api_error) {
	if !Record_bbs_allowed(config, user_name) {
		return Api_record_list_result{Data: [][]string{}}, tool.Api_error_require_auth("")
	}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	page_int := tool.Str_to_int(page)
	num := 0
	if page_int*50 > 0 {
		num = page_int*50 - 50
	}

	rows := tool.Query_DB(
		db,
		`select u.set_id, coalesce(max(d.set_data), '') as date
		 from bbs_data u
		 left join bbs_data d on d.set_name = 'date' and d.set_id = u.set_id and d.set_code = u.set_code
		 where u.set_name = 'user_id' and u.set_data = ? and (u.set_id + 0 > 0 or u.set_id in ('0', '-1'))
		 group by u.set_id
		 order by u.set_id + 0 desc
		 limit ?, 50`,
		user_name,
		num,
	)
	defer rows.Close()

	data_list := [][]string{}

	for rows.Next() {
		var set_id string
		var date string

		err := rows.Scan(&set_id, &date)
		if err != nil {
			panic(err)
		}

		data_list = append(data_list, []string{set_id, date})
	}

	result_data := Api_record_list_result{Response: tool.Api_status_ok, Data: data_list}

	return result_data, nil
}
