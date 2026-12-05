package route

import (
	"net/url"
	"strings"

	"opennamu/route/tool"
)

// Api_document_captcha_check enforces the same captcha the web edit forms
// require, so the API routes do not weaken it. The existing captcha_pass
// permission (and owner/admin default features) already exempts a user inside
// Captcha_check, which keeps the bypass a deliberate permission instead of a
// property of the authentication method.
func Api_document_captcha_check(config tool.Config, values url.Values) bool {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return tool.Captcha_check(db, config.Session, config.IP, Move_captcha_normal(values))
}

// Api_document_api_edit_allowed reports whether the requester may change
// documents through the API. The web forms do not need this permission; it
// exists so an owner can decide which accounts (for example an AI agent) may
// edit through the API.
func Api_document_api_edit_allowed(config tool.Config) bool {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return tool.Check_permission(db, "api_edit", config.IP)
}

func Api_document_api_edit_denied_error() *tool.Api_error {
	return tool.Api_error_require_auth("api_edit")
}

// The *Values helpers normalize the JSON/form fields of the document API routes
// so one canonical field name is stored in the handler and the aliases stay in
// one place.

// Api_document_edit_values saves a document. expected_revision makes the edit
// fail with "edit conflict" when the revision changed in the meantime.
func Api_document_edit_values(config tool.Config, doc_name string, values url.Values) *tool.Api_error {
	if !Api_document_api_edit_allowed(config) {
		return Api_document_api_edit_denied_error()
	}

	data := ""
	if values.Has("data") {
		data = values.Get("data")
	} else {
		data = values.Get("content")
	}

	return Api_edit_post(
		config,
		doc_name,
		data,
		values.Get("send"),
		Edit_agree_value(values),
		Edit_expected_revision_value(values),
	)
}

// Api_document_delete_values deletes a document.
func Api_document_delete_values(config tool.Config, doc_name string, values url.Values) *tool.Api_error {
	if !Api_document_api_edit_allowed(config) {
		return Api_document_api_edit_denied_error()
	}

	return Api_edit_delete_post(config, doc_name, values.Get("send"), Edit_agree_value(values))
}

// Api_document_revert_values reverts a document to the given revision.
func Api_document_revert_values(config tool.Config, doc_name string, values url.Values) *tool.Api_error {
	if !Api_document_api_edit_allowed(config) {
		return Api_document_api_edit_denied_error()
	}

	return Api_edit_revert_post(
		config,
		doc_name,
		values.Get("rev"),
		values.Get("send"),
		Edit_agree_value(values),
	)
}

// Api_document_delete_multiple_values deletes the documents listed one per line.
func Api_document_delete_multiple_values(config tool.Config, values url.Values) *tool.Api_error {
	if !Api_document_api_edit_allowed(config) {
		return Api_document_api_edit_denied_error()
	}

	return Api_edit_delete_multiple_post(
		config,
		values.Get("data"),
		values.Get("send"),
		Edit_agree_value(values),
	)
}

// Api_document_move_all_values moves every matching document to the target name.
func Api_document_move_all_values(config tool.Config, values url.Values) (Api_edit_move_all_result, *tool.Api_error) {
	if !Api_document_api_edit_allowed(config) {
		return Api_edit_move_all_result{}, Api_document_api_edit_denied_error()
	}

	return Api_edit_move_all_post(
		config,
		values.Get("source"),
		values.Get("target"),
		values.Get("match_type"),
		values.Get("send"),
	)
}

// Edit_agree_value returns the copyright agreement value of a request.
func Edit_agree_value(values url.Values) string {
	if values.Has("agree") {
		return values.Get("agree")
	}

	return values.Get("copyright_agreement")
}

// Edit_expected_revision_value returns the revision an edit expects to replace.
func Edit_expected_revision_value(values url.Values) string {
	expected_revision := ""
	if values.Has("expected_revision") {
		expected_revision = values.Get("expected_revision")
	} else {
		expected_revision = values.Get("ver")
	}

	return strings.TrimSpace(expected_revision)
}

// Api_document_move_values moves a document through the API.
func Api_document_move_values(config tool.Config, doc_name string, values url.Values) (Api_edit_move_result, *tool.Api_error) {
	if !Api_document_api_edit_allowed(config) {
		return Api_edit_move_result{}, Api_document_api_edit_denied_error()
	}

	return Api_edit_move_post(config, doc_name, values)
}

// Api_file_delete_values deletes a file document through the API.
func Api_file_delete_values(config tool.Config, doc_name string, values url.Values) (Api_file_delete_result, *tool.Api_error) {
	if !Api_document_api_edit_allowed(config) {
		return Api_file_delete_result{}, Api_document_api_edit_denied_error()
	}

	return Api_edit_file_delete_post(config, doc_name, values)
}

// Api_file_rename_values renames a file document through the API.
func Api_file_rename_values(config tool.Config, doc_name string, values url.Values) (Api_file_rename_result, *tool.Api_error) {
	if !Api_document_api_edit_allowed(config) {
		return Api_file_rename_result{}, Api_document_api_edit_denied_error()
	}

	return Api_edit_file_rename_post(config, doc_name, values)
}
