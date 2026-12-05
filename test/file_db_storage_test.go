package test

import (
	"bytes"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

// file_db_storage_setup 은 file_storage = db 모드의 위키를 만들고
// 업로드/조회/삭제에 필요한 최소 권한을 심는다.
func file_db_storage_setup(t *testing.T) *sql.DB {
	t.Helper()

	db_dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(db_dir, 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", db_dir, err)
	}

	t.Setenv("NAMU_DB", db_dir)
	t.Setenv("NAMU_DB_TYPE", "sqlite")

	tool.DB_init()
	db := tool.DB_connect()
	t.Cleanup(func() { tool.DB_close(db) })

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec("insert into alist (name, acl) values ('ip','document')")
	exec("insert into alist (name, acl) values ('ip','upload')")
	exec("insert into alist (name, acl) values ('ip','image_view')")
	exec("insert into alist (name, acl) values ('ip','file_delete')")
	exec("insert into alist (name, acl) values ('user','user')")
	exec("insert into alist (name, acl) values ('owner','owner')")
	exec("insert into user_set (name, id, data) values ('acl','owner_ip','owner')")
	exec("insert into user_set (name, id, data) values ('acl','user_ip','user')")
	exec("insert into html_filter (html, kind, plus, plus_t) values ('png','extension','','')")
	exec("insert into other (name, data, coverage) values ('file_storage','db','')")

	return db
}

func file_db_storage_upload(t *testing.T, ip string, file_name string, data []byte, replace bool) (route.Api_file_upload_result, *tool.Api_error) {
	t.Helper()

	return route.Api_file_upload_post_reader(
		tool.Config{IP: ip},
		file_name,
		bytes.NewReader(data),
		"png",
		"direct_input",
		"",
		"",
		false,
		false,
		replace,
	)
}

func file_db_storage_count(t *testing.T, db *sql.DB, doc_name string) int {
	t.Helper()

	count := 0
	if err := db.QueryRow("select count(*) from file_blob where doc_name = ?", doc_name).Scan(&count); err != nil {
		t.Fatalf("count file_blob rows: %v", err)
	}

	return count
}

func file_db_storage_read(t *testing.T, db *sql.DB, doc_name string) []byte {
	t.Helper()

	reader, err := tool.File_blob_open(db, doc_name)
	if err != nil {
		t.Fatalf("open file blob: %v", err)
	}
	defer reader.Close()

	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read file blob: %v", err)
	}

	return data
}

func Test_file_db_storage_roundtrip(t *testing.T) {
	db := file_db_storage_setup(t)

	doc_name := "file:Photo.png"
	payload := []byte("database backed file bytes")

	result, api_err := file_db_storage_upload(t, "owner_ip", "Photo", payload, false)
	if api_err != nil {
		t.Fatalf("upload error = %v, want ok", api_err)
	}
	if result.Doc_name != doc_name {
		t.Fatalf("upload data = %q, want %q", result.Doc_name, doc_name)
	}

	if got := file_db_storage_read(t, db, doc_name); !bytes.Equal(got, payload) {
		t.Fatalf("stored bytes = %q, want %q", got, payload)
	}
	if got := file_db_storage_count(t, db, doc_name); got != 1 {
		t.Fatalf("chunk rows = %d, want 1", got)
	}

	reader, err := tool.File_blob_open(db, doc_name)
	if err != nil {
		t.Fatalf("open file blob: %v", err)
	}
	defer reader.Close()
	if reader.Size() != int64(len(payload)) {
		t.Fatalf("blob size = %d, want %d", reader.Size(), len(payload))
	}
	if len(reader.Etag()) != 64 {
		t.Fatalf("etag = %q, want 64 hex characters", reader.Etag())
	}

	var doc_data string
	if err := db.QueryRow("select data from data where title = ?", doc_name).Scan(&doc_data); err != nil {
		t.Fatalf("read file document: %v", err)
	}
	if doc_data == "" {
		t.Fatal("file document data is empty")
	}
}

