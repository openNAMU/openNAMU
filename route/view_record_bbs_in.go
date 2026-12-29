package route

import (
	"opennamu/route/tool"
	"strconv"
)

func View_record_bbs_in(config tool.Config, user_name string, set_id string, page string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_data, api_err := Api_record_bbs_in(config, user_name, set_id, page)
	if api_err != nil {
		return tool.Get_error_page(db, config, "auth")
	}

	data_list := api_data.Data
	data_html := ""
	bbs_name := Api_bbs_num_to_name(db, set_id).Data

	for _, set_code := range data_list {
		api_data := Api_bbs_w(config, set_id, set_code)
		api_data_in := api_data.Data
		title := api_data_in["title"]
		date := api_data_in["date"]
		link := `<a href="/bbs/w/` + tool.Url_parser(set_id) + `/` + tool.Url_parser(set_code) + `">` + tool.HTML_escape(title) + `</a>`
		data_html += tool.Get_list_ui(link, date, "", "")
	}
	page_int := tool.Str_to_int(page)
	has_next := false
	if len(data_list) == 50 {
		next_api_data, next_api_err := Api_record_bbs_in(config, user_name, set_id, strconv.Itoa(page_int+1))
		has_next = next_api_err == nil && len(next_api_data.Data) > 0
	}
	data_html += tool.Get_page_control(db, page_int, len(data_list), 50, "/record_bbs_in/"+tool.Url_parser(set_id)+"/"+tool.Url_parser(user_name)+"/{}", has_next)

	return tool.Get_template(
		db,
		config,
		user_name,
		data_html,
		[]any{"(" + bbs_name + ") (" + tool.Get_language(db, "bbs_record", true) + ")"},
		[][]any{{"user/" + tool.Url_parser(user_name), tool.Get_language(db, "user_tool", true)}},
		map[string]string{},
	)
}
