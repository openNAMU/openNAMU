package route

import (
	"opennamu/route/tool"
)

func View_external_host_check_dead(config tool.Config, page_str string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_backlink", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	api_data := Api_external_host_check_dead_list(config, page_str)
	response, _ := api_data["response"].(string)
	if response == "require auth" {
		return tool.Get_error_page(db, config, "auth")
	} else if response != "ok" {
		return tool.Get_error_page(db, config, "error")
	}

	data_list, _ := api_data["data"].([][]string)
	total, _ := api_data["total"].(int)
	page := tool.Str_to_int(page_str)
	if page < 1 {
		page = 1
	}

	data_html := `<p>` + lang("ext_link_check_help") + `</p>` + Main_hr()
	data_html += `<a href="/setting/ext_link">(` + lang("ext_link_check") + `)</a> ` +
		`<a href="/ext_backlink_hosts">(` + lang("exter_link") + `)</a>` + Main_hr()

	if len(data_list) == 0 {
		data_html += `<p>` + lang("ext_link_empty") + `</p>`
	} else {
		data_html += "<ul>"
		for _, data := range data_list {
			doc_name := data[0]
			host := data[1]
			fail_since := data[2]
			last_checked := data[3]
			last_code := data[4]

			data_html += `<li><a href="/w/` + tool.Url_parser(doc_name) + `">` + tool.HTML_escape(doc_name) + `</a>`
			data_html += ` | ` + lang("ext_link_host") + ` : ` + tool.HTML_escape(host)
			data_html += ` | ` + lang("ext_link_fail_since") + ` : ` + tool.HTML_escape(fail_since)
			data_html += ` | ` + lang("ext_link_last_checked") + ` : ` + tool.HTML_escape(last_checked)
			data_html += ` | ` + lang("ext_link_result") + ` : ` + tool.HTML_escape(last_code)
			data_html += `</li>`
		}
		data_html += "</ul>"
	}

	data_html += tool.Get_page_control(
		db,
		page,
		len(data_list),
		external_host_check_page_size,
		"/ext_backlink_dead/{}",
		page*external_host_check_page_size < total,
	)

	return tool.Get_template(
		db,
		config,
		lang("ext_link_dead_list"),
		data_html,
		[]any{},
		[][]any{
			{"setting/ext_link", lang("ext_link_check")},
			{"setting", tool.Get_language(db, "return", true)},
		},
		map[string]string{},
	)
}