func Test_file_db_storage_chunk_and_seek(t *testing.T) {
	db := file_db_storage_setup(t)

	if _, err := db.Exec("insert into other (name, data, coverage) values ('upload','8','')"); err != nil {
		t.Fatalf("seed upload limit: %v", err)
	}

	doc_name := "file:Big.png"
	payload := make([]byte, tool.File_blob_chunk_size*2+12345)
	for index := range payload {
		payload[index] = byte(index % 251)
	}

	_, api_err := file_db_storage_upload(t, "owner_ip", "Big", payload, false)
	if api_err != nil {
		t.Fatalf("upload error = %v, want ok", api_err)
	}

	if got := file_db_storage_count(t, db, doc_name); got != 3 {
		t.Fatalf("chunk rows = %d, want 3", got)
	}
	if got := file_db_storage_read(t, db, doc_name); !bytes.Equal(got, payload) {
		t.Fatalf("stored bytes differ at chunk boundaries")
	}

	reader, err := tool.File_blob_open(db, doc_name)
	if err != nil {
		t.Fatalf("open file blob: %v", err)
	}
	defer reader.Close()

	// http.ServeContent가 하는 것과 같은 방식으로 크기를 구한다.
	size, err := reader.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatalf("seek end: %v", err)
	}
	if size != int64(len(payload)) {
		t.Fatalf("seek end size = %d, want %d", size, len(payload))
	}

	offset := int64(tool.File_blob_chunk_size + 100)
	if _, err := reader.Seek(offset, io.SeekStart); err != nil {
		t.Fatalf("seek start: %v", err)
	}
	window := make([]byte, 200)
	if _, err := io.ReadFull(reader, window); err != nil {
		t.Fatalf("read window: %v", err)
	}
	if !bytes.Equal(window, payload[offset:offset+200]) {
		t.Fatalf("windowed read differs from source bytes")
	}
}

func Test_file_db_storage_serve_content_range(t *testing.T) {
	db := file_db_storage_setup(t)

	doc_name := "file:Range.png"
	payload := []byte("0123456789abcdefghij")
	_, api_err := file_db_storage_upload(t, "owner_ip", "Range", payload, false)
	if api_err != nil {
		t.Fatalf("upload error = %v, want ok", api_err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/blob", func(c *gin.Context) {
		reader, err := tool.File_blob_open(db, doc_name)
		if err != nil {
			c.String(http.StatusNotFound, "")
			return
		}
		defer reader.Close()

		c.Header("ETag", `"`+reader.Etag()+`"`)
		http.ServeContent(c.Writer, c.Request, "range.png", time.Time{}, reader)
	})

	request := httptest.NewRequest(http.MethodGet, "/blob", nil)
	request.Header.Set("Range", "bytes=5-9")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusPartialContent {
		t.Fatalf("range status = %d, want 206", recorder.Code)
	}
	if got := recorder.Body.Bytes(); !bytes.Equal(got, payload[5:10]) {
		t.Fatalf("range body = %q, want %q", got, payload[5:10])
	}
	if got := recorder.Header().Get("Content-Range"); got != "bytes 5-9/20" {
		t.Fatalf("content-range = %q, want bytes 5-9/20", got)
	}
}

