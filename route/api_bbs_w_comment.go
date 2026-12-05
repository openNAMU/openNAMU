package route

import "opennamu/route/tool"

// Api_bbs_w_comment_result는 댓글 목록 결과다.
type Api_bbs_w_comment_result struct {
	Response tool.Api_status     `json:"response"`
	Data     []map[string]string `json:"data"`
}

// Api_bbs_w_comment_length_result는 댓글 수 결과다.
type Api_bbs_w_comment_length_result struct {
	Response tool.Api_status `json:"response"`
	Comment  string          `json:"comment"`
	Reply    string          `json:"reply"`
	Data     int             `json:"data"`
}

func Api_bbs_w_comment(config tool.Config, do_type string, sub_code string) Api_bbs_w_comment_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if do_type == "" || do_type == "normal" {
		do_type = "around"
	}
	set_id, set_code, exists := Bbs_post_location(db, sub_code)
	if !exists {
		return Api_bbs_w_comment_result{Response: tool.Api_status_not_exist, Data: []map[string]string{}}
	}
	if _, allowed := Bbs_post_view_auth(db, set_id, set_code, config.IP); !allowed {
		return Api_bbs_w_comment_result{Response: tool.Api_status_require_auth, Data: []map[string]string{}}
	}

	temp_data := Api_bbs_w_comment_all(config, sub_code, true, do_type)
	return Api_bbs_w_comment_result{Response: tool.Api_status_ok, Data: temp_data.Data}
}

// Api_bbs_w_comment_length_check preserves the legacy length-mode not-exist
// response ({"response":"not exist","data":[]}) before the length payload runs.
func Api_bbs_w_comment_length_check(config tool.Config, sub_code string) (Api_bbs_comment_list_result, bool) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if _, _, exists := Bbs_post_location(db, sub_code); !exists {
		return Api_bbs_comment_list_result{Response: tool.Api_status_not_exist, Data: []map[string]string{}}, true
	}

	return Api_bbs_comment_list_result{}, false
}

func Api_bbs_w_comment_length(config tool.Config, sub_code string) Api_bbs_w_comment_length_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	set_id, set_code, exists := Bbs_post_location(db, sub_code)
	if !exists {
		return Api_bbs_w_comment_length_result{Response: tool.Api_status_not_exist, Comment: "0", Reply: "0", Data: 0}
	}
	if _, allowed := Bbs_post_view_auth(db, set_id, set_code, config.IP); !allowed {
		return Api_bbs_w_comment_length_result{Response: tool.Api_status_require_auth, Comment: "0", Reply: "0", Data: 0}
	}

	comment_length := "0"
	tool.QueryRow_DB(
		db,
		"select count(*) from bbs_data where set_name = 'comment_date' and set_id = ? order by set_code + 0 desc",
		[]any{&comment_length},
		sub_code,
	)

	reply_length := "0"
	tool.QueryRow_DB(
		db,
		"select count(*) from bbs_data where set_name = 'comment_date' and set_id like ? order by set_code + 0 desc",
		[]any{&reply_length},
		sub_code+"-%",
	)

	length_int := tool.Str_to_int(comment_length) + tool.Str_to_int(reply_length)

	return Api_bbs_w_comment_length_result{
		Response: tool.Api_status_ok,
		Comment:  comment_length,
		Reply:    reply_length,
		Data:     length_int,
	}
}
