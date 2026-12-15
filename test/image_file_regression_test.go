package test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

func Test_Get_image_file_document_skips_null_type(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)

	image_dir := t.TempDir()
	if _, err := db.Exec("insert or replace into other (name, data, coverage) values ('image_where', ?, '')", image_dir); err != nil {
		t.Fatalf("seed image_where: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data, type) values ('file:aaa.png', '', NULL)"); err != nil {
		t.Fatalf("seed null type file: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data, type) values ('file:target.png', '', '')"); err != nil {
		t.Fatalf("seed target file: %v", err)
	}

	storage_name := tool.File_name_to_dir("target", "png")
	document_name, found := route.Get_image_file_document(db, storage_name)
	if !found || document_name != "file:target.png" {
		t.Fatalf("mapping = (%q, %v), want (file:target.png, true)", document_name, found)
	}
}

func Test_view_image_file_missing_has_no_store_cache(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)

	image_dir := t.TempDir()
	if _, err := db.Exec("insert or replace into other (name, data, coverage) values ('image_where', ?, '')", image_dir); err != nil {
		t.Fatalf("seed image_where: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data, type) values ('file:missing.png', '', '')"); err != nil {
		t.Fatalf("seed missing file document: %v", err)
	}

	router := gin.New()
	router.Use(tool.Session_middleware())
	router.GET("/image/*name", route.View_view_image_file)

	storage_name := tool.File_name_to_dir("missing", "png")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/image/"+storage_name+".cache_v1", nil)
	request.RemoteAddr = "192.0.2.88:1234"
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if _, err := os.Stat(filepath.Join(image_dir, storage_name)); !os.IsNotExist(err) {
		t.Fatalf("fixture unexpectedly exists: %v", err)
	}
}
