package route

import "opennamu/route/tool"

// Api_list_recent_discuss_result는 최근 토론 목록 결과다.
type Api_list_recent_discuss_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data"`
}

func Api_list_recent_discuss_bbs(config tool.Config, limit string, num string, set_type string) Api_list_recent_discuss_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_acl(db, thread_bbs_id, "", "bbs_view", config.IP) {
		return Api_list_recent_discuss_result{Response: tool.Api_status_require_auth, Data: [][]string{}}
	}

	limit_int := tool.Str_to_int(limit)
	if limit_int > 50 || limit_int < 1 {
		limit_int = 50
	}
	page := tool.Str_to_int(num)
	if page < 1 {
		page = 1
	}
	offset := (tool.Bbs_page_normalize(page) - 1) * limit_int

	condition := ""
	switch set_type {
	case "close":
		condition = " and coalesce((select set_data from bbs_data prefix_data where prefix_data.set_name = 'prefix' and prefix_data.set_id = document_data.set_id and prefix_data.set_code = document_data.set_code limit 1), '') = '닫힘'"
	case "open":
		condition = " and coalesce((select set_data from bbs_data prefix_data where prefix_data.set_name = 'prefix' and prefix_data.set_id = document_data.set_id and prefix_data.set_code = document_data.set_code limit 1), '') != '닫힘'"
	}
	if !tool.Check_permission(db, "bbs_post_manage", config.IP) {
		condition += " and not exists (select 1 from bbs_data blind_data where blind_data.set_name = 'blind' and blind_data.set_data = 'O' and blind_data.set_id = document_data.set_id and blind_data.set_code = document_data.set_code)"
	}

	rows := tool.Query_DB(
		db,
		"select document_data.set_data, coalesce((select set_data from bbs_data title_data where title_data.set_name = 'title' and title_data.set_id = document_data.set_id and title_data.set_code = document_data.set_code limit 1), ''), coalesce((select set_data from bbs_data date_data where date_data.set_name = 'date' and date_data.set_id = document_data.set_id and date_data.set_code = document_data.set_code limit 1), ''), document_data.set_code, case when coalesce((select set_data from bbs_data prefix_data where prefix_data.set_name = 'prefix' and prefix_data.set_id = document_data.set_id and prefix_data.set_code = document_data.set_code limit 1), '') = '닫힘' then 'O' else '' end, case when coalesce((select set_data from bbs_data agree_prefix_data where agree_prefix_data.set_name = 'prefix' and agree_prefix_data.set_id = document_data.set_id and agree_prefix_data.set_code = document_data.set_code limit 1), '') = '합의' then 'O' else '' end from bbs_data document_data where document_data.set_id = ? and document_data.set_name = 'document'"+condition+" order by (select set_data from bbs_data date_data where date_data.set_name = 'date' and date_data.set_id = document_data.set_id and date_data.set_code = document_data.set_code limit 1) desc limit ?, ?",
		thread_bbs_id,
		offset,
		limit_int,
	)
	defer rows.Close()

	data_list := [][]string{}
	auth_info := tool.Get_auth_info(db, config.IP)
	for rows.Next() {
		var title string
		var sub string
		var date string
		var code string
		var stop string
		var agree string
		if rows.Scan(&title, &sub, &date, &code, &stop, &agree) != nil {
			continue
		}

		// 문서별 view ACL이 걸린 문서의 토론은 목록에서 제외한다.
		if !tool.Check_acl_with_auth(db, title, "", "render", config.IP, auth_info) {
			continue
		}

		comment_set_id := thread_bbs_id + "-" + code
		ip := ""
		id := ""
		tool.QueryRow_DB(db, "select set_data from bbs_data where set_name = 'comment_user_id' and set_id = ? order by set_code + 0 desc limit 1", []any{&ip}, comment_set_id)
		tool.QueryRow_DB(db, "select set_code from bbs_data where set_name = 'comment' and set_id = ? order by set_code + 0 desc limit 1", []any{&id}, comment_set_id)

		ip_pre := ""
		ip_render := ""
		if ip != "" {
			ip_pre = tool.IP_preprocess(db, ip, config.IP)[0]
			ip_render = tool.IP_parser(db, ip, config.IP)
		}
		data_list = append(data_list, []string{title, sub, date, code, stop, ip_pre, ip_render, id, agree})
	}

	return Api_list_recent_discuss_result{Response: tool.Api_status_ok, Data: data_list}
}
