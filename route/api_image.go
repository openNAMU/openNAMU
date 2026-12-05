package route

import (
	"os"
	"path/filepath"
	"strings"

	"opennamu/route/tool"
)

// Api_image_exist_result는 저장 파일명 존재 확인 결과다. 기존 JSON과 같은 문자열을 쓴다.
type Api_image_exist_result struct {
	Exist string `json:"exist,omitempty"`
}

func (result Api_image_exist_result) Exists() bool {
	return result.Exist == "1"
}

func Api_image_exist(name string) Api_image_exist_result {
	if name == "" || filepath.Base(name) != name || strings.Contains(name, "..") {
		return Api_image_exist_result{}
	}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if tool.File_blob_available(db) {
		document_name, found := Get_image_file_document(db, name)
		if found && tool.File_blob_exists(db, document_name) {
			return Api_image_exist_result{Exist: "1"}
		}
	}

	image_path := filepath.Join(tool.Get_image_url(db), name)
	if _, err := os.Stat(image_path); err != nil {
		// 로컬로 되돌린 뒤에도 DB에 남아 있는 파일은 존재로 본다.
		document_name, found := Get_image_file_document(db, name)
		if found && tool.File_blob_exists(db, document_name) {
			return Api_image_exist_result{Exist: "1"}
		}

		return Api_image_exist_result{}
	}

	return Api_image_exist_result{Exist: "1"}
}
