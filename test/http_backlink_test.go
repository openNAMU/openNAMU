package test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

func Test_backlink_reset_http_under_write(t *testing.T) {
	gin.SetMode(gin.TestMode)

	db_dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(db_dir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	os.Setenv("NAMU_DB", db_dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")

	tool.DB_init()
	db := tool.DB_connect()
	defer tool.DB_close(db)

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}

	exec("insert into alist (name, acl) values ('owner','owner')")
	exec("insert into alist (name, acl) values ('admin','admin')")
	exec("insert into alist (name, acl) values ('user','user')")
	exec("insert into alist (name, acl) values ('ip','ip')")
	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")
	exec("insert into data (title, data) values ('Alpha','content')")
	exec("insert into data (title, data) values ('Beta','content')")

	r := gin.New()
	r.POST("/setting/backlink_reset", func(c *gin.Context) {
		config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
		form := map[string]string{"backlink_reset_load": "normal"}
		data := route.View_setting_backlink_reset_post(config, form)
		c.Header("Content-Type", "text/html; charset=utf-8")
		_, _ = c.Writer.Write([]byte(data))
	})
	ts := httptest.NewServer(r)
	defer ts.Close()

	var wg sync.WaitGroup
	var panicCount int64
	var status int
	var postErr string
	var elapsed time.Duration

	hold := 2 * time.Second
	wg.Add(1)
	go func() {
		defer wg.Done()
		tx, err := db.Begin()
		if err != nil {
			t.Logf("writer begin: %v", err)
			return
		}
		defer tx.Rollback()
		_, _ = tx.Exec(`update data set data = data || 'lock' where title = 'Alpha'`)
		time.Sleep(hold)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() {
			if rec := recover(); rec != nil {
				atomic.AddInt64(&panicCount, 1)
			}
		}()
		start := time.Now()
		resp, err := http.Post(ts.URL+"/setting/backlink_reset",
			"application/x-www-form-urlencoded",
			strings.NewReader("backlink_reset_load=normal"))
		if err != nil {
			postErr = err.Error()
			elapsed = time.Since(start)
			return
		}
		defer resp.Body.Close()
		status = resp.StatusCode
		elapsed = time.Since(start)
	}()

	wg.Wait()
	t.Logf("http status=%d post_err=%q panic=%d elapsed=%s", status, postErr, panicCount, elapsed)

	if panicCount != 0 {
		t.Fatalf("HTTP rebuild handler panicked: %d", panicCount)
	}
	if status == 0 {
		t.Errorf("no HTTP response received (hung?); post_err=%q panic=%d", postErr, panicCount)
	}
}
