package route

import (
	"strings"

	"opennamu/route/tool"
)

type Api_list_view_not_exist_page_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data"`
}

func Api_list_view_not_exist_page(config tool.Config, num string) Api_list_view_not_exist_page_result {
	return Api_list_view_not_exist_page_kind(config, num, "")
}

func Api_list_view_not_exist_page_kind(config tool.Config, num string, kind string) Api_list_view_not_exist_page_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	suspicious := false
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "", "normal":
	case "suspicious":
		suspicious = true
	default:
		return Api_list_view_not_exist_page_result{Response: tool.Api_status_invalid, Data: [][]string{}}
	}
	if suspicious && !tool.Check_permission(db, "owner", config.IP) {
		return Api_list_view_not_exist_page_result{Response: tool.Api_status_require_auth, Data: [][]string{}}
	}

	page_int := tool.Str_to_int(num)
	if page_int > 0 {
		page_int = (page_int * 50) - 50
	} else {
		page_int = 0
	}

	rows := tool.Get_view_not_exist_rows_filtered(db, page_int, suspicious)
	defer rows.Close()

	data_list := [][]string{}
	for rows.Next() {
		doc_name := ""
		view_count := ""
		if rows.Scan(&doc_name, &view_count) != nil {
			continue
		}
		data_list = append(data_list, []string{doc_name, view_count})
	}

	return Api_list_view_not_exist_page_result{Response: tool.Api_status_ok, Data: data_list}
}
