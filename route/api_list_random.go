package route

import (
	"opennamu/route/tool"
)

// Api_list_random_result는 무작위 문서 목록 결과다.
type Api_list_random_result struct {
	Response tool.Api_status `json:"response"`
	Data     []string        `json:"data"`
}

func Api_list_random(config tool.Config, list_count int) Api_list_random_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	data_list := []string{}

	rows := tool.Query_DB(
		db,
		"select title from data where title not like 'user:%' and title not like 'category:%' and title not like 'file:%' and not exists (select 1 from back where back.type = 'redirect' and back.link = data.title) order by random() limit ?",
		list_count,
	)
	defer rows.Close()

	for rows.Next() {
		var title string

		err := rows.Scan(&title)
		if err != nil {
			panic(err)
		}

		data_list = append(data_list, title)
	}

	return Api_list_random_result{Response: tool.Api_status_ok, Data: data_list}
}
