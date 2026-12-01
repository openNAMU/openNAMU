package route

import (
	"strconv"
	"strings"

	"opennamu/route/tool"
)

// View_w_blame renders the per line attribution of a document.
func View_w_blame(config tool.Config, doc_name string, rev string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "history_view", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	api_data := Api_w_blame(config, doc_name, rev)
	response, _ := api_data["response"].(string)

	if response == "require auth" {
		return tool.Get_error_page(db, config, "auth")
	} else if response == "too large" {
		return tool.Get_template(
			db,
			config,
			doc_name,
			`<p>`+tool.Get_language(db, "blame_too_large", true)+`</p>`,
			[]any{"(" + tool.Get_language(db, "blame", true) + ")"},
			[][]any{
				{"history/" + tool.Url_parser(doc_name), tool.Get_language(db, "return", true)},
			},
			map[string]string{},
		)
	} else if response != "ok" {
		return tool.Get_redirect("/history/" + tool.Url_parser(doc_name))
	}

	line_list, _ := api_data["data"].([]map[string]string)
	revision, _ := api_data["revision"].(string)
	truncated, _ := api_data["truncated"].(string)

	data_html := ""
	if truncated == "true" {
		data_html += `<p>` + tool.Get_language(db, "blame_truncated", true) + `</p>`
	}

	if len(line_list) == 0 {
		data_html += `<p>` + tool.Get_language(db, "data_missing", true) + `</p>`
	}

	if len(line_list) > 0 {
		doc_name_url := tool.Url_parser(doc_name)
		data_html += `<p>r` + tool.HTML_escape(revision) + `</p>`
		data_html += `<table style="width: 100%; border-collapse: collapse;">`
		data_html += `<tr>
			<td style="width: 40px; user-select: none;">` + tool.Get_language(db, "blame_line", true) + `</td>
			<td>` + tool.Get_language(db, "document", true) + `</td>
			<td style="width: 120px;">` + tool.Get_language(db, "blame_author", true) + `</td>
			<td style="width: 120px;">` + tool.Get_language(db, "date", true) + `</td>
			<td style="width: 60px;">` + tool.Get_language(db, "blame_revision", true) + `</td>
		</tr>`

		author_cache := map[string]string{}
		for index, line_data := range line_list {
			author_html := ""
			if line_data["ip"] != "" {
				if cached, exists := author_cache[line_data["ip"]]; exists {
					author_html = cached
				} else {
					author_html = tool.IP_parser(db, line_data["ip"], config.IP)
					author_cache[line_data["ip"]] = author_html
				}
			}

			revision_html := tool.Get_language(db, "before_revision", true)
			if line_data["rev"] != "" {
				revision_title := ""
				if line_data["send"] != "" {
					revision_title = ` title="` + tool.HTML_escape(line_data["send"]) + `"`
				}

				revision_html = `<a href="/render/` + tool.Url_parser(line_data["rev"]) + `/` + doc_name_url + `"` + revision_title + `>r` + tool.HTML_escape(line_data["rev"]) + `</a>`
			}

			line_html := tool.HTML_escape(line_data["line"])
			if strings.TrimSpace(line_html) == "" {
				line_html = "&nbsp;"
			}

			data_html += `<tr>
				<td style="user-select: none; color: gray;">` + strconv.Itoa(index+1) + `</td>
				<td style="white-space: pre-wrap; word-break: break-all;">` + line_html + `</td>
				<td style="font-size: 90%;">` + author_html + `</td>
				<td style="font-size: 90%;">` + tool.HTML_escape(line_data["date"]) + `</td>
				<td style="font-size: 90%;">` + revision_html + `</td>
			</tr>`
		}

		data_html += `</table>`
	}

	return tool.Get_template(
		db,
		config,
		doc_name,
		data_html,
		[]any{"(" + tool.Get_language(db, "blame", true) + ")"},
		[][]any{
			{"history/" + tool.Url_parser(doc_name), tool.Get_language(db, "return", true)},
		},
		map[string]string{},
	)
}
