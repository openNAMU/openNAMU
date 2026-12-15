package route

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"

	"opennamu/route/tool"
)

func File_rename_parts(doc_name string) (string, string, bool) {
	if !strings.HasPrefix(doc_name, "file:") {
		return "", "", false
	}

	file_name := strings.TrimPrefix(doc_name, "file:")
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(file_name)), ".")
	base_name := strings.TrimSuffix(file_name, filepath.Ext(file_name))
	if base_name == "" || extension == "" || strings.ContainsAny(base_name, `/\\`) || strings.Contains(base_name, ".") {
		return "", "", false
	}

	return base_name, extension, true
}

func File_storage_name(doc_name string) (string, bool) {
	base_name, extension, valid := File_rename_parts(doc_name)
	if !valid {
		return "", false
	}

	return tool.File_name_to_dir(base_name, extension), true
}

func File_storage_path(db_file_dir string, doc_name string) (string, bool) {
	base_name, extension, valid := File_rename_parts(doc_name)
	if !valid {
		return "", false
	}
	return filepath.Join(db_file_dir, tool.File_name_to_dir(base_name, extension)), true
}

func File_local_path(db *sql.DB, doc_name string) (string, bool) {
	storage_name, valid := File_storage_name(doc_name)
	if !valid {
		return "", false
	}

	file_path := filepath.Join(tool.Get_file_main_dir(db), storage_name)
	file_info, err := os.Stat(file_path)
	if err != nil || file_info.IsDir() {
		return "", false
	}

	return file_path, true
}
