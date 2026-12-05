package route

import (
	"database/sql"
	"opennamu/route/tool"
)

func Api_history_language(db *sql.DB) map[string]string {
	language_name_list := []string{
		"normal",
		"edit",
		"move",
		"delete",
		"revert",
		"r1",
		"setting",
		"user",
		"user_document",
		"file",
		"category",
		"view",
		"raw",
		"compare",
		"history",
		"hide",
		"history_delete",
		"send_edit",
	}
	language_data := map[string]string{}
	for _, name := range language_name_list {
		language_data[name] = tool.Get_language(db, name, false)
	}
	return language_data
}

func Api_history_auth_from_info(auth_info map[string]bool) map[string]bool {
	return map[string]bool{
		"owner": auth_info["owner"],
		"hidel": auth_info["hidel"],
	}
}

func Api_history_auth(db *sql.DB, ip string) map[string]bool {
	return Api_history_auth_from_info(tool.Get_auth_info(db, ip))
}

// Api_list_history_result는 문서 역사 목록 결과다.
type Api_list_history_result struct {
	Response tool.Api_status   `json:"response"`
	Language map[string]string `json:"language,omitempty"`
	Auth     map[string]bool   `json:"auth,omitempty"`
	Data     [][]string        `json:"data"`
}

func Api_list_history(config tool.Config, doc_name string, set_type string, num string) Api_list_history_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	// 요청자 권한 정보는 한 번만 조회해 검사와 응답에 함께 쓴다.
	auth_info := tool.Get_auth_info(db, config.IP)

	if !tool.Check_permission_with_auth("history_view", auth_info) {
		return Api_list_history_result{Response: tool.Api_status_require_auth, Data: [][]string{}}
	}

	if !tool.Check_acl_with_auth(db, doc_name, "", "render", config.IP, auth_info) {
		return Api_list_history_result{Response: tool.Api_status_require_auth, Data: [][]string{}}
	}

	page_int := tool.Str_to_int(num)
	if page_int > 0 {
		page_int = (page_int * 50) - 50
	} else {
		page_int = 0
	}

	var rows *sql.Rows

	if set_type == "edit" {
		set_type = ""
	}

	if set_type == "normal" {
		rows = tool.Query_DB(
			db,
			"select id, title, date, ip, send, leng, hide, type from history where title = ? order by id + 0 desc limit ?, 50",
			doc_name, page_int,
		)
	} else {
		rows = tool.Query_DB(
			db,
			"select id, title, date, ip, send, leng, hide, type from history where title = ? and type = ? order by id + 0 desc limit ?, 50",
			doc_name, set_type, page_int,
		)
	}
	defer rows.Close()

	data_list := [][]string{}

	admin_auth := tool.Check_permission_with_auth("hidel", auth_info)
	ip_parser_temp := map[string][]string{}

	for rows.Next() {
		var id string
		var title string
		var date string
		var ip string
		var send string
		var leng string
		var hide string
		var type_data string

		err := rows.Scan(&id, &title, &date, &ip, &send, &leng, &hide, &type_data)
		if err != nil {
			panic(err)
		}

		var ip_pre string
		var ip_render string

		if _, ok := ip_parser_temp[ip]; ok {
			ip_pre = ip_parser_temp[ip][0]
			ip_render = ip_parser_temp[ip][1]
		} else {
			ip_pre = tool.IP_preprocess(db, ip, config.IP)[0]
			ip_render = tool.IP_parser(db, ip, config.IP)

			ip_parser_temp[ip] = []string{ip_pre, ip_render}
		}

		if hide == "" || admin_auth {
			data_list = append(data_list, []string{
				id,
				title,
				date,
				ip_pre,
				send,
				leng,
				hide,
				ip_render,
				type_data,
			})
		} else {
			data_list = append(data_list, []string{"", "", "", "", "", "", hide, "", ""})
		}
	}

	return Api_list_history_result{
		Response: tool.Api_status_ok,
		Language: Api_history_language(db),
		Auth:     Api_history_auth_from_info(auth_info),
		Data:     data_list,
	}
}
