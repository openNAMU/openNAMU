package route

import "opennamu/route/tool"

// Api_bbs_w_page_view_result는 게시글 조회수 결과다.
type Api_bbs_w_page_view_result struct {
	Response tool.Api_status `json:"response"`
	Data     int             `json:"data"`
}

func Api_bbs_w_page_view(config tool.Config, set_id string, set_code string) Api_bbs_w_page_view_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_bbs_w_page_view_result{Response: tool.Api_status_ok}
	if _, allowed := Bbs_post_view_auth(db, set_id, set_code, config.IP); !allowed {
		return Api_bbs_w_page_view_result{Response: tool.Api_status_require_auth, Data: 0}
	}

	page_view := 0
	page_view_str := ""

	tool.QueryRow_DB(
		db,
		"select set_data from bbs_data where set_name = 'view_count' and set_id = ? and set_code = ?",
		[]any{&page_view_str},
		set_id,
		set_code,
	)

	page_view = tool.Str_to_int(page_view_str)

	return_data.Data = page_view

	return return_data
}
