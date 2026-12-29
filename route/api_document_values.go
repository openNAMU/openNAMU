package route

import (
	"net/url"
	"strings"

	"opennamu/route/tool"
)

func Api_document_captcha_check(config tool.Config, values url.Values) bool {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	return tool.Captcha_check(db, config.Session, config.IP, Move_captcha_normal(values))
}

func Api_document_api_edit_allowed(config tool.Config) bool {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	return tool.Check_permission(db, "api_edit", config.IP)
}

func Api_document_api_edit_denied_error() *tool.Api_error {
	return tool.Api_error_require_auth("api_edit")
}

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

func Api_document_delete_values(config tool.Config, doc_name string, values url.Values) *tool.Api_error {
	if !Api_document_api_edit_allowed(config) {
		return Api_document_api_edit_denied_error()
	}

	return Api_edit_delete_post(config, doc_name, values.Get("send"), Edit_agree_value(values))
}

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

func Edit_agree_value(values url.Values) string {
	if values.Has("agree") {
		return values.Get("agree")
	}

	return values.Get("copyright_agreement")
}

func Edit_expected_revision_value(values url.Values) string {
	expected_revision := ""
	if values.Has("expected_revision") {
		expected_revision = values.Get("expected_revision")
	} else {
		expected_revision = values.Get("ver")
	}

	return strings.TrimSpace(expected_revision)
}

func Api_document_move_values(config tool.Config, doc_name string, values url.Values) (Api_edit_move_result, *tool.Api_error) {
	if !Api_document_api_edit_allowed(config) {
		return Api_edit_move_result{}, Api_document_api_edit_denied_error()
	}

	return Api_edit_move_post(config, doc_name, values)
}

func Api_file_delete_values(config tool.Config, doc_name string, values url.Values) (Api_file_delete_result, *tool.Api_error) {
	if !Api_document_api_edit_allowed(config) {
		return Api_file_delete_result{}, Api_document_api_edit_denied_error()
	}

	return Api_edit_file_delete_post(config, doc_name, values)
}

func Api_file_rename_values(config tool.Config, doc_name string, values url.Values) (Api_file_rename_result, *tool.Api_error) {
	if !Api_document_api_edit_allowed(config) {
		return Api_file_rename_result{}, Api_document_api_edit_denied_error()
	}

	return Api_edit_file_rename_post(config, doc_name, values)
}
