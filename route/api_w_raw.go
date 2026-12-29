package route

import (
	"opennamu/route/tool"
)

type Api_w_raw_result struct {
	Response tool.Api_status `json:"response"`
	Exist    *bool           `json:"exist,omitempty"`
	Title    string          `json:"title,omitempty"`
	Data     *string         `json:"data,omitempty"`
}

func (result Api_w_raw_result) Data_string() string {
	if result.Data == nil {
		return ""
	}
	return *result.Data
}

func Api_w_raw(config tool.Config, doc_name string, exist_check string, rev string) Api_w_raw_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	auth_info := config.Auth_info
	if auth_info == nil {
		auth_info = tool.Get_auth_info(db, config.IP)
	}

	if rev != "" && !tool.Check_permission_with_auth("history_view", auth_info) {
		return Api_w_raw_result{Response: tool.Api_status_require_auth}
	}
	if !tool.Check_acl_with_auth(db, doc_name, "", "render", config.IP, auth_info) {
		return Api_w_raw_result{Response: tool.Api_status_require_auth}
	}

	if exist_check != "" {
		title := ""
		exist := tool.Query_row_DB(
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
		exist = tool.Query_row_DB(
			db,
			"select data, hide from history where title = ? and id = ?",
			[]any{&data, &hide},
			doc_name, rev,
		)
	} else {
		exist = tool.Query_row_DB(
			db,
			"select data from data where title = ?",
			[]any{&data},
			doc_name,
		)
	}

	if !exist {
		return Api_w_raw_result{Response: tool.Api_status_not_exist}
	}
	if hide != "" && !tool.Check_permission_with_auth("hidel", auth_info) {
		return Api_w_raw_result{Response: tool.Api_status_require_auth}
	}

	return Api_w_raw_result{Response: tool.Api_status_ok, Title: doc_name, Data: &data}
}
