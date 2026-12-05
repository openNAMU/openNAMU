package route

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"opennamu/route/tool"
)

// Api_file_rename_result는 파일 이름 변경 성공 결과다. JSON에서는 data 키로 새 문서명이 나간다.
type Api_file_rename_result struct {
	Response tool.Api_status `json:"response"`
	Doc_name string          `json:"data"`
}

func Api_edit_file_rename_post(config tool.Config, doc_name string, values url.Values) (Api_file_rename_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	var return_data Api_file_rename_result
	if !tool.Check_acl(db, doc_name, "", "document_move", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	old_base_name, extension, valid := File_rename_parts(doc_name)
	if !valid {
		return return_data, tool.Api_error_general("invalid file")
	}

	new_base_name := strings.TrimSpace(values.Get("name"))
	if new_base_name == "" || strings.ContainsAny(new_base_name, `/\`) || strings.Contains(new_base_name, ".") {
		return return_data, tool.Api_error_general("unallowed file name")
	}

	new_file_name := new_base_name + "." + extension
	if tool.Get_file_name_unallow_check(db, new_file_name) {
		return return_data, tool.Api_error_general("unallowed file name")
	}

	new_doc_name := "file:" + new_file_name
	if new_doc_name == doc_name {
		return return_data, tool.Api_error_general("already exist")
	}
	if target_exists, _ := Move_document_exists(db, new_doc_name); target_exists {
		return return_data, tool.Api_error_general("already exist")
	}

	storage_db := tool.File_blob_available(db)
	old_path := ""
	new_path := ""
	if storage_db {
		if !tool.File_blob_exists(db, doc_name) {
			return return_data, tool.Api_error_general("invalid file")
		}
		if tool.File_blob_exists(db, new_doc_name) {
			return return_data, tool.Api_error_general("already exist")
		}

		if err := tool.File_blob_rename(db, doc_name, new_doc_name); err != nil {
			return return_data, tool.Api_error_general("file rename error")
		}
	} else {
		file_main_dir := tool.Get_file_main_dir(db)
		old_path = filepath.Join(file_main_dir, tool.File_name_to_dir(old_base_name, extension))
		new_path = filepath.Join(file_main_dir, tool.File_name_to_dir(new_base_name, extension))
		if _, err := os.Stat(old_path); err != nil {
			return return_data, tool.Api_error_general("invalid file")
		}
		if _, err := os.Stat(new_path); err == nil {
			return return_data, tool.Api_error_general("already exist")
		}

		if err := os.Rename(old_path, new_path); err != nil {
			return return_data, tool.Api_error_general("file rename error")
		}
	}

	move_values := url.Values{}
	for key, value := range values {
		move_values[key] = value
	}
	move_values.Set("title", new_doc_name)
	move_values.Set("move_option", "normal")
	move_values.Set("move_topic_option", "none")
	move_values.Set("document_set_option", "normal")

	_, move_err := Api_edit_move_post(config, doc_name, move_values)
	if move_err != nil {
		if storage_db {
			_ = tool.File_blob_rename(db, new_doc_name, doc_name)
		} else {
			_ = os.Rename(new_path, old_path)
		}
		return return_data, move_err
	}

	return_data.Response = tool.Api_status_ok
	return_data.Doc_name = new_doc_name
	return return_data, nil
}
