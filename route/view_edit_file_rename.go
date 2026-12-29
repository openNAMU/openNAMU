package route

import (
	"net/url"

	"opennamu/route/tool"
)

func View_edit_file_rename(config tool.Config, doc_name string, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if values == nil && !tool.Check_acl(db, doc_name, "", "document_move", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	old_base_name, extension, valid := File_rename_parts(doc_name)
	if !valid {
		return tool.Get_error_page(db, config, "invalid file")
	}

	if values != nil {
		result, api_err := Api_edit_file_rename_post(config, doc_name, values)
		if api_err != nil {
			if api_err.Status == tool.Api_status_require_auth {
				return tool.Get_error_page(db, config, "auth")
			}
			return tool.Get_error_page(db, config, api_err.Code)
		}
		new_doc_name := result.Doc_name
		return tool.Get_redirect("/w/" + tool.Url_parser(new_doc_name))
	}

	if _, exists := tool.Get_data_title(db, doc_name); !exists {
		return tool.Get_redirect("/list/file")
	}

	body := `<p>` + tool.HTML_escape(doc_name) + `</p><form method="post">`
	body += `<div><label for="name">` + tool.Get_language(db, "file_name", true) + `</label><input id="name" name="name" value="` + tool.HTML_escape(old_base_name) + `">.` + tool.HTML_escape(extension) + `</div><hr class="main_hr">`
	body += `<div><label for="send">` + tool.Get_language(db, "why", true) + `</label><input id="send" name="send"></div><hr class="main_hr">`
	body += tool.Get_captcha_ui(db, config) + tool.Get_IP_warning_ui(db, config) + tool.Get_edit_check_box_ui(db) + tool.Get_edit_bottom_text_ui(db, "move")
	body += `<button type="submit">` + tool.Get_language(db, "file_rename", true) + `</button></form>`

	return tool.Get_template(
		db,
		config,
		doc_name,
		body,
		[]any{"(" + tool.Get_language(db, "file_rename", true) + ")"},
		[][]any{{"w/" + tool.Url_parser(doc_name), tool.Get_language(db, "return", true)}},
		map[string]string{},
	)
}
