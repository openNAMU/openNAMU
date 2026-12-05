package test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"
	backlink_parser "opennamu/route/tool/markup/backlink"
)

func Test_Youtube_video_id(t *testing.T) {
	cases := []struct {
		raw     string
		want_id string
		want_ok bool
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=30", "dQw4w9WgXcQ", true},
		{"https://youtu.be/dQw4w9WgXcQ?t=30", "dQw4w9WgXcQ", true},
		{"https://www.youtube.com/shorts/dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"https://www.youtube.com/live/dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"https://www.youtube.com/embed/dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"https://example.com/watch?v=dQw4w9WgXcQ", "", false},
		{"https://www.youtube.com/watch?v=short", "", false},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ<script>", "", false},
		{"", "", false},
	}

	for _, test_case := range cases {
		got_id, got_ok := tool.Youtube_video_id(test_case.raw)
		if got_id != test_case.want_id || got_ok != test_case.want_ok {
			t.Fatalf("Youtube_video_id(%q) = (%q, %v), want (%q, %v)",
				test_case.raw, got_id, got_ok, test_case.want_id, test_case.want_ok)
		}
	}
}

func Test_Collect_namumark_youtube_entries(t *testing.T) {
	body := strings.Join([]string{
		"[[https://www.youtube.com/watch?v=dQw4w9WgXcQ]]",
		"[youtube(aaaaaaaaaaa,width=640,height=360)]",
		"[youtube(https://youtu.be/bbbbbbbbbbb?t=10)]",
	}, "\n")

	entries, _, _ := backlink_parser.Collect_namumark(nil, "YouTubeDoc", body)

	found := map[string]bool{}
	for _, entry := range entries {
		if entry.Type == "external_video" {
			found[entry.Target] = true
		}
	}
	for _, want := range []string{"youtube:dQw4w9WgXcQ", "youtube:aaaaaaaaaaa", "youtube:bbbbbbbbbbb"} {
		if !found[want] {
			t.Fatalf("missing %q in collected entries: %v", want, entries)
		}
	}
}

func Test_Ext_video_check_probe_response_mapping(t *testing.T) {
	status := http.StatusOK
	request_url := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request_url = r.URL.String()
		w.WriteHeader(status)
	}))
	defer server.Close()

	result := tool.Ext_video_check_probe(context.Background(), server.Client(), "dQw4w9WgXcQ", server.URL)
	if !result.Alive || result.Code != "200" {
		t.Fatalf("200 response = %+v, want alive 200", result)
	}
	if !strings.Contains(request_url, url.QueryEscape(tool.Youtube_video_url("dQw4w9WgXcQ"))) {
		t.Fatalf("oEmbed request url = %q", request_url)
	}

	status = http.StatusBadRequest
	result = tool.Ext_video_check_probe(context.Background(), server.Client(), "dQw4w9WgXcQ", server.URL)
	if result.Alive || result.Code != "400" {
		t.Fatalf("400 response = %+v, want unavailable 400", result)
	}

	status = http.StatusInternalServerError
	result = tool.Ext_video_check_probe(context.Background(), server.Client(), "dQw4w9WgXcQ", server.URL)
	if result.Alive || result.Code != "500" {
		t.Fatalf("500 response = %+v, want fail 500", result)
	}
}

