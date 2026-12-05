package route

import "opennamu/route/tool"

// Api_bbs_w_comment_make_result는 문서 댓글 글 생성 결과다.
type Api_bbs_w_comment_make_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_bbs_w_comment_make(config tool.Config, doc_name string) Api_bbs_w_comment_make_result {
	config_copy := config
	config_copy.IP = "Tool:System"

	data_api := Api_bbs_w_post(config_copy, "0", doc_name, "")
	data_api_in := data_api.Data

	return Api_bbs_w_comment_make_result{Response: tool.Api_status_ok, Data: data_api_in}
}
