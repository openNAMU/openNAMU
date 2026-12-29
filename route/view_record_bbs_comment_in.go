package route

import (
	"opennamu/route/tool"
	"strconv"
)

func View_record_bbs_comment_in(config tool.Config, user_name string, set_id string, page string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_data, api_err := Api_record_bbs_comment_in(config, user_name, set_id, page)
	if api_err != nil {
		return tool.Get_error_page(db, config, "auth")
	}

	data_list := api_data.Data
	data_html := ""
	bbs_name := Api_bbs_num_to_name(db, set_id).Data

	for _, data := range data_list {
		bbs_id := data[0]
		post_id := data[1]
		comment_id := data[2] + "-" + data[3]
		comment_date := data[4]
		_, _, comment_code, valid := Bbs_comment_storage_location(data[2], data[3])
		api_data := Api_bbs_w(config, set_id, post_id)
		api_data_in := api_data.Data
		title := api_data_in["title"]
		anchor := ""
		if valid {
			anchor = "#" + tool.Url_parser(comment_code)
		}
		link := `<a href="/bbs/w/` + tool.Url_parser(bbs_id) + `/` + tool.Url_parser(post_id) + anchor + `">` + tool.HTML_escape(title) + `</a>`
		data_html += tool.Get_list_ui(link, comment_date, comment_id, "")
	}
	page_int := tool.Str_to_int(page)
	has_next := false
	if len(data_list) == 50 {
		next_api_data, next_api_err := Api_record_bbs_comment_in(config, user_name, set_id, strconv.Itoa(page_int+1))
		has_next = next_api_err == nil && len(next_api_data.Data) > 0
	}
	data_html += tool.Get_page_control(db, page_int, len(data_list), 50, "/record_bbs_comment_in/"+tool.Url_parser(set_id)+"/"+tool.Url_parser(user_name)+"/{}", has_next)

	return tool.Get_template(
		db,
		config,
		user_name,
		data_html,
		[]any{"(" + bbs_name + ") (" + tool.Get_language(db, "bbs_comment_record", true) + ")"},
		[][]any{{"user/" + tool.Url_parser(user_name), tool.Get_language(db, "user_tool", true)}},
		map[string]string{},
	)
}
