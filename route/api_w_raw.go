package route

import (
	"opennamu/route/tool"
)

// Api_w_raw_result는 문서 원문 결과다.
type Api_w_raw_result struct {
	Response tool.Api_status `json:"response"`
	Exist    *bool           `json:"exist,omitempty"`
	Title    string          `json:"title,omitempty"`
	Data     *string         `json:"data,omitempty"`
}

// Data_string은 원문 문자열을 반환한다(없으면 빈 문자열).
func (result Api_w_raw_result) Data_string() string {
	if result.Data == nil {
		return ""
	}
	return *result.Data
}

func Api_w_raw(config tool.Config, doc_name string, exist_check string, rev string) Api_w_raw_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if rev != "" && !tool.Check_permission(db, "history_view", config.IP) {
		return Api_w_raw_result{Response: tool.Api_status_require_auth}
	}
	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return Api_w_raw_result{Response: tool.Api_status_require_auth}
	}

	if exist_check != "" {
		title := ""
		exist := tool.QueryRow_DB(
			db,
			"select title from data where title = ? collate nocase",
			[]any{&title},
			doc_name,
		)
		return Api_w_raw_result{Response: tool.Api_status_ok, Exist: &exist, Data: &title}
	}

	exist := false
	data := ""
	hide := ""
	if rev != "" {
		exist = tool.QueryRow_DB(
			db,
			"select data, hide from history where title = ? and id = ?",
			[]any{&data, &hide},
			doc_name, rev,
		)
	} else {
		exist = tool.QueryRow_DB(
			db,
			"select data from data where title = ?",
			[]any{&data},
			doc_name,
		)
	}

	if !exist {
		return Api_w_raw_result{Response: tool.Api_status_not_exist}
	}
	if hide != "" && !tool.Check_permission(db, "hidel", config.IP) {
		return Api_w_raw_result{Response: tool.Api_status_require_auth}
	}

	return Api_w_raw_result{Response: tool.Api_status_ok, Title: doc_name, Data: &data}
}
