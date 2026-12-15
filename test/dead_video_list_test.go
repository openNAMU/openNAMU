package test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

// Test_dead_video_notice_lives_in_dead_link_list locks the UI placement:
// unavailable YouTube videos are listed on the external-link dead list and are
// no longer injected into the document body.
func Test_dead_video_notice_lives_in_dead_link_list(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	exec("insert into data (title, data) values ('VideoDoc', 'video document')")
	exec("insert into back (link, title, type, data) values ('VideoDoc', ?, 'external_video', '')", tool.Ext_video_check_key("dQw4w9WgXcQ"))
	exec("insert into external_host_check (host, status, fail_since, last_checked, last_code) values (?, 'dead', '2026-01-01 00:00:00', '2026-01-01 00:00:00', '400')",
		tool.Ext_video_check_key("dQw4w9WgXcQ"))

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodGet, "/w/VideoDoc", nil)
	page, status := route.View_w(context, config, "VideoDoc", "")
	if status != http.StatusOK {
		t.Fatalf("document page status = %d, want 200", status)
	}
	if strings.Contains(page, tool.Get_language(db, "youtube_video_dead", true)) {
		t.Fatalf("document page still renders the inline dead-video notice")
	}

	dead_list := route.View_external_host_check_dead(config, "1")
	if !strings.Contains(dead_list, tool.Get_language(db, "youtube_video_dead", true)) {
		t.Fatalf("dead-link list is missing the dead-video section")
	}
	if !strings.Contains(dead_list, tool.HTML_escape(tool.Youtube_video_url("dQw4w9WgXcQ"))) {
		t.Fatalf("dead-link list is missing the dead video link")
	}
}
