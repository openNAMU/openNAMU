package route

import (
	"opennamu/route/tool"
)

// Api_w_watch_list_result는 문서 감시 목록 결과다.
type Api_w_watch_list_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data"`
}

func Api_w_watch_list(config tool.Config, name string, num_str string, do_type string) Api_w_watch_list_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	page := tool.Str_to_int(num_str)
	num := 0
	if page*50 > 0 {
		num = page*50 - 50
	}

	return_data := Api_w_watch_list_result{Response: tool.Api_status_ok, Data: [][]string{}}

	if !tool.Check_permission(db, "doc_watch_list_view", config.IP) {
		return_data.Response = tool.Api_status_require_auth
	} else {
		query := ""
		if do_type == "star_doc" {
			query = "select id from user_set where name = 'star_doc' and data = ? limit ?, 50"
		} else {
			query = "select id from user_set where name = 'watchlist' and data = ? limit ?, 50"
		}

		rows := tool.Query_DB(
			db,
			query,
			name,
			num,
		)
		defer rows.Close()

		data_list := [][]string{}
		ip_parser_temp := map[string][]string{}

		for rows.Next() {
			var user_name string

			err := rows.Scan(&user_name)
			if err != nil {
				panic(err)
			}

			var ip_pre string
			var ip_render string

			if _, ok := ip_parser_temp[user_name]; ok {
				ip_pre = ip_parser_temp[user_name][0]
				ip_render = ip_parser_temp[user_name][1]
			} else {
				ip_pre = tool.IP_preprocess(db, user_name, config.IP)[0]
				ip_render = tool.IP_parser(db, user_name, config.IP)

				ip_parser_temp[user_name] = []string{ip_pre, ip_render}
			}

			data_list = append(data_list, []string{ip_pre, ip_render})
		}

		return_data.Data = data_list
	}

	return return_data
}
