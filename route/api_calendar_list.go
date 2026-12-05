package route

import (
	"opennamu/route/tool"
)

// Api_calendar_list_result는 캘린더 목록 결과다.
type Api_calendar_list_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data"`
}

func Api_calendar_list(config tool.Config) (Api_calendar_list_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_calendar_list_result{Data: [][]string{}}
	if !Calendar_view_allowed(db, config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	rows := tool.Query_DB(
		db,
		`select n.set_id, n.set_data, coalesce(s.set_data, '')
		from calendar n
		left join calendar s on s.set_id = n.set_id and s.set_code = '' and s.set_name = 'subject'
		where n.set_code = '' and n.set_name = 'name'
		order by n.set_id + 0 desc`,
	)
	defer rows.Close()

	data_list := [][]string{}
	for rows.Next() {
		id := ""
		name := ""
		subject := ""
		if err := rows.Scan(&id, &name, &subject); err != nil {
			panic(err)
		}

		data_list = append(data_list, []string{id, name, subject})
	}

	return_data.Response = tool.Api_status_ok
	return_data.Data = data_list
	return return_data, nil
}
