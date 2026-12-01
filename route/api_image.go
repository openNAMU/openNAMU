package route

import (
	"os"
	"path/filepath"
	"strings"

	"opennamu/route/tool"
)

func Api_image_exist(name string) map[string]any {
	if name == "" || filepath.Base(name) != name || strings.Contains(name, "..") {
		return map[string]any{}
	}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if tool.File_blob_available(db) {
		document_name, found := Get_image_file_document(db, name)
		if found && tool.File_blob_exists(db, document_name) {
			return map[string]any{"exist": "1"}
		}
	}

	image_path := filepath.Join(tool.Get_image_url(db), name)
	if _, err := os.Stat(image_path); err != nil {
		// 로컬로 되돌린 뒤에도 DB에 남아 있는 파일은 존재로 본다.
		document_name, found := Get_image_file_document(db, name)
		if found && tool.File_blob_exists(db, document_name) {
			return map[string]any{"exist": "1"}
		}

		return map[string]any{}
	}

	return map[string]any{"exist": "1"}
}
