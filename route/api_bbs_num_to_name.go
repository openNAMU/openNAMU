package route

import (
	"database/sql"
	"opennamu/route/tool"
)

// Api_bbs_num_to_name_result는 게시판 이름 결과다.
type Api_bbs_num_to_name_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_bbs_num_to_name(db *sql.DB, set_id string) Api_bbs_num_to_name_result {
	bbs_name := ""

	tool.QueryRow_DB(
		db,
		"select set_data from bbs_set where set_id = ? and set_name = 'bbs_name'",
		[]any{&bbs_name},
		set_id,
	)
	if set_id == "0" {
		bbs_name = tool.Get_language(db, "wiki_comment_bbs", true)
	} else if set_id == "-1" {
		bbs_name = tool.Get_language(db, "thread_bbs", true)
	} else if set_id == "-2" {
		bbs_name = tool.Get_language(db, "report_bbs", true)
	}

	return Api_bbs_num_to_name_result{Response: tool.Api_status_ok, Data: bbs_name}
}