func Test_file_db_storage_replace_rename_delete(t *testing.T) {
	db := file_db_storage_setup(t)

	doc_name := "file:Logo.png"
	if _, api_err := file_db_storage_upload(t, "owner_ip", "Logo", []byte("first-bytes"), false); api_err != nil {
		t.Fatalf("initial upload failed")
	}

	first_reader, err := tool.File_blob_open(db, doc_name)
	if err != nil {
		t.Fatalf("open first blob: %v", err)
	}
	first_etag := first_reader.Etag()
	_ = first_reader.Close()

	_, api_err := file_db_storage_upload(t, "owner_ip", "Logo", []byte("second-bytes"), true)
	if api_err != nil {
		t.Fatalf("replace error = %v, want ok", api_err)
	}
	if got := file_db_storage_read(t, db, doc_name); !bytes.Equal(got, []byte("second-bytes")) {
		t.Fatalf("replace stored bytes = %q", got)
	}
	if got := file_db_storage_count(t, db, doc_name); got != 1 {
		t.Fatalf("replace chunk rows = %d, want 1", got)
	}

	second_reader, err := tool.File_blob_open(db, doc_name)
	if err != nil {
		t.Fatalf("open second blob: %v", err)
	}
	second_etag := second_reader.Etag()
	_ = second_reader.Close()
	if first_etag == second_etag {
		t.Fatal("etag did not change after replace")
	}

	rename_values := url.Values{}
	rename_values.Set("name", "Logo2")
	_, rename_err := route.Api_edit_file_rename_post(tool.Config{IP: "owner_ip"}, doc_name, rename_values)
	if rename_err != nil {
		t.Fatalf("rename error = %v, want ok", rename_err)
	}
	new_doc_name := "file:Logo2.png"
	if got := file_db_storage_read(t, db, new_doc_name); !bytes.Equal(got, []byte("second-bytes")) {
		t.Fatalf("renamed blob bytes = %q", got)
	}
	if got := file_db_storage_count(t, db, doc_name); got != 0 {
		t.Fatalf("old doc blob rows = %d, want 0", got)
	}

	_, delete_err := route.Api_edit_file_delete_post(tool.Config{IP: "owner_ip"}, new_doc_name, url.Values{})
	if delete_err != nil {
		t.Fatalf("delete error = %v, want ok", delete_err)
	}
	if got := file_db_storage_count(t, db, new_doc_name); got != 0 {
		t.Fatalf("deleted blob rows = %d, want 0", got)
	}
}

func Test_file_db_storage_rejects_oversize_and_empty(t *testing.T) {
	db := file_db_storage_setup(t)

	if _, err := db.Exec("insert into other (name, data, coverage) values ('upload','1','')"); err != nil {
		t.Fatalf("seed upload limit: %v", err)
	}

	oversize := make([]byte, 1000*1000+1)
	result, api_err := file_db_storage_upload(t, "owner_ip", "Oversize", oversize, false)
	if api_err == nil || api_err.Code != "file too large" {
		t.Fatalf("oversize result = %v, want file too large", result)
	}
	if got := file_db_storage_count(t, db, "file:Oversize.png"); got != 0 {
		t.Fatalf("oversize chunk rows = %d, want 0 (rolled back)", got)
	}

	empty_result, empty_result_err := file_db_storage_upload(t, "owner_ip", "Empty", []byte{}, false)
	if empty_result_err == nil || empty_result_err.Code != "invalid data" {
		t.Fatalf("empty result = %v, want invalid data", empty_result)
	}
}

func Test_file_db_storage_requires_upload_permission(t *testing.T) {
	db := file_db_storage_setup(t)

	if _, err := db.Exec("delete from alist where name = 'ip' and acl = 'upload'"); err != nil {
		t.Fatalf("remove upload permission: %v", err)
	}

	_, api_err := file_db_storage_upload(t, "1.2.3.4", "Anon", []byte("bytes"), false)
	if api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("anonymous upload error = %v, want require auth", api_err)
	}
	if got := file_db_storage_count(t, db, "file:Anon.png"); got != 0 {
		t.Fatalf("anonymous upload wrote %d chunk rows", got)
	}
}

