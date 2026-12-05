package route

import (
	"database/sql"

	"opennamu/route/tool"
)

// Api_w_page_view_result는 조회수 결과다.
type Api_w_page_view_result struct {
	Response tool.Api_status `json:"response"`
	Data     int             `json:"data"`
}

func Api_w_page_view(config tool.Config, doc_name string) Api_w_page_view_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return Api_w_page_view_result{Response: tool.Api_status_ok, Data: Document_page_view_read(db, doc_name)}
}

func Document_page_view_read(db *sql.DB, doc_name string) int {
	pv_continue := tool.Get_setting(db, "not_use_view_count", "")
	if len(pv_continue) > 0 && pv_continue[0][0] != "" {
		return 0
	}

	page_view_str := ""
	tool.QueryRow_DB(
		db,
		"select set_data from data_set where doc_name = ? and set_name = 'view_count' and doc_rev = ''",
		[]any{&page_view_str},
		doc_name,
	)

	return tool.Str_to_int(page_view_str)
}
