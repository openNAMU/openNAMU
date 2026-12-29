package route

import (
	"opennamu/route/tool"
	"strconv"
)

func View_record_bbs_comment(config tool.Config, user_name string, page string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_data, api_err := Api_record_bbs_comment(config, user_name, page)
	if api_err != nil {
		return tool.Get_error_page(db, config, "auth")
	}

	data_list := api_data.Data
	data_html := ""

	for _, data := range data_list {
		bbs_name := Api_bbs_num_to_name(db, data[0]).Data
		set_id := data[0]
		date := data[1]
		link := `<a href="/record_bbs_comment_in/` + tool.Url_parser(set_id) + `/` + tool.Url_parser(user_name) + `">` + tool.HTML_escape(bbs_name) + `</a>`
		data_html += tool.Get_list_ui(link, date, "", "")
	}

	page_int := tool.Str_to_int(page)
	has_next := false
	if len(data_list) == 50 {
		next_api_data, next_api_err := Api_record_bbs_comment(config, user_name, strconv.Itoa(page_int+1))
		has_next = next_api_err == nil && len(next_api_data.Data) > 0
	}
	data_html += tool.Get_page_control(db, page_int, len(data_list), 50, "/record_bbs_comment/"+tool.Url_parser(user_name)+"/{}", has_next)

	return tool.Get_template(
		db,
		config,
		user_name,
		data_html,
		[]any{"(" + tool.Get_language(db, "bbs_comment_record", true) + ")"},
		[][]any{{"user/" + tool.Url_parser(user_name), tool.Get_language(db, "user_tool", true)}},
		map[string]string{},
	)
}