func Test_file_db_storage_reads_legacy_local_files(t *testing.T) {
	db := file_db_storage_setup(t)

	local_dir := filepath.Join(t.TempDir(), "images")
	if err := os.MkdirAll(local_dir, 0o755); err != nil {
		t.Fatalf("mkdir local dir: %v", err)
	}
	if _, err := db.Exec("insert into other (name, data, coverage) values ('image_where', ?, '')", local_dir); err != nil {
		t.Fatalf("seed image_where: %v", err)
	}

	storage_name := tool.File_name_to_dir("Legacy", "png")
	if err := os.WriteFile(filepath.Join(local_dir, storage_name), []byte("legacy-local-bytes"), 0o644); err != nil {
		t.Fatalf("write legacy file: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data) values ('file:Legacy.png', 'legacy page')"); err != nil {
		t.Fatalf("seed legacy document: %v", err)
	}

	// 저장 모드가 DB여도 예전 로컬 파일은 계속 읽을 수 있어야 한다.
	if exist := route.Api_image_exist(storage_name); !exist.Exists() {
		t.Fatalf("legacy local file not reported: %v", exist)
	}
	if _, valid := tool.Get_user_profile_image_name(db, "Legacy.png"); !valid {
		t.Fatal("legacy local file not accepted for profile image")
	}
	if page := route.View_w_file_data(db, "file:Legacy.png"); page == "" {
		t.Fatal("file page is empty for legacy local file")
	}
	if got := file_db_storage_count(t, db, "file:Legacy.png"); got != 0 {
		t.Fatalf("legacy file unexpectedly has %d blob rows", got)
	}
}

func Test_file_db_storage_allows_files_over_16mb(t *testing.T) {
	db := file_db_storage_setup(t)

	// DB 저장 모드에는 별도 상한이 없고 관리자 업로드 한도만 적용된다.
	if _, err := db.Exec("insert into other (name, data, coverage) values ('upload','20','')"); err != nil {
		t.Fatalf("seed upload limit: %v", err)
	}

	doc_name := "file:Huge.png"
	payload := make([]byte, 17*1000*1000+7)
	for index := range payload {
		payload[index] = byte(index % 253)
	}

	_, api_err := file_db_storage_upload(t, "owner_ip", "Huge", payload, false)
	if api_err != nil {
		t.Fatalf("large upload error = %v, want ok", api_err)
	}

	want_chunks := (len(payload) + tool.File_blob_chunk_size - 1) / tool.File_blob_chunk_size
	if got := file_db_storage_count(t, db, doc_name); got != want_chunks {
		t.Fatalf("chunk rows = %d, want %d", got, want_chunks)
	}
	if got := file_db_storage_read(t, db, doc_name); !bytes.Equal(got, payload) {
		t.Fatalf("large file bytes differ")
	}
}

func Test_file_first_init_defaults_to_db_storage(t *testing.T) {
	db := audit_setup(t, "sqlite")

	if got := tool.Get_file_storage_type(db); got != "local" {
		t.Fatalf("initial storage type = %q, want local before First_init", got)
	}

	tool.First_init(db)
	if got := tool.Get_file_storage_type(db); got != "db" {
		t.Fatalf("storage type after First_init = %q, want db", got)
	}

	// 관리자가 로컬을 명시적으로 고른 상태에서 다시 실행해도 덮어쓰지 않는다.
	if _, err := db.Exec("update other set data = '' where name = 'file_storage'"); err != nil {
		t.Fatalf("set local storage: %v", err)
	}
	tool.First_init(db)
	if got := tool.Get_file_storage_type(db); got != "local" {
		t.Fatalf("storage type after second First_init = %q, want local", got)
	}
}

func Test_file_db_storage_local_mode_reads_db_blobs(t *testing.T) {
	db := file_db_storage_setup(t)

	payload := []byte("db-backed-bytes")
	if _, api_err := file_db_storage_upload(t, "owner_ip", "Switch", payload, false); api_err != nil {
		t.Fatal("upload failed")
	}

	// 로컬 모드로 되돌려도 DB에 남아 있는 파일은 계속 읽혀야 한다.
	if _, err := db.Exec("update other set data = '' where name = 'file_storage'"); err != nil {
		t.Fatalf("switch to local: %v", err)
	}
	if got := tool.Get_file_storage_type(db); got != "local" {
		t.Fatalf("storage type = %q, want local", got)
	}

	storage_name := tool.File_name_to_dir("Switch", "png")
	if exist := route.Api_image_exist(storage_name); !exist.Exists() {
		t.Fatalf("db blob not reported after switching to local: %v", exist)
	}
	if _, valid := tool.Get_user_profile_image_name(db, "Switch.png"); !valid {
		t.Fatal("db blob not accepted for profile image after switching to local")
	}
	if page := route.View_w_file_data(db, "file:Switch.png"); page == "" {
		t.Fatal("file page is empty for db blob after switching to local")
	}
}
