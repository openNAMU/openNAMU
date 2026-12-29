package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func View_edit(config tool.Config, doc_name string, load_doc_name string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	auth_info := tool.Get_auth_info(db, config.IP)
	config.Auth_info = auth_info

	if tool.Edit_request_pending_exists(db, doc_name) {
		return tool.Get_redirect("/edit_request_from/" + tool.Url_parser(doc_name))
	}

	current_rev := tool.Get_document_revision(db, doc_name)
	can_edit := tool.Check_acl_with_auth(db, doc_name, "", "document_edit", config.IP, auth_info)
	can_make := current_rev == "0" && tool.Check_acl_with_auth(db, doc_name, "", "document_make_acl", config.IP, auth_info)
	request_mode := !can_edit && !can_make

	if request_mode && (!tool.Check_acl_with_auth(db, doc_name, "", "render", config.IP, auth_info) || !tool.Check_permission_with_auth("edit_request", auth_info)) {
		return tool.Get_error_page(db, config, "auth")
	}
	if !request_mode && !can_edit && !can_make {
		return tool.Get_error_page(db, config, "auth")
	}

	if !tool.Do_title_length_check(db, doc_name, "document") {
		return tool.Get_error_page(db, config, "title length")
	}

	raw_data_get := ""
	raw_data := Api_w_raw(config, doc_name, "", "")
	if load_doc_name != "" {
		raw_data = Api_w_raw(config, load_doc_name, "", "")
	}

	if raw_data.Response == tool.Api_status_ok {
		raw_data_get = raw_data.Data_string()
	}

	return View_edit_page(db, config, doc_name, load_doc_name, raw_data_get, "", "", "", request_mode)
}

func View_edit_page(db *sql.DB, config tool.Config, doc_name string, load_doc_name string, raw_data_get string, send string, preview_name string, preview_data string, request_mode ...bool) string {
	is_request := len(request_mode) > 0 && request_mode[0]

	check_box := tool.Get_edit_check_box_ui(db)
	bottom_text := tool.Get_edit_bottom_text_ui(db, "edit")

	editor_top_text := ""
	if load_doc_name == "" {
		editor_top_text += `<a href="/manager/15/` + tool.Url_parser(doc_name) + `">(` + tool.Get_language(db, "load", true) + `)</a> `
	}

	if editor_top_text != "" {
		editor_top_text += `<hr class="main_hr">`
	}

	revision := tool.Get_document_revision(db, doc_name)
	editor_data := tool.Get_editor_ui(db, config, raw_data_get, "edit", check_box+bottom_text, doc_name, "", Document_editor_top_render_with_requester(db, doc_name, config.IP))
	if preview_name != "" {
		editor_data += `<hr class="main_hr"><h2>` + tool.Get_language(db, "preview", true) + ` (` + preview_name + `)</h2>` + preview_data
	}
	request_hidden := ""
	if is_request {
		request_hidden = `<input type="hidden" name="request" value="1">`
	}
	form_data := editor_top_text + `<form action="/edit/` + tool.Url_parser(doc_name) + `" method="post">
        ` + request_hidden + `
        <input type="hidden" name="ver" value="` + tool.HTML_escape(revision) + `">
        <label for="edit_send">` + tool.Get_language(db, "why", true) + `</label>
        <input id="edit_send" class="__ON_INPUT__" type="text" name="send" value="` + tool.HTML_escape(send) + `">
        <hr class="main_hr">
        ` + editor_data + `
    </form>`

	out := tool.Get_template(
		db,
		config,
		doc_name,
		form_data,
		[]any{"(" + func() string {
			if is_request {
				return tool.Get_language(db, "edit_request", true)
			}
			return tool.Get_language(db, "edit", true)
		}() + ")"},
		[][]any{
			{"w/" + tool.Url_parser(doc_name), tool.Get_language(db, "return", true)},
			{"delete/" + tool.Url_parser(doc_name), tool.Get_language(db, "delete", true)},
			{"move/" + tool.Url_parser(doc_name), tool.Get_language(db, "move", true)},
		},
		map[string]string{},
	)

	return out
}
