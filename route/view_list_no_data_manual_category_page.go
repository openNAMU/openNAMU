package route

import (
	"strings"

	"opennamu/route/tool"
)

func View_list_no_data_manual_category_page(config tool.Config, page string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	page_num := List_extra_page_number(page)
	offset := (page_num - 1) * 50
	rows := tool.Get_no_data_manual_category_rows(db, offset)
	body := strings.Builder{}
	count := 0
	for rows.Next() {
		name, category_count := "", ""
		if rows.Scan(&name, &category_count) == nil {
			body.WriteString(tool.Get_list_ui(
				`<a href="/w/`+tool.Url_parser(name)+`">`+tool.HTML_escape(name)+`</a>`,
				tool.Get_language(db, "category_count", true)+" : "+tool.HTML_escape(category_count),
				"",
				"",
			))
			count++
		}
	}
	rows.Close()
	if count == 0 {
		body.WriteString(tool.Get_language(db, "data_missing", true))
	}

	body.WriteString(tool.Get_page_control(db, page_num, count, 50, "/list/document/manual_category/{}"))
	return List_extra_page(db, config, tool.Get_language(db, "no_data_manual_category_list", true), body.String())
}
