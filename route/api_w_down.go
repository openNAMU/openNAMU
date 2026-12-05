package route

import (
	"sort"

	"opennamu/route/tool"
)

// Api_w_down_result는 하위 문서 목록 결과다.
type Api_w_down_result struct {
	Response tool.Api_status `json:"response"`
	Data     []string        `json:"data"`
}

func Api_w_down(config tool.Config, doc_name string) Api_w_down_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return Api_w_down_result{Response: tool.Api_status_require_auth, Data: []string{}}
	}

	rows := tool.Query_DB(
		db,
		"select title from data where title like ? escape '!'",
		Move_all_like_escape(doc_name)+"/%",
	)
	defer rows.Close()

	title_list := []string{}

	for rows.Next() {
		var title string

		err := rows.Scan(&title)
		if err != nil {
			panic(err)
		}

		if !tool.Check_acl(db, title, "", "render", config.IP) {
			continue
		}

		title_list = append(title_list, title)
	}

	sort.Strings(title_list)

	return Api_w_down_result{Response: tool.Api_status_ok, Data: title_list}
}
