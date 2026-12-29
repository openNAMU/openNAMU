package route

import (
	"strings"

	"opennamu/route/tool"
)

func View_list_file_page(config tool.Config, page string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	page_num := List_extra_page_number(page)
	offset := (page_num - 1) * 50
	rows := tool.Get_data_file_rows(db, offset, true)
	body := strings.Builder{}
	body.WriteString(`<a href="/list/file/unlinked">(` + tool.Get_language(db, "unlinked_file_list", true) + `)</a><hr class="main_hr">`)
	body.WriteString(`<ul>`)
	count := 0
	for rows.Next() {
		name := ""
		if rows.Scan(&name) != nil {
			continue
		}
		body.WriteString(`<li><a href="/w/` + tool.Url_parser(name) + `">` + tool.HTML_escape(name) + `</a></li>`)
		count++
	}
	rows.Close()
	if count == 0 {
		body.WriteString(`<li>` + tool.Get_language(db, "data_missing", true) + `</li>`)
	}
	body.WriteString(`</ul>`)
	body.WriteString(tool.Get_page_control(db, page_num, count, 50, "/list/file/{}"))
	return List_extra_page(db, config, tool.Get_language(db, "file_list", true), body.String())
}
