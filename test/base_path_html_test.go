package test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_rewrite_html_base_path(t *testing.T) {
	original := `<!DOCTYPE html><html><head>` +
		`<link rel="stylesheet" href="/views/a.css">` +
		`<script src="/views/a.js"></script>` +
		`<style>a{background:url(/views/a.png)}</style>` +
		`</head><body>` +
		`<a href="/w/Doc?x=1&amp;y=2">x</a>` +
		`<A HREF='/Edit'>e</A>` +
		`<img src=/image/a.png>` +
		`<img src="/image/b.png" />` +
		`<form action="/save"><button formaction="/goto">g</button></form>` +
		`<source srcset="/a.png 1x, /b.png 2x">` +
		`<object data="/object/data.bin"></object>` +
		`<div data="/not/url"></div>` +
		`<a href="//cdn.example.com/x">c</a>` +
		`<a href="https://example.com">e</a>` +
		`<a href="#anchor">a</a>` +
		`<p>&lt;a href="/w/Text"&gt;</p>` +
		`<script>const x="/w/Doc";</script>` +
		`</body></html>`

	if got := tool.Rewrite_html_base_path(original); got != original {
		t.Fatalf("empty base path rewrote html:\n%s", got)
	}

	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})
	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	got := tool.Rewrite_html_base_path(original)
	for _, needle := range []string{
		`href="/wiki/views/a.css"`,
		`src="/wiki/views/a.js"`,
		`<a href="/wiki/w/Doc?x=1&amp;y=2">`,
		`<A HREF="/wiki/Edit">`,
		`<img src="/wiki/image/a.png">`,
		`<img src="/wiki/image/b.png" />`,
		`<form action="/wiki/save"><button formaction="/wiki/goto">`,
		`<source srcset="/wiki/a.png 1x, /wiki/b.png 2x">`,
		`<object data="/wiki/object/data.bin">`,
		`<div data="/not/url">`,
		`<a href="//cdn.example.com/x">`,
		`<a href="https://example.com">`,
		`<a href="#anchor">`,
		`<p>&lt;a href="/w/Text"&gt;</p>`,
		`<script>const x="/w/Doc";</script>`,
	} {
		if !strings.Contains(got, needle) {
			t.Fatalf("rewritten html missing %q:\n%s", needle, got)
		}
	}
	if strings.Contains(got, `href="/w/Doc?`) {
		t.Fatalf("rewritten html still has root-relative document link:\n%s", got)
	}
	if !strings.Contains(got, `<style>a{background:url(/views/a.png)}</style>`) {
		t.Fatalf("style content was unexpectedly changed:\n%s", got)
	}
}

func Test_get_template_rewrites_custom_skin_links(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})
	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	if _, err := db.Exec("insert into other (name, data, coverage) values ('skin', 'custom_skin', '')"); err != nil {
		t.Fatalf("set custom skin: %v", err)
	}

	t.Chdir(t.TempDir())
	skin_dir := filepath.Join("views", "custom_skin")
	if err := os.MkdirAll(skin_dir, 0755); err != nil {
		t.Fatalf("mkdir custom skin: %v", err)
	}
	template := `<!doctype html><html><head>` +
		`<link rel="stylesheet" href="/views/custom_skin/style.css">` +
		`<script src="/views/custom_skin/app.js"></script>` +
		`</head><body>` +
		`<a href="/w/Custom">custom</a>` +
		`<form action="/edit/Custom"><button formaction="/goto">go</button></form>` +
		`<a href="https://example.com">external</a>` +
		`{{data|safe}}` +
		`</body></html>`
	if err := os.WriteFile(filepath.Join(skin_dir, "index.html"), []byte(template), 0644); err != nil {
		t.Fatalf("write custom skin: %v", err)
	}

	config := tool.Config{IP: "1.2.3.4", Session: &emptySession{}}
	out := tool.Get_template(db, config, "Custom", `<a href="/w/DataLink">data</a><a href="/wiki/w/Already">already</a>`, []any{}, [][]any{}, map[string]string{})
	for _, needle := range []string{
		`href="/wiki/views/custom_skin/style.css"`,
		`src="/wiki/views/custom_skin/app.js"`,
		`href="/wiki/w/Custom"`,
		`action="/wiki/edit/Custom"`,
		`formaction="/wiki/goto"`,
		`href="https://example.com"`,
		`href="/wiki/w/DataLink"`,
		`href="/wiki/w/Already"`,
	} {
		if !strings.Contains(out, needle) {
			t.Fatalf("custom skin output missing %q:\n%s", needle, out)
		}
	}
	if strings.Contains(out, `href="/w/Custom"`) || strings.Contains(out, `href="/w/DataLink"`) {
		t.Fatalf("custom skin output kept unprefixed link:\n%s", out)
	}
}

func Test_base_path_rewrites_view_and_user_html(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})
	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	out := route.View_main_other(config)
	if !strings.Contains(out, `href="/wiki/list/admin"`) {
		t.Fatalf("view output missing base path:\n%s", out)
	}
	if strings.Contains(out, `href="/list/admin"`) {
		t.Fatalf("view output kept unprefixed link:\n%s", out)
	}

	ip_html := tool.IP_parser(db, "regular_ip", "admin_ip")
	if !strings.Contains(ip_html, `href="/wiki/w/user:regular_ip"`) || !strings.Contains(ip_html, `href="/wiki/user_tool/regular_ip"`) {
		t.Fatalf("IP parser output missing base path: %s", ip_html)
	}
}

func Test_base_path_api_menu_and_vote_html(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})
	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	if _, err := db.Exec("insert into other (name, data, coverage) values ('top_menu', ?, '')", "Menu\n/w/FrontPage\nExternal\nhttps://example.com"); err != nil {
		t.Fatalf("seed top_menu: %v", err)
	}

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	wiki_set := route.Api_wiki_set(config)
	menu, ok := wiki_set.Data["top_menu"].([][]string)
	if !ok || len(menu) != 2 {
		t.Fatalf("top_menu = %#v", wiki_set.Data["top_menu"])
	}
	if menu[0][1] != "/wiki/w/FrontPage" || menu[1][1] != "https://example.com" {
		t.Fatalf("top_menu urls = %#v", menu)
	}

	ip_menu := tool.IP_menu(db, "admin_ip", "admin_ip", "")
	for _, items := range ip_menu {
		for _, item := range items {
			if len(item) > 0 && strings.HasPrefix(item[0], "/") && !strings.HasPrefix(item[0], "/wiki/") {
				t.Fatalf("IP_menu url missing base path: %q", item[0])
			}
		}
	}

	vote_html := tool.Vote_macro_html(db, "1")
	if !strings.Contains(vote_html, `href="/wiki/vote/1"`) {
		t.Fatalf("vote macro missing base path: %s", vote_html)
	}
}
