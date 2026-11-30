package route

import (
	"strings"

	"opennamu/route/tool"
)

func View_main_search(config tool.Config, keyword string, num string, search_type string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if keyword == "" {
		return tool.Get_redirect("/")
	}

	title_href := "/search_page/1/" + tool.Url_parser(keyword)
	data_href := "/search_data_page/1/" + tool.Url_parser(keyword)

	title_label := "(" + tool.Get_language(db, "search_document_name", true) + ")"
	data_label := "(" + tool.Get_language(db, "search_document_data", true) + ")"

	title_link := `<div><a href="` + title_href + `">` + title_label + `</a></div>`
	data_link := `<div><a href="` + data_href + `">` + data_label + `</a></div>`

	if search_type == "title" {
		title_link = `<div><a href="` + title_href + `"><strong>` + title_label + `</strong></a></div>`
	} else if search_type == "data" {
		data_link = `<div><a href="` + data_href + `"><strong>` + data_label + `</strong></a></div>`
	}

	data_html := `
        <form method="post">
            <div><label for="main_search_keyword">` + tool.Get_language(db, "search", true) + `</label></div>
            <div><input id="main_search_keyword" class="opennamu_width_200 __ON_INPUT__" name="search" value="` + tool.HTML_escape(keyword) + `"></div><hr class="main_hr">
            <div><button class="__ON_BUTTON__" type="submit">` + tool.Get_language(db, "search", true) + `</button></div>
        </form>
        <hr class="main_hr">
        ` + title_link + `
        <hr class="main_hr">
        ` + data_link + `
        <hr class="main_hr">
    `

	name_new := ""
	if strings.HasPrefix(keyword, "분류:") {
		name_new = strings.ReplaceAll(keyword, "분류:", "category:")
	} else if strings.HasPrefix(keyword, "사용자:") {
		name_new = strings.ReplaceAll(keyword, "사용자:", "user:")
	} else if strings.HasPrefix(keyword, "파일:") {
		name_new = strings.ReplaceAll(keyword, "파일:", "file:")
	}

	if name_new != "" {
		data_html += `<div><a href="/search_page/1/` + tool.Url_parser(name_new) + `">(` + tool.HTML_escape(name_new) + `)</a></div><hr class="main_hr">`
	}

	data_api_exist := Api_w_raw(config, keyword, "true", "")
	data_api_exist_in, _ := data_api_exist["data"].(string)

	main_document_name := keyword
	link_id := `class="opennamu_not_exist_link"`
	if data_api_exist_in != "" {
		link_id = ""
		main_document_name = data_api_exist_in
	}

	data_html += `
        <ul>
            <li>
                ` + tool.Get_language(db, "go", true) + ` : <a ` + link_id + ` href="/w/` + tool.Url_parser(main_document_name) + `">` + tool.HTML_escape(main_document_name) + `</a>
            </li>
        </ul>
    `

	data_api := Api_func_search(config, keyword, num, search_type)
	data_api_in, _ := data_api["data"].([]string)
	data_list := Api_func_search_ui(config, data_api_in, keyword, search_type)

	data_html += "<ul>"
	has_next, _ := data_api["has_next"].(bool)
	if len(data_list) == 0 {
		data_html += "<li>" + tool.Get_language(db, "search_no_result", true) + "</li>"
	}
	for _, in_data := range data_list {
		title := in_data["title"]
		data_html += "<li><a href=\"/w/" + tool.Url_parser(title) + "\">" + in_data["title_html"] + "</a>"
		if in_data["search_snippet_html"] != "" {
			data_html += "<div>" + in_data["search_snippet_html"] + "</div>"
		}
		data_html += "</li>"
	}

	data_html += "</ul>"

	num_int := tool.Str_to_int(num)

	if search_type == "title" {
		data_html += tool.Get_page_control(
			db,
			num_int,
			len(data_api_in),
			50,
			"/search_page/{}/"+tool.Url_parser(keyword),
			has_next,
		)
	} else {
		data_html += tool.Get_page_control(
			db,
			num_int,
			len(data_api_in),
			50,
			"/search_data_page/{}/"+tool.Url_parser(keyword),
			has_next,
		)
	}

	// 검색 결과 첫 문서의 관련 문서를 문서 하단과 같은 파이프라인으로 보여준다.
	if len(data_api_in) > 0 {
		related_api := Api_func_search_related(config, data_api_in[0])
		if related_response, ok := related_api["response"].(string); ok && related_response == "ok" {
			if related_names, ok := related_api["data"].([]string); ok {
				shown_titles := map[string]bool{main_document_name: true}
				for _, title := range data_api_in {
					shown_titles[title] = true
				}

				filtered_names := make([]string, 0, len(related_names))
				for _, name := range related_names {
					if !shown_titles[name] {
						filtered_names = append(filtered_names, name)
					}
				}

				if related_html := View_related_documents_html(db, config, data_api_in[0], filtered_names); related_html != "" {
					data_html += related_html
				}
			}
		}
	}

	out := tool.Get_template(
		db,
		config,
		keyword,
		data_html,
		[]any{"(" + tool.Get_language(db, "search", true) + ")"},
		[][]any{
			{"other", tool.Get_language(db, "return", true)},
		},
		map[string]string{},
	)

	return out
}
