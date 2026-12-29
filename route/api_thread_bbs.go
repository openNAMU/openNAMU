package route

import (
	"database/sql"

	"opennamu/route/tool"
)

const thread_bbs_id = "-1"

func Api_thread_bbs(config tool.Config, tool_name string, topic_num string, s_num string, e_num string) (Api_bbs_comment_list_result, *tool.Api_error) {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_acl(db, thread_bbs_id, "", "bbs_view", config.IP) {
		return Api_bbs_comment_list_result{}, tool.Api_error_require_auth("")
	}

	title := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'title' and set_id = ? and set_code = ?",
		[]any{&title},
		thread_bbs_id,
		topic_num,
	) {
		return Api_bbs_comment_list_result{}, tool.Api_error_not_exist("thread")
	}

	if !Bbs_thread_document_viewable(db, thread_bbs_id, topic_num, config.IP) {
		return Api_bbs_comment_list_result{}, tool.Api_error_require_auth("")
	}

	if tool_name == "length" {
		length_data, length_err := Api_thread_bbs_length(config, topic_num)
		return Api_bbs_comment_list_result{Response: length_data.Response}, length_err
	}

	comment_api := Api_bbs_w_comment_all(config, thread_bbs_id+"-"+topic_num, true, "around")
	comments := comment_api.Data
	admin_auth := tool.Check_permission(db, "bbs_comment_manage", config.IP)
	data_list := []map[string]string{}

	for _, comment := range comments {
		comment_code := comment["code"]
		if tool_name == "top" && comment["top"] != "O" {
			continue
		}
		if s_num != "" && e_num != "" {
			code := tool.Str_to_int(comment_code)
			if code < tool.Str_to_int(s_num) || code > tool.Str_to_int(e_num) {
				continue
			}
		}

		data := comment["comment"]
		if comment["blind"] == "O" && !admin_auth {
			data = ""
		}

		data_list = append(data_list, map[string]string{
			"id":                     topic_num,
			"code":                   comment_code,
			"comment":                data,
			"comment_date":           comment["comment_date"],
			"comment_user_id":        comment["comment_user_id"],
			"comment_user_id_render": comment["comment_user_id_render"],
			"blind":                  comment["blind"],
			"top":                    comment["top"],
		})
	}

	return Api_bbs_comment_list_result{Response: tool.Api_status_ok, Data: data_list}, nil
}

func Thread_bbs_root_exists(db *sql.DB, topic_num string) bool {
	title := ""
	return tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'title' and set_id = ? and set_code = ?",
		[]any{&title},
		thread_bbs_id,
		topic_num,
	)
}

type Api_thread_bbs_length_result struct {
	Response tool.Api_status `json:"response"`
	Comment  string          `json:"comment"`
	Reply    string          `json:"reply"`
	Data     int             `json:"data"`
}

type Api_thread_bbs_not_exist_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

type Api_thread_bbs_length_blocked struct {
	Denied  *Api_bbs_comment_list_result
	Missing *Api_thread_bbs_not_exist_result
}

func Api_thread_bbs_length_check(config tool.Config, topic_num string) (Api_thread_bbs_length_blocked, bool) {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	denied := func() (Api_thread_bbs_length_blocked, bool) {
		return Api_thread_bbs_length_blocked{Denied: &Api_bbs_comment_list_result{Response: tool.Api_status_require_auth, Data: []map[string]string{}}}, true
	}

	if !tool.Check_acl(db, thread_bbs_id, "", "bbs_view", config.IP) {
		return denied()
	}
	title := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'title' and set_id = ? and set_code = ?",
		[]any{&title},
		thread_bbs_id,
		topic_num,
	) {
		return Api_thread_bbs_length_blocked{Missing: &Api_thread_bbs_not_exist_result{Response: tool.Api_status_not_exist, Data: "thread"}}, true
	}
	if !Bbs_thread_document_viewable(db, thread_bbs_id, topic_num, config.IP) {
		return denied()
	}

	return Api_thread_bbs_length_blocked{}, false
}

func Api_thread_bbs_length(config tool.Config, topic_num string) (Api_thread_bbs_length_result, *tool.Api_error) {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_acl(db, thread_bbs_id, "", "bbs_view", config.IP) {
		return Api_thread_bbs_length_result{}, tool.Api_error_require_auth("")
	}
	title := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'title' and set_id = ? and set_code = ?",
		[]any{&title},
		thread_bbs_id,
		topic_num,
	) {
		return Api_thread_bbs_length_result{}, tool.Api_error_not_exist("thread")
	}
	if !Bbs_thread_document_viewable(db, thread_bbs_id, topic_num, config.IP) {
		return Api_thread_bbs_length_result{}, tool.Api_error_require_auth("")
	}

	length := "0"
	tool.Query_row_DB(
		db,
		"select count(*) from bbs_data where set_name = 'comment' and set_id = ?",
		[]any{&length},
		thread_bbs_id+"-"+topic_num,
	)

	return Api_thread_bbs_length_result{
		Response: tool.Api_status_ok,
		Comment:  length,
		Reply:    "0",
		Data:     tool.Str_to_int(length),
	}, nil
}
