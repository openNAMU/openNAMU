package route

import (
	"bytes"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

func Api_file_upload_post(config tool.Config, file_name string, file_data string, file_ext string) map[string]any {
	decoded, err := tool.Get_base64_decode(strings.TrimSpace(file_data))
	if err != nil || len(decoded) == 0 {
		return map[string]any{"response": "error", "data": "invalid data"}
	}
	return Api_file_upload_post_internal(config, file_name, []byte(decoded), file_ext, "direct_input", "", "", false, false, false)
}

func Api_file_upload_make_document(db *sql.DB, doc_name string, doc_data string, ip string) bool {
	if db == nil {
		return false
	}

	// The document creation (content commit) and its backlink index update are
	// one critical section. The common mutex keeps a concurrent edit from
	// committing between saving content and writing backlinks.
	backlink_mutex.Lock()
	defer backlink_mutex.Unlock()

	err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("insert into data (title, data) values (?, ?)"), doc_name, doc_data); err != nil {
			return err
		}
		tool.Do_add_history(tx, doc_name, doc_data, tool.Get_time(), ip, "", "0", "upload", "")
		return nil
	})
	if err != nil {
		return false
	}
	tool.Search_index_sync(db, doc_name)
	markup.Get_render(db, doc_name, doc_data, "backlink")
	return true
}

func Api_file_upload_post_internal(config tool.Config, file_name string, file_data []byte, file_ext string, license string, license_text string, captcha string, check_captcha bool, many_upload bool, replace bool) map[string]any {
	return Api_file_upload_post_reader(config, file_name, bytes.NewReader(file_data), file_ext, license, license_text, captcha, check_captcha, many_upload, replace)
}

func File_upload_document_data(db *sql.DB, doc_name string, license string, license_text string) string {
	if license == "" {
		license = "direct_input"
	}
	license_is_registered := license != "direct_input" && tool.Get_html_filter_value(db, license, "image_license")[0] != ""
	license = strings.ReplaceAll(license, "]", "_")
	doc_data := license + "\n"
	if tool.Get_document_markup(db, doc_name, "document") == "namumark" {
		if license_is_registered {
			doc_data += "[include(틀:" + license + ")]\n"
		}
		doc_data += "[[category:" + license + "]]\n"
	}
	doc_data += license_text

	return doc_data
}

// File_upload_store_db 는 file_storage = db 모드에서 파일 바이트와 문서 기록을
// 한 트랜잭션으로 저장한다. 로컬 백엔드와 달리 보상 삭제가 필요한 중간 상태가 없다.
func File_upload_store_db(config tool.Config, db *sql.DB, doc_name string, file_reader io.Reader, file_max_bytes int64, old_doc_exists bool, replace bool, license string, license_text string) map[string]any {
	return_value := make(map[string]any)

	blob_exists := tool.File_blob_exists(db, doc_name)
	if blob_exists && !replace {
		return_value["response"] = "error"
		return_value["data"] = "already exist"
		return return_value
	} else if blob_exists && !old_doc_exists && !tool.Check_permission(db, "file_delete", config.IP) {
		// 페이지가 없이 남은 파일을 덮어쓰면 되돌릴 기록이 없으므로 삭제 권한을 요구한다.
		return_value["response"] = "require auth"
		return return_value
	}

	doc_data := ""
	if !old_doc_exists {
		doc_data = File_upload_document_data(db, doc_name, license, license_text)
	}

	store_err := func() error {
		// The document creation (content commit) and its backlink index update are
		// one critical section, like the local backend.
		backlink_mutex.Lock()
		defer backlink_mutex.Unlock()

		return tool.DB_transaction(db, func(tx *sql.Tx) error {
			if blob_exists {
				if err := tool.File_blob_delete(tx, doc_name); err != nil {
					return err
				}
			}
			if _, err := tool.File_blob_put(tx, doc_name, file_reader, file_max_bytes); err != nil {
				return err
			}

			if old_doc_exists {
				// 파일만 교체되어 페이지 본문이 그대로여도 누가 언제 바꿨는지 기록한다.
				old_doc_data := ""
				tool.QueryRow_DB(tx, "select data from data where title = ?", []any{&old_doc_data}, doc_name)
				tool.Do_add_history(tx, doc_name, old_doc_data, tool.Get_time(), config.IP, "", "0", "upload", "")
				return nil
			}

			if _, err := tx.Exec(tool.DB_change("insert into data (title, data) values (?, ?)"), doc_name, doc_data); err != nil {
				return err
			}
			tool.Do_add_history(tx, doc_name, doc_data, tool.Get_time(), config.IP, "", "0", "upload", "")
			return nil
		})
	}()
	if store_err != nil {
		if errors.Is(store_err, tool.File_blob_err_too_large) {
			return_value["response"] = "error"
			return_value["data"] = "file too large"
			return return_value
		} else if errors.Is(store_err, tool.File_blob_err_empty) {
			return_value["response"] = "error"
			return_value["data"] = "invalid data"
			return return_value
		}

		return_value["response"] = "error"
		return_value["data"] = "file write fail"
		return return_value
	}

	if !old_doc_exists {
		tool.Search_index_sync(db, doc_name)
		markup.Get_render(db, doc_name, doc_data, "backlink")
	}

	return_value["response"] = "ok"
	return_value["data"] = doc_name
	return return_value
}

