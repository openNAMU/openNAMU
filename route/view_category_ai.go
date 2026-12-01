package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

func Category_ai_suggest_form(db *sql.DB, doc_name string) string {
	return `<form method="post" action="/category/ai" style="display: inline;">` +
		`<input type="hidden" name="document" value="` + tool.HTML_escape(doc_name) + `">` +
		`<button type="submit">` + tool.Get_language(db, "category_ai_button", true) + `</button>` +
		`</form>`
}

func View_category_ai_suggest(config tool.Config, doc_name string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	doc_name = strings.TrimSpace(doc_name)
	if doc_name == "" {
		return tool.Get_error_page(db, config, "not found")
	}
	if !Ai_enabled(db) {
		return tool.Get_error_page(db, config, "not found")
	}
	if !tool.Check_permission(db, "ai_use", config.IP) ||
		!tool.Check_permission(db, "category_manual", config.IP) ||
		!tool.Check_acl(db, doc_name, "", "document_edit", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	api_data := Api_category_suggest_ai(config, doc_name)
	response, _ := api_data["response"].(string)
	if response == "require auth" {
		return tool.Get_error_page(db, config, "auth")
	}
	if response == "not exist" {
		return tool.Get_error_page(db, config, "not found")
	}

	data := strings.Builder{}
	data.WriteString(`<h2>` + tool.Get_language(db, "category_ai_suggestion", true) + `</h2>`)
	data.WriteString(`<p>` + tool.HTML_escape(doc_name) + `</p>`)

	if response == "ok" {
		suggestions, _ := api_data["data"].([]Category_suggestion)
		if suggestion_html := Category_suggestion_html(db, doc_name, suggestions, "category_ai_suggestion"); suggestion_html != "" {
			data.WriteString(`<div>` + suggestion_html + `</div>`)
		} else {
			data.WriteString(`<p>` + tool.Get_language(db, "category_ai_no_result", true) + `</p>`)
		}
	} else {
		error_code, _ := api_data["data"].(string)
		if error_code == "no categories" {
			data.WriteString(`<p>` + tool.Get_language(db, "category_ai_no_result", true) + `</p>`)
		} else {
			data.WriteString(`<p>` + tool.Get_language(db, "category_ai_error", true) + `</p>`)
		}
	}

	return tool.Get_template(
		db,
		config,
		tool.Get_language(db, "category_ai_suggestion", true),
		data.String(),
		[]any{},
		[][]any{{"w/" + tool.Url_parser(doc_name), tool.Get_language(db, "return", true)}},
		map[string]string{},
	)
}
