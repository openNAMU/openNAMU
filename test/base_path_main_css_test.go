package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
)

func Test_main_css_assets_use_base_path_safe_urls(t *testing.T) {
	css_data, err := tool.Read_view_file("main_css/css/main.css")
	if err != nil {
		t.Fatalf("read main_css main.css: %v", err)
	}
	css_text := string(css_data)
	if strings.Contains(css_text, "url(/views/") {
		t.Fatalf("main_css main.css still contains root-relative url(): %s", css_text)
	}
	if !strings.Contains(css_text, "url(../file/icon/tool.svg)") {
		t.Fatalf("main_css main.css missing relative tool icon url()")
	}

	shortcut_data, err := tool.Read_view_file("main_css/js/func/shortcut.js")
	if err != nil {
		t.Fatalf("read shortcut.js: %v", err)
	}
	shortcut_text := string(shortcut_data)
	for _, needle := range []string{
		`function shortcut_url(data)`,
		`function shortcut_get_pathname()`,
		`shortcut_url('/')`,
		`shortcut_url('/recent_change')`,
		`shortcut_url('/bbs/in/-1')`,
		`shortcut_url('/random')`,
		`shortcut_url('/w/' + doc_href)`,
		`shortcut_url('/edit/' + doc_href)`,
		`shortcut_url('/history/' + doc_href)`,
		`shortcut_get_pathname()`,
	} {
		if !strings.Contains(shortcut_text, needle) {
			t.Fatalf("shortcut.js missing %q", needle)
		}
	}

	editor_data, err := tool.Read_view_file("main_css/js/func/editor.js")
	if err != nil {
		t.Fatalf("read editor.js: %v", err)
	}
	editor_text := string(editor_data)
	for _, endpoint := range []string{
		"/api/v2/lang",
		"/upload",
		"/api/render",
		"/api/v2/user/setting/editor",
	} {
		if strings.Contains(editor_text, "fetch('"+endpoint+"'") || strings.Contains(editor_text, "fetch(\""+endpoint+"\"") {
			t.Fatalf("editor.js still has raw fetch for %s", endpoint)
		}
		if !strings.Contains(editor_text, "editor_url('"+endpoint+"')") && !strings.Contains(editor_text, "editor_url(\""+endpoint+"\"") {
			t.Fatalf("editor.js missing helper fetch for %s", endpoint)
		}
	}
	if strings.Count(editor_text, "fetch(editor_url(") != 6 {
		t.Fatalf("editor.js fetch(editor_url(...)) count = %d, want 6", strings.Count(editor_text, "fetch(editor_url("))
	}
	if !strings.Contains(editor_text, "https://cdn.jsdelivr.net/npm/monaco-editor@0.56.0/esm/vs") {
		t.Fatalf("editor.js external monaco worker base changed unexpectedly")
	}
}
