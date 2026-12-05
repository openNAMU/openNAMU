package route

import (
	"opennamu/route/tool"
)

// Api_calendar_view_result는 캘린더 한 달 조회 결과다.
type Api_calendar_view_result struct {
	Response tool.Api_status   `json:"response"`
	Data     map[string]string `json:"data,omitempty"`
	Events   [][]string        `json:"events"`
}

func Api_calendar_view(config tool.Config, id string, month string) (Api_calendar_view_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_calendar_view_result{Events: [][]string{}}
	if !Calendar_view_allowed(db, config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	id, id_ok := Calendar_id_normalize(id)
	if !id_ok {
		return return_data, tool.Api_error_not_exist("calendar")
	}

	calendar_data, calendar_exists := Calendar_meta_get(db, id)
	if !calendar_exists {
		return return_data, tool.Api_error_not_exist("calendar")
	}

	if month == "" {
		month = tool.Get_month()
	}
	month, month_ok := tool.Calendar_month_normalize(month)
	if !month_ok {
		return return_data, tool.Api_error_general("invalid date")
	}

	month_start, next_month_start := tool.Calendar_month_range(month)
	if month_start == "" || next_month_start == "" {
		return return_data, tool.Api_error_general("invalid date")
	}

	rows := tool.Query_DB(
		db,
		`select d.set_code, d.set_data, coalesce(t.set_data, ''), coalesce(m.set_data, ''), coalesce(u.set_data, '')
		from calendar d
		left join calendar t on t.set_id = d.set_id and t.set_code = d.set_code and t.set_name = 'title'
		left join calendar m on m.set_id = d.set_id and m.set_code = d.set_code and m.set_name = 'memo'
		left join calendar u on u.set_id = d.set_id and u.set_code = d.set_code and u.set_name = 'user'
		where d.set_id = ? and d.set_name = 'date' and d.set_data >= ? and d.set_data < ?
		order by d.set_data asc, d.set_code + 0 asc`,
		id,
		month_start,
		next_month_start,
	)
	defer rows.Close()

	events := [][]string{}
	for rows.Next() {
		code := ""
		date := ""
		title := ""
		memo := ""
		user := ""
		if err := rows.Scan(&code, &date, &title, &memo, &user); err != nil {
			panic(err)
		}

		user_render := ""
		if user != "" {
			user_render = tool.Get_user_profile_image_ui(db, user) + tool.IP_parser(db, user, config.IP)
		}

		events = append(events, []string{code, date, title, memo, user, user_render})
	}

	data := map[string]string{
		"name":       calendar_data["name"],
		"subject":    calendar_data["subject"],
		"owner":      calendar_data["owner"],
		"month":      month,
		"prev_month": tool.Calendar_month_shift(month, -1),
		"next_month": tool.Calendar_month_shift(month, 1),
	}

	return_data.Response = tool.Api_status_ok
	return_data.Data = data
	return_data.Events = events
	return return_data, nil
}