func Api_file_upload_post_reader(config tool.Config, file_name string, file_reader io.Reader, file_ext string, license string, license_text string, captcha string, check_captcha bool, many_upload bool, replace bool) map[string]any {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	file_name = strings.TrimSpace(file_name)
	file_ext = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(file_ext)), ".")

	allowed_ext := tool.Get_ext_allow_list(db)
	return_value := make(map[string]any)

	if file_reader == nil || file_name == "" || file_ext == "" {
		return_value["response"] = "error"
		return_value["data"] = "invalid data"
		return return_value
	} else if strings.ContainsAny(file_name, `/\`) || strings.Contains(file_name, ".") || strings.ContainsAny(file_name, "[]{}|\r\n") {
		return_value["response"] = "error"
		return_value["data"] = "unallowed file name"
		return return_value
	} else if _, ok := allowed_ext[file_ext]; !ok {
		return_value["response"] = "error"
		return_value["data"] = "unallowed ext"
		return return_value
	} else if tool.Get_file_name_unallow_check(db, file_name+"."+file_ext) {
		return_value["response"] = "error"
		return_value["data"] = "unallowed file name"
		return return_value
	} else if !tool.Check_permission(db, "upload", config.IP) || (many_upload && !tool.Check_permission(db, "multiple_upload", config.IP)) {
		return_value["response"] = "require auth"
		return return_value
	} else if check_captcha && !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return_value["response"] = "error"
		return_value["data"] = "recaptcha"
		return return_value
	}

	file_max_size := tool.Get_file_max_size_by_extension(db, file_ext)
	if file_max_size <= 0 {
		file_max_size = tool.Get_file_max_size(db)
	}
	if file_max_size <= 0 {
		file_max_size = 2
	}
	file_max_bytes := int64(file_max_size) * 1000 * 1000

	doc_name := "file:" + file_name + "." + file_ext
	var old_doc_name string
	old_doc_exists := tool.QueryRow_DB(db, "select title from data where title = ?", []any{&old_doc_name}, doc_name)
	if old_doc_exists && !replace {
		return_value["response"] = "error"
		return_value["data"] = "already exist"
		return return_value
	} else if old_doc_exists && !tool.Check_acl(db, doc_name, "", "document_edit", config.IP) {
		// 기존 파일 페이지의 파일을 덮어쓰는 것은 그 페이지를 편집하는 것과 같다.
		return_value["response"] = "require auth"
		return return_value
	}

	if tool.File_blob_available(db) {
		return File_upload_store_db(config, db, doc_name, file_reader, file_max_bytes, old_doc_exists, replace, license, license_text)
	}

	main_dir := tool.Get_file_main_dir(db)
	if err := os.MkdirAll(main_dir, 0o755); err != nil {
		return_value["response"] = "error"
		return_value["data"] = "directory create fail"
		return return_value
	}

	file_full_dir := tool.File_name_to_dir(file_name, file_ext)
	dst_path := filepath.Join(main_dir, file_full_dir)
	if _, err := os.Stat(dst_path); err == nil {
		if !replace {
			return_value["response"] = "error"
			return_value["data"] = "already exist"
			return return_value
		} else if !old_doc_exists && !tool.Check_permission(db, "file_delete", config.IP) {
			// 페이지가 없이 남은 파일을 덮어쓰면 되돌릴 기록이 없으므로 삭제 권한을 요구한다.
			return_value["response"] = "require auth"
			return return_value
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return_value["response"] = "error"
		return_value["data"] = "exist check fail"
		return return_value
	}

	temp_file, err := os.CreateTemp(main_dir, ".opennamu-upload-*")
	if err != nil {
		return_value["response"] = "error"
		return_value["data"] = "file create fail"
		return return_value
	}
	temp_path := temp_file.Name()
	temp_closed := false
	temp_removed := true
	defer func() {
		if !temp_closed {
			_ = temp_file.Close()
		}
		if temp_removed {
			_ = os.Remove(temp_path)
		}
	}()

	written, err := io.Copy(temp_file, io.LimitReader(file_reader, file_max_bytes+1))
	if err != nil {
		return_value["response"] = "error"
		return_value["data"] = "file write fail"
		return return_value
	}
	if written == 0 {
		return_value["response"] = "error"
		return_value["data"] = "invalid data"
		return return_value
	}
	if written > file_max_bytes {
		return_value["response"] = "error"
		return_value["data"] = "file too large"
		return return_value
	}
	if err := temp_file.Chmod(0o644); err != nil {
		return_value["response"] = "error"
		return_value["data"] = "file write fail"
		return return_value
	}
	if err := temp_file.Close(); err != nil {
		temp_closed = true
		return_value["response"] = "error"
		return_value["data"] = "file write fail"
		return return_value
	}
	temp_closed = true

	rename_err := os.Rename(temp_path, dst_path)
	if rename_err != nil && replace && errors.Is(rename_err, os.ErrExist) {
		if err := os.Remove(dst_path); err == nil {
			rename_err = os.Rename(temp_path, dst_path)
		}
	}
	if rename_err != nil {
		return_value["response"] = "error"
		return_value["data"] = "file write fail"
		return return_value
	}
	temp_removed = false

	if old_doc_exists {
		// 파일만 교체되어 페이지 본문이 그대로여도 누가 언제 바꿨는지 기록한다.
		old_doc_data := ""
		tool.QueryRow_DB(db, "select data from data where title = ?", []any{&old_doc_data}, doc_name)
		tool.Do_add_history(db, doc_name, old_doc_data, tool.Get_time(), config.IP, "", "0", "upload", "")

		return_value["response"] = "ok"
		return_value["data"] = doc_name
		return return_value
	}

	doc_data := File_upload_document_data(db, doc_name, license, license_text)

	if !Api_file_upload_make_document(db, doc_name, doc_data, config.IP) {
		_ = os.Remove(dst_path)
		return_value["response"] = "error"
		return_value["data"] = "document create fail"
		return return_value
	}

	return_value["response"] = "ok"
	return_value["data"] = doc_name
	return return_value
}
