package route

import (
	"net/url"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

func View_alarm_document(config tool.Config, doc_name string, values url.Values) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "alarm_send", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	// 문서명 입력(삭제 문서 포함).
	if doc_name == "" {
		if values == nil {
			body := `<form method="post" action="/alarm_document">` +
				`<label for="alarm_document_name">` + lang("document_name") + `</label><hr class="main_hr">` +
				`<input id="alarm_document_name" name="doc_name"><hr class="main_hr">` +
				`<button type="submit">` + lang("go") + `</button></form>`
			return tool.Get_template(db, config, lang("alarm_send_contributors"), body,
				[]any{}, [][]any{{"manager", lang("return")}}, map[string]string{})
		}

		name := strings.TrimSpace(values.Get("doc_name"))
		if name == "" {
			return tool.Get_error_page(db, config, "alarm_send_invalid")
		}
		return tool.Get_redirect("/alarm_document/" + tool.Url_parser(name))
	}

	doc_name = strings.TrimSpace(doc_name)
	if doc_name == "" {
		return tool.Get_error_page(db, config, "alarm_send_invalid")
	}

	return_link := [][]any{{"w/" + tool.Url_parser(doc_name), lang("return")}}

	// 메시지/범위 입력.
	if values == nil {
		body := `<h2>` + lang("alarm_send_contributors") + `</h2>` +
			`<p>` + lang("alarm_send_contributors_help") + `</p><hr class="main_hr">` +
			`<div>` + lang("document_name") + ` : ` + tool.HTML_escape(doc_name) + `</div><hr class="main_hr">` +
			`<form method="post" action="/alarm_document/` + tool.Url_parser(doc_name) + `">` +
			`<label for="alarm_document_data">` + lang("alarm_send") + `</label><hr class="main_hr">` +
			`<span>` + lang("alarm_send_html_warning") + `</span><hr class="main_hr">` +
			`<textarea id="alarm_document_data" name="data" rows="8" required></textarea><hr class="main_hr">` +
			`<div>` + lang("alarm_send_scope") + `</div>` +
			`<label><input type="radio" name="scope" value="all" checked> ` + lang("alarm_send_scope_all") + `</label> ` +
			`<label><input type="radio" name="scope" value="recent"> ` + lang("alarm_send_scope_recent") + `</label><hr class="main_hr">` +
			`<label for="alarm_document_recent_days">` + lang("alarm_send_recent_days") + `</label><hr class="main_hr">` +
			`<input id="alarm_document_recent_days" type="number" min="1" max="3650" name="recent_days" value="90"><hr class="main_hr">` +
			`<button type="submit">` + lang("alarm_send_confirm") + `</button></form>`
		return tool.Get_template(db, config, lang("alarm_send_contributors"), body,
			[]any{}, return_link, map[string]string{})
	}

	scope := values.Get("scope")
	recent_days := tool.Str_to_int(values.Get("recent_days"))
	if recent_days < 1 {
		recent_days = 90
	}

	// 확인 단계.
	if values.Get("confirm") == "" {
		result := Api_alarm_document_preview(config, doc_name, values.Get("data"), scope, recent_days)
		response, _ := result["response"].(string)

		switch response {
		case "require auth":
			return tool.Get_error_page(db, config, "auth")
		case "too_many":
			count, _ := result["count"].(int)
			body := `<p>` + lang("alarm_send_too_many") + ` : ` + strconv.Itoa(count) + `</p>`
			return tool.Get_template(db, config, lang("alarm_send_contributors"), body,
				[]any{}, [][]any{{"alarm_document/" + tool.Url_parser(doc_name), lang("return")}}, map[string]string{})
		case "ok":
		default:
			return tool.Get_error_page(db, config, "alarm_send_invalid")
		}

		title, _ := result["title"].(string)
		exists, _ := result["exists"].(bool)
		message, _ := result["message"].(string)
		recipients, _ := result["data"].([]string)
		total, _ := result["total"].(int)
		count, _ := result["count"].(int)
		skipped, _ := result["skipped"].(int)
		normalized_scope, _ := result["scope"].(string)
		normalized_days, _ := result["recent_days"].(int)

		scope_label := lang("alarm_send_scope_all")
		if normalized_scope == "recent" {
			scope_label = lang("alarm_send_scope_recent") + " (" + strconv.Itoa(normalized_days) + ")"
		}

		body := `<h2>` + lang("alarm_send_confirm") + `</h2>` +
			`<div>` + lang("document_name") + ` : ` + tool.HTML_escape(title) + `</div>`
		if !exists {
			body += `<div>` + lang("alarm_send_doc_missing") + `</div>`
		}
		body += `<div>` + lang("alarm_send_scope") + ` : ` + scope_label + `</div>` +
			`<div>` + lang("alarm_send_recipients") + ` : ` + strconv.Itoa(count) + ` / ` + strconv.Itoa(total) + `</div>` +
			`<div>` + lang("alarm_send_skipped") + ` : ` + strconv.Itoa(skipped) + `</div><hr class="main_hr">` +
			`<div>` + lang("alarm_send_recipients") + `</div><ul>`

		const preview_limit = 200
		for index, name := range recipients {
			if index >= preview_limit {
				body += `<li>+` + strconv.Itoa(len(recipients)-preview_limit) + `</li>`
				break
			}
			body += `<li>` + tool.HTML_escape(name) + `</li>`
		}
		body += `</ul><hr class="main_hr"><div>` + lang("alarm_send") + `</div>` +
			`<div>` + message + `</div><hr class="main_hr">` +
			`<form method="post" action="/alarm_document/` + tool.Url_parser(doc_name) + `">` +
			`<input type="hidden" name="confirm" value="1">` +
			`<input type="hidden" name="scope" value="` + tool.HTML_escape(normalized_scope) + `">` +
			`<input type="hidden" name="recent_days" value="` + strconv.Itoa(normalized_days) + `">` +
			`<input type="hidden" name="data" value="` + tool.HTML_escape(message) + `">` +
			`<button type="submit">` + lang("send") + `</button></form>`

		return tool.Get_template(db, config, lang("alarm_send_contributors"), body,
			[]any{}, return_link, map[string]string{})
	}

	// 전송 단계(비동기 대기열 등록).
	result := Api_alarm_document_send(config, doc_name, values.Get("data"), scope, recent_days)
	response, _ := result["response"].(string)

	switch response {
	case "require auth":
		return tool.Get_error_page(db, config, "auth")
	case "ok":
		count, _ := result["count"].(int)
		body := `<p>` + lang("alarm_send_queued") + ` : ` + strconv.Itoa(count) + `</p>`
		return tool.Get_template(db, config, lang("alarm_send_contributors"), body,
			[]any{}, return_link, map[string]string{})
	case "too_many":
		count, _ := result["count"].(int)
		body := `<p>` + lang("alarm_send_too_many") + ` : ` + strconv.Itoa(count) + `</p>`
		return tool.Get_template(db, config, lang("alarm_send_contributors"), body,
			[]any{}, return_link, map[string]string{})
	case "busy":
		return tool.Get_error_page(db, config, "alarm_send_busy")
	default:
		return tool.Get_error_page(db, config, "alarm_send_invalid")
	}
}