func Test_Ext_video_check_candidates_and_api(t *testing.T) {
	db := Setup_ip_user_document_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec("insert into data (title, data) values ('YouTubeDoc', 'video document')")
	exec("insert into back (link, title, type, data) values ('YouTubeDoc', ?, 'external_video', '')", tool.Ext_video_check_key("dQw4w9WgXcQ"))
	exec("insert into back (link, title, type, data) values ('YouTubeDoc', ?, 'external_video', '')", tool.Ext_video_check_key("aaaaaaaaaaa"))
	exec("insert into external_host_check (host, status, fail_since, last_checked, last_code) values (?, 'dead', '2026-01-01 00:00:00', '2026-01-01 00:00:00', '400')",
		tool.Ext_video_check_key("dQw4w9WgXcQ"))
	exec("insert into external_host_check (host, status, fail_since, last_checked, last_code) values (?, 'alive', '', ?, '200')",
		tool.Ext_video_check_key("aaaaaaaaaaa"), time.Now().Format("2006-01-02 15:04:05"))

	config := tool.Config{IP: "203.0.113.7", Session: &emptySession{}}

	result, api_err := route.Api_w_video_check(config, "YouTubeDoc")
	if api_err != nil || result.Response != tool.Api_status_ok {
		t.Fatalf("Api_w_video_check response = %v, error = %v", result.Response, api_err)
	}
	video_ids := result.Data
	if len(video_ids) != 1 || video_ids[0] != "dQw4w9WgXcQ" {
		t.Fatalf("dead video ids = %v, want [dQw4w9WgXcQ]", video_ids)
	}

	html := route.View_w_video_check_html(db, video_ids)
	if !strings.Contains(html, tool.Youtube_video_url("dQw4w9WgXcQ")) {
		t.Fatalf("video notice html = %q", html)
	}

	// 최근 검사한 영상은 후보에서 제외된다.
	candidates, err := tool.Ext_video_check_candidates(db, time.Now(), 10)
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	for _, key := range candidates {
		if key == tool.Ext_video_check_key("aaaaaaaaaaa") {
			t.Fatalf("recently checked video is still a candidate: %v", candidates)
		}
	}
	found_unchecked := false
	for _, key := range candidates {
		if key == tool.Ext_video_check_key("dQw4w9WgXcQ") {
			found_unchecked = true
		}
	}
	if !found_unchecked {
		t.Fatalf("stale video is not a candidate: %v", candidates)
	}
}

func Test_Ext_video_check_cleanup_guards_host_cleanup(t *testing.T) {
	db := Setup_ip_user_document_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec("insert into data (title, data) values ('HostDoc', 'host document')")
	exec("insert into back (link, title, type, data) values ('HostDoc', 'example.com', 'external', '')")
	exec("insert into external_host_check (host, status, fail_since, last_checked, last_code) values ('example.com', 'alive', '', '', '200')")
	exec("insert into back (link, title, type, data) values ('HostDoc', ?, 'external_video', '')", tool.Ext_video_check_key("dQw4w9WgXcQ"))
	exec("insert into external_host_check (host, status, fail_since, last_checked, last_code) values (?, 'dead', '', '', '400')", tool.Ext_video_check_key("dQw4w9WgXcQ"))

	if _, err := tool.Ext_host_check_cleanup(db); err != nil {
		t.Fatalf("host cleanup: %v", err)
	}
	video_status_count := func(key string) int {
		count := 0
		if err := db.QueryRow("select count(*) from external_host_check where host = ?", key).Scan(&count); err != nil {
			t.Fatalf("count status: %v", err)
		}
		return count
	}
	if video_status_count(tool.Ext_video_check_key("dQw4w9WgXcQ")) != 1 {
		t.Fatal("host cleanup removed a video status row")
	}

	// 영상 링크가 사라지면 영상 정리가 해당 상태 행만 지운다.
	if _, err := db.Exec("delete from back where type = 'external_video'"); err != nil {
		t.Fatalf("delete video backlink: %v", err)
	}
	removed, err := tool.Ext_video_check_cleanup(db)
	if err != nil {
		t.Fatalf("video cleanup: %v", err)
	}
	if removed != 1 {
		t.Fatalf("video cleanup removed %d rows, want 1", removed)
	}
	if video_status_count(tool.Ext_video_check_key("dQw4w9WgXcQ")) != 0 {
		t.Fatal("stale video status row was not removed")
	}
	if video_status_count("example.com") != 1 {
		t.Fatal("video cleanup removed the host status row")
	}
}
