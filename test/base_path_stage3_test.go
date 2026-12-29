package test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_base_path_redirects_cookies_and_frontpage(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})
	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	target, ok := tool.Get_redirect_target(tool.Get_redirect("/w/Doc"))
	if !ok || target != "/wiki/w/Doc" {
		t.Fatalf("redirect target = %q ok=%v", target, ok)
	}
	target, ok = tool.Get_redirect_target(tool.Get_redirect("https://github.com/login/oauth/authorize"))
	if !ok || target != "https://github.com/login/oauth/authorize" {
		t.Fatalf("external redirect target = %q ok=%v", target, ok)
	}
	if got := tool.Session_options(false).Path; got != "/wiki" {
		t.Fatalf("session cookie path = %q", got)
	}
	if got := tool.Base_cookie_path(); got != "/wiki" {
		t.Fatalf("base cookie path = %q", got)
	}

	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	if got := route.Get_frontpage_url(); got != "/wiki/w/FrontPage" {
		t.Fatalf("frontpage url = %q", got)
	}
	if _, err := db.Exec("insert into other (name, data, coverage) values ('frontpage_type', 'bbs', '')"); err != nil {
		t.Fatalf("set frontpage_type: %v", err)
	}
	if got := route.Get_frontpage_url(); got != "/wiki/bbs/main" {
		t.Fatalf("bbs frontpage url = %q", got)
	}
}

func Test_base_path_robots_sitemap_and_rss_urls(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})
	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	if _, err := db.Exec("insert into other (name, data, coverage) values ('domain', 'example.com', '')"); err != nil {
		t.Fatalf("seed domain: %v", err)
	}

	t.Chdir(t.TempDir())
	if err := os.WriteFile("sitemap.xml", []byte("sitemap"), 0644); err != nil {
		t.Fatalf("seed sitemap: %v", err)
	}
	robots := route.View_robots_txt(tool.Config{IP: "admin_ip", Session: &emptySession{}}, "example.com")
	for _, needle := range []string{
		"Disallow: /wiki/\n",
		"Allow: /wiki/$\n",
		"Allow: /wiki/w/\n",
		"Allow: /wiki/bbs/w/\n",
		"Allow: /wiki/sitemap.xml$\n",
		"Sitemap: http://example.com/wiki/sitemap.xml",
	} {
		if !strings.Contains(robots, needle) {
			t.Fatalf("robots missing %q:\n%s", needle, robots)
		}
	}

	if _, _, err := tool.Make_sitemap(db); err != nil {
		t.Fatalf("make sitemap: %v", err)
	}
	index_data, err := os.ReadFile(filepath.Join("sitemap.xml"))
	if err != nil {
		t.Fatalf("read sitemap index: %v", err)
	}
	file_data, err := os.ReadFile(filepath.Join("sitemap_0.xml"))
	if err != nil {
		t.Fatalf("read sitemap file: %v", err)
	}
	if !strings.Contains(string(index_data), "http://example.com/wiki/sitemap_0.xml") {
		t.Fatalf("sitemap index missing base path:\n%s", index_data)
	}
	if !strings.Contains(string(file_data), "http://example.com/wiki/w/PublicDoc") {
		t.Fatalf("sitemap item missing base path:\n%s", file_data)
	}

	if _, err := db.Exec("insert into rc (id, title, date, type) values ('1', 'RevDoc', '2026-01-01 00:00:00', 'normal')"); err != nil {
		t.Fatalf("seed recent change: %v", err)
	}
	rss := route.View_rss_recent(tool.Config{IP: "admin_ip", Session: &emptySession{}}, "example.com")
	if !strings.Contains(rss, "http://example.com/wiki/w/RevDoc") {
		t.Fatalf("rss link missing base path:\n%s", rss)
	}
	if !strings.Contains(rss, "http://example.com/wiki/recent_change") {
		t.Fatalf("rss channel link missing base path:\n%s", rss)
	}
}
