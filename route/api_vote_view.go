package route

import (
	"strings"

	"opennamu/route/tool"
)

type Api_vote_view_data struct {
	Name     string `json:"name"`
	Subject  string `json:"subject"`
	Data     string `json:"data"`
	Type     string `json:"type"`
	End_date string `json:"end_date"`
}

type Api_vote_view_result struct {
	Response tool.Api_status    `json:"response"`
	Data     Api_vote_view_data `json:"data"`
}

func Api_vote_view(config tool.Config, set_id string) (Api_vote_view_result, *tool.Api_error) {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	name := ""
	subject := ""
	data := ""
	type_str := ""

	tool.Query_row_DB(
		db,
		`select name, subject, data, type from vote where id = ? and user = ""`,
		[]any{&name, &subject, &data, &type_str},
		set_id,
	)

	if name == "" && subject == "" && data == "" && type_str == "" {
		return Api_vote_view_result{}, tool.Api_error_general("not found")
	}

	end_date := ""
	tool.Query_row_DB(
		db,
		`select data from vote where id = ? and name = "end_date" and type = "option"`,
		[]any{&end_date},
		set_id,
	)

	time_db := ""
	time_field := strings.Fields(end_date)
	if len(time_field) > 0 {
		time_db = time_field[0]
	}

	return Api_vote_view_result{
		Response: tool.Api_status_ok,
		Data: Api_vote_view_data{
			Name:     name,
			Subject:  subject,
			Data:     data,
			Type:     type_str,
			End_date: time_db,
		},
	}, nil
}
