package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

func Document_set_list() map[string]string {
	set_list := map[string]string{}
	set_list["document_markup"] = ""
	set_list["document_top"] = ""
	set_list["document_top_markup"] = ""
	set_list["document_editor_top"] = ""
	set_list["document_editor_top_markup"] = ""
	set_list["document_comment_code"] = ""
	return set_list
}

func Document_set_read_list() map[string]string {
	set_list := Document_set_list()
	set_list["last_edit"] = ""
	return set_list
}

func Api_w_set_put(config tool.Config, doc_name string, set_name string, data string) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	set_list := Document_set_list()
	if _, ok := set_list[set_name]; !ok {
		return tool.Api_error_not_exist("")
	}
	if doc_name == "" {
		return tool.Api_error_general("invalid document")
	}

	allowed := tool.Check_permission(db, "document_acl_manage", config.IP)
	if strings.HasPrefix(doc_name, "user:") && strings.TrimPrefix(doc_name, "user:") == config.IP {
		allowed = true
	}
	if !allowed {
		return tool.Api_error_require_auth("")
	}

	if tool.Arr_in_str([]string{"document_top", "document_top_markup", "document_editor_top", "document_editor_top_markup"}, set_name) && !tool.Check_permission(db, "owner", config.IP) {
		return tool.Api_error_require_auth("")
	}

	if set_name == "document_top_markup" || set_name == "document_editor_top_markup" {
		if !Setting_markup_trusted_value_valid(data) {
			return tool.Api_error_general("invalid data")
		}
		data = Setting_markup_trusted_storage_value(data)
	} else if set_name == "document_markup" {
		if !Setting_markup_value_valid(data) {
			return tool.Api_error_general("invalid data")
		}
		data = Setting_markup_storage_value(data)
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from data_set where doc_name = ? and doc_rev = '' and set_name = ?"), doc_name, set_name); err != nil {
			return err
		}
		_, err := tx.Exec(tool.DB_change("insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, '', ?, ?)"), doc_name, set_name, data)
		return err
	}); err != nil {
		panic(err)
	}

	return nil
}

// Api_w_set_result는 문서 설정 값 결과다.
type Api_w_set_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_w_set(config tool.Config, doc_name string, set_name string, doc_rev string) Api_w_set_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	set_list := Document_set_read_list()
	return_data := Api_w_set_result{}

	if _, ok := set_list[set_name]; ok {
		return_data.Data = tool.Get_document_setting_value(db, doc_name, set_name, doc_rev)
		return_data.Response = tool.Api_status_ok
	} else {
		return_data.Response = tool.Api_status_not_exist
	}

	return return_data
}
