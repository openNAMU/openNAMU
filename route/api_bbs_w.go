package route

import (
	"opennamu/route/tool"
)

// Api_bbs_w_result는 게시글 데이터 결과다.
type Api_bbs_w_result struct {
	Response tool.Api_status   `json:"response"`
	Data     map[string]string `json:"data"`
}

func Api_bbs_w(config tool.Config, set_id string, set_code string) Api_bbs_w_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	rows := tool.Query_DB(
		db,
		"select set_name, set_data from bbs_data where set_id = ? and set_code = ?",
		set_id,
		set_code,
	)
	defer rows.Close()

	data_list := map[string]string{}
	user_id := ""

	for rows.Next() {
		var set_name string
		var set_data string

		err := rows.Scan(&set_name, &set_data)
		if err != nil {
			panic(err)
		}
		if set_name == tool.Bbs_post_creation_time_name {
			continue
		}

		if set_name == "user_id" {
			user_id = set_data
			var ip_pre string
			var ip_render string

			ip_pre = tool.IP_preprocess(db, set_data, config.IP)[0]
			ip_render = tool.Get_user_profile_image_ui(db, set_data) + tool.IP_parser(db, set_data, config.IP)

			data_list["user_id"] = ip_pre
			data_list["user_id_render"] = ip_render
		} else if set_name == "tag" {
			if data_list["tags"] != "" {
				data_list["tags"] += ", "
			}
			data_list["tags"] += set_data
		} else {
			data_list[set_name] = set_data
		}
	}

	if !tool.Check_acl(db, set_id, "", "bbs_view", config.IP) || !Bbs_post_view_allowed(db, set_id, set_code, user_id, config.IP, nil) || !Bbs_thread_document_viewable(db, set_id, set_code, config.IP) {
		return Api_bbs_w_result{Response: tool.Api_status_require_auth, Data: map[string]string{}}
	}

	return Api_bbs_w_result{Response: tool.Api_status_ok, Data: data_list}
}
