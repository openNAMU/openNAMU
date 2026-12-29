package test

import (
	"strings"
	"testing"

	"github.com/flosch/pongo2/v6"

	"opennamu/route/tool"
)

func init() {
	pongo2.RegisterFilter("url_for", func(in *pongo2.Value, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
		return pongo2.AsValue(tool.Url_with_base_path(in.String())), nil
	})
}

func Test_inject_html_base_path_helper(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})

	original := `<!doctype html><html><head data-test="a>b"><script src="/views/app.js"></script></head><body><a href="/w/Doc">doc</a></body></html>`
	if got := tool.Inject_html_base_path_helper(original); got != original {
		t.Fatalf("empty base path changed html:\n%s", got)
	}
	if got := tool.Base_path_helper_script(); got != "" {
		t.Fatalf("empty base path helper script = %q", got)
	}

	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	helper := tool.Base_path_helper_script()
	if !strings.Contains(helper, `window.OpenNAMUBasePath="/wiki"`) || !strings.Contains(helper, `window.opennamu_url=function(path)`) {
		t.Fatalf("helper script missing expected API:\n%s", helper)
	}

	got := tool.Inject_html_base_path_helper(original)
	head_end := strings.Index(got, `>`)
	if head_end < 0 || !strings.HasPrefix(got, `<!doctype html><html><head data-test="a>b">`) {
		t.Fatalf("unexpected head output:\n%s", got)
	}
	helper_index := strings.Index(got, `window.OpenNAMUBasePath=`)
	script_index := strings.Index(got, `src="/views/app.js"`)
	if helper_index < 0 || script_index < 0 || helper_index > script_index {
		t.Fatalf("helper not injected before head scripts:\n%s", got)
	}
	if !strings.Contains(got, `</head><body><a href="/w/Doc">`) {
		t.Fatalf("html body changed unexpectedly:\n%s", got)
	}

	fragment := `<a href="/w/Doc">doc</a>`
	got_fragment := tool.Inject_html_base_path_helper(fragment)
	if !strings.HasPrefix(got_fragment, helper) || !strings.HasSuffix(got_fragment, fragment) {
		t.Fatalf("fragment fallback injection unexpected:\n%s", got_fragment)
	}
}

func Test_base_path_url_for_filter_and_template_helper(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})

	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	tpl, err := pongo2.FromString(`<a href="{{ "/w/Filtered"|url_for }}">{{ "/w/Filtered"|url_for }}</a>`)
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}
	out, err := tpl.Execute(pongo2.Context{})
	if err != nil {
		t.Fatalf("execute template: %v", err)
	}
	if out != `<a href="/wiki/w/Filtered">/wiki/w/Filtered</a>` {
		t.Fatalf("url_for filter output = %q", out)
	}

	db := Setup_rss_db(t, false)
	defer tool.DB_close(db)
	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	rendered := tool.Get_template(db, config, "Test", "body", nil, nil, map[string]string{})
	for _, needle := range []string{
		`window.OpenNAMUBasePath="/wiki"`,
		`window.opennamu_url=function(path)`,
		`href="/wiki/recent_changes"`,
		`src="/wiki/views/ringo/js/skin_set_do.js`,
		`src="/wiki/views/ringo/js/sidebar.js`,
		`src="/wiki/views/ringo/js/skin_set.js`,
	} {
		if !strings.Contains(rendered, needle) {
			t.Fatalf("ringo page under base path missing %q", needle)
		}
	}
	if strings.Index(rendered, `window.OpenNAMUBasePath=`) > strings.Index(rendered, `src="/wiki/views/ringo/js/skin_set_do.js`) {
		t.Fatalf("ringo helper script injected after skin_set_do.js")
	}
	if strings.Contains(rendered, `<a href="/recent_changes">`) {
		t.Fatalf("ringo page still contains unprefixed root link")
	}

	_ = tool.Set_base_path("")
	rendered_empty := tool.Get_template(db, config, "Test", "body", nil, nil, map[string]string{})
	if strings.Contains(rendered_empty, `OpenNAMUBasePath`) || strings.Contains(rendered_empty, `opennamu_url`) {
		t.Fatalf("base path helper injected when base path is empty")
	}
}

func Test_ringo_assets_use_base_path_helper(t *testing.T) {
	sidebar, err := tool.Read_view_file("ringo/js/sidebar.js")
	if err != nil {
		t.Fatalf("read sidebar: %v", err)
	}
	sidebar_text := string(sidebar)
	for _, needle := range []string{
		`window.opennamu_url`,
		`fetch(ringo_do_url("/api/recent_change/10"))`,
		`fetch(ringo_do_url("/api/v2/bbs/recent/-1/10"))`,
		`fetch(ringo_do_url("/api/v2/bbs/main"))`,
		`ringo_do_url('/w/'`,
		`ringo_do_url('/bbs/w/'`,
	} {
		if !strings.Contains(sidebar_text, needle) {
			t.Fatalf("sidebar.js missing %q", needle)
		}
	}

	skin_set, err := tool.Read_view_file("ringo/js/skin_set.js")
	if err != nil {
		t.Fatalf("read skin_set: %v", err)
	}
	skin_set_text := string(skin_set)
	for _, needle := range []string{
		`ringo_skin_set_path()`,
		`window.opennamu_url('/change/skin_set')`,
		`ringo_cookie_path()`,
	} {
		if !strings.Contains(skin_set_text, needle) {
			t.Fatalf("skin_set.js missing %q", needle)
		}
	}

	skin_set_do, err := tool.Read_view_file("ringo/js/skin_set_do.js")
	if err != nil {
		t.Fatalf("read skin_set_do: %v", err)
	}
	if !strings.Contains(string(skin_set_do), `ringo_do_cookie_path()`) {
		t.Fatalf("skin_set_do.js missing cookie path helper")
	}
}
