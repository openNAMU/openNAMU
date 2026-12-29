package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

func Test_markup_links_use_base_path(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})
	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	render := func(markup_name string, source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(
			db, "BasePathDoc", source, markup_name, "test", "view", map[string]any{}, "1.2.3.4",
		)["data"]
	}

	html := render("namumark", "[[Target]] [[Target|label]] [[https://example.com|external]] [[#section]]")
	if !strings.Contains(html, `href="/wiki/w/Target"`) {
		t.Fatalf("namumark internal link missing base path: %s", html)
	}
	if strings.Contains(html, `href="/w/`) {
		t.Fatalf("namumark internal link lacks base path: %s", html)
	}
	if !strings.Contains(html, `href="https://example.com"`) {
		t.Fatalf("external link was changed: %s", html)
	}
	if !strings.Contains(html, `href="#section"`) {
		t.Fatalf("anchor link was changed: %s", html)
	}

	html = render("namumark", "[[분류:BaseCategory]]")
	if !strings.Contains(html, `href="/wiki/w/category:BaseCategory"`) {
		t.Fatalf("category link missing base path: %s", html)
	}

	html = render("namumark", "[include(BaseMissingTemplate)]")
	if !strings.Contains(html, `href="/wiki/w/BaseMissingTemplate"`) {
		t.Fatalf("missing include link missing base path: %s", html)
	}

	if _, err := db.Exec("delete from data where title = 'BaseIncluded'"); err != nil {
		t.Fatalf("reset included doc: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data) values ('BaseIncluded', '[[IncludedTarget]]')"); err != nil {
		t.Fatalf("seed included doc: %v", err)
	}
	html = render("namumark", "[include(BaseIncluded)]")
	if !strings.Contains(html, `href="/wiki/w/IncludedTarget"`) {
		t.Fatalf("included document link missing base path: %s", html)
	}

	if _, err := db.Exec("delete from data where title = 'file:BasePathFile.png'"); err != nil {
		t.Fatalf("reset file doc: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data) values ('file:BasePathFile.png', 'file')"); err != nil {
		t.Fatalf("seed file doc: %v", err)
	}
	html = render("namumark", "[[파일:BasePathFile.png]]")
	if !strings.Contains(html, `src="/wiki/image/`) || !strings.Contains(html, `href="/wiki/w/file:`) {
		t.Fatalf("file link missing base path: %s", html)
	}

	html = render("namumark", "[[out:https://example.com/a.png]]")
	if !strings.Contains(html, `src="https://example.com/a.png"`) {
		t.Fatalf("external image was changed: %s", html)
	}

	html = render("macromark", "[a(Target)] [ex(https://example.com,External)] [img(alt,src=/image/Test.png)]")
	if !strings.Contains(html, `href="/wiki/w/Target"`) {
		t.Fatalf("macromark internal link missing base path: %s", html)
	}
	if strings.Contains(html, `href="/w/`) {
		t.Fatalf("macromark internal link lacks base path: %s", html)
	}
	if !strings.Contains(html, `href="https://example.com"`) {
		t.Fatalf("macromark external link was changed: %s", html)
	}
	if !strings.Contains(html, `src="/wiki/image/Test.png"`) {
		t.Fatalf("macromark image path missing base path: %s", html)
	}

	html = render("markdown", "[Target](/w/Target) [Target2](Target2) ![alt](/image/Test.png)")
	if !strings.Contains(html, `href="/wiki/w/Target"`) {
		t.Fatalf("markdown absolute internal link missing base path: %s", html)
	}
	if !strings.Contains(html, `href="/wiki/w/Target2"`) {
		t.Fatalf("markdown internal link missing base path: %s", html)
	}
	if !strings.Contains(html, `src="/wiki/image/Test.png"`) {
		t.Fatalf("markdown image path missing base path: %s", html)
	}
}

func Test_auto_link_uses_base_path(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})
	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	db := Setup_namumark_db(t)
	defer tool.DB_close(db)
	Seed_auto_link_documents(t, db, "BaseAutoTarget")
	Set_auto_link_setting(t, db, map[string]string{"auto_link": "on"})

	html := Markup_render_for_test(t, db, "BaseAutoDoc", "BaseAutoTarget")
	if !strings.Contains(html, `href="/wiki/w/BaseAutoTarget"`) {
		t.Fatalf("auto link missing base path: %s", html)
	}
}
