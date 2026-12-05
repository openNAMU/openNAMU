package route

import (
	"database/sql"
	"opennamu/route/tool"
)

// Api_vote_list_result는 투표 목록 결과다.
type Api_vote_list_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data"`
	Has_next bool            `json:"has_next"`
}

func Api_vote_list(config tool.Config, set_type string, num_str string) (Api_vote_list_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	page := tool.Str_to_int(num_str)
	num := 0
	if page*50 > 0 {
		num = page*50 - 50
	}

	if set_type == "" {
		set_type = "open"
	}

	var rows *sql.Rows
	if set_type == "open" {
		rows = tool.Query_DB(
			db,
			`select name, id, type from vote where type = "open" or type = "n_open" or type = "secret_open" order by id + 0 desc limit ?, 51`,
			num,
		)
	} else {
		rows = tool.Query_DB(
			db,
			`select name, id, type from vote where type = "close" or type = "n_close" or type = "secret_close" order by id + 0 desc limit ?, 51`,
			num,
		)
	}
	defer rows.Close()

	data_list := [][]string{}
	for rows.Next() {
		var name string
		var id string
		var type_str string

		err := rows.Scan(&name, &id, &type_str)
		if err != nil {
			panic(err)
		}

		data_list = append(data_list, []string{
			name,
			id,
			type_str,
		})
	}

	has_next := len(data_list) > 50
	if has_next {
		data_list = data_list[:50]
	}

	return Api_vote_list_result{Response: tool.Api_status_ok, Data: data_list, Has_next: has_next}, nil
}
