package route

import "opennamu/route/tool"

// Api_w_comment_ui_result는 문서 댓글 UI 결과다.
type Api_w_comment_ui_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_w_comment_ui(config tool.Config, doc_name string) (Api_w_comment_ui_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	comment_data, api_err := Api_w_comment(config, doc_name)
	if api_err != nil {
		return Api_w_comment_ui_result{}, api_err
	}

	return Api_w_comment_ui_result{Response: tool.Api_status_ok, Data: View_bbs_in_w_comment(db, config, "0", comment_data.Data, "", 1)}, nil
}
