package test

import (
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_view_list_recent_change_rss(t *testing.T) {
	db := Setup_rss_db(t, false)
	defer tool.DB_close(db)

	Seed_change(db, t, "1", "RSS Test Doc", "2026-10-19 12:00:00", "")

	config := tool.Config{IP: "192.168.0.1", Session: &emptySession{}}
	out := route.View_list_recent_change(config, "normal", "10", "1")

	menu_link := `<a href="/rss/recent">(RSS)</a>`
	if !strings.Contains(out, menu_link) {
		t.Errorf("recent-change menu missing RSS link %q", menu_link)
	}

	head_link := `<link rel="alternate" type="application/rss+xml" title="Recent changes" href="/rss/recent">`
	if !strings.Contains(out, head_link) {
		t.Errorf("rendered page head missing RSS <link> %q", head_link)
	}
}
