package route

import (
	"opennamu/route/tool"
)

// Api_w_random_result는 무작위 문서 결과다.
type Api_w_random_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_w_random(config tool.Config) Api_w_random_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	title := ""
	exist := tool.QueryRow_DB(
		db,
		"select title from data where title not like 'user:%' and title not like 'category:%' and title not like 'file:%' and not exists (select 1 from back where back.type = 'redirect' and back.link = data.title) order by random() limit 1",
		[]any{&title},
	)

	new_data := Api_w_random_result{Response: tool.Api_status_not_exist, Data: ""}
	if exist {
		new_data.Response = tool.Api_status_ok
		new_data.Data = title
	}

	return new_data
}

func Api_w_random_category(config tool.Config, category_name string) Api_w_random_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	title := ""
	tool.QueryRow_DB(
		db,
		"select distinct title from back where link = ? and (type = 'cat' or type = 'cat_manual' or type = '') and title not like 'user:%' and title not like 'category:%' and title not like 'file:%' order by random() limit 1",
		[]any{&title},
		category_name,
	)

	return Api_w_random_result{Response: tool.Api_status_ok, Data: title}
}
