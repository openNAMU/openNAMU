package route

import (
	"strings"

	"opennamu/route/tool"
)

func View_list_view_not_exist_page(config tool.Config, page string) string {
	return View_list_view_not_exist_page_kind(config, page, "")
}

func View_list_view_not_exist_page_kind(config tool.Config, page string, kind string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_data := Api_list_view_not_exist_page_kind(config, page, kind)
	if api_data.Response == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}
	if api_data.Response != tool.Api_status_ok {
		return tool.Get_error_page(db, config, "error")
	}

	suspicious := strings.EqualFold(strings.TrimSpace(kind), "suspicious")
	is_owner := tool.Check_permission(db, "owner", config.IP)
	data_list := api_data.Data
	title := tool.Get_language(db, "page_view_not_exist", true)
	if suspicious {
		title += " (" + tool.Get_language(db, "page_view_not_exist_suspicious", true) + ")"
	}

	data_html := ""
	if is_owner {
		if suspicious {
			data_html += `<div>(<a href="/list/document/view/not_exist">` + tool.Get_language(db, "normal", true) + `</a>)</div><hr class="main_hr">`
		} else {
			data_html += `<div>(<a href="/list/document/view/not_exist?kind=suspicious">` + tool.Get_language(db, "page_view_not_exist_suspicious", true) + `</a>)</div><hr class="main_hr">`
		}
	}

	for _, data := range data_list {
		if len(data) < 2 {
			continue
		}

		left := `<a href="/w/` + tool.Url_parser(data[0]) + `">` + tool.HTML_escape(data[0]) + `</a>`
		right := tool.Get_language(db, "page_view", true) + " : " + tool.HTML_escape(data[1])
		bottom := ""
		if suspicious && is_owner {
			bottom = `<form method="post" action="/list/document/view/not_exist"><input type="hidden" name="doc_name" value="` + tool.HTML_escape(data[0]) + `"><button type="submit">` + tool.Get_language(db, "delete", true) + `</button></form>`
		}
		data_html += tool.Get_list_ui(left, right, bottom, "")
	}
	if len(data_list) == 0 {
		data_html += tool.Get_language(db, "data_missing", true)
	}

	page_url := "/list/document/view/not_exist/{}"
	if suspicious {
		page_url += "?kind=suspicious"
	}
	data_html += tool.Get_page_control(
		db,
		tool.Str_to_int(page),
		len(data_list),
		50,
		page_url,
	)

	if suspicious && is_owner && len(data_list) > 0 {
		data_html += `<hr class="main_hr"><form method="post" action="/list/document/view/not_exist"><button type="submit">` + tool.Get_language(db, "page_view_not_exist_delete_suspicious", true) + `</button></form>`
	}

	return tool.Get_template(
		db,
		config,
		title,
		data_html,
		[]any{},
		[][]any{{"other", tool.Get_language(db, "return", true)}},
		map[string]string{},
	)
}

func View_list_view_not_exist_post(config tool.Config) string {
	return View_list_view_not_exist_post_name(config, "")
}

func View_list_view_not_exist_post_name(config tool.Config, doc_name string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	var api_err *tool.Api_error
	if doc_name != "" {
		api_err = Api_list_view_not_exist_delete_name_post(config, doc_name)
	} else {
		api_err = Api_list_view_not_exist_delete_post(config)
	}
	if api_err != nil && api_err.Status == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	} else if api_err != nil {
		return tool.Get_error_page(db, config, "error")
	}

	return tool.Get_redirect("/list/document/view/not_exist?kind=suspicious")
}
