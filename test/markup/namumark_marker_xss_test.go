package test

import (
	"database/sql"
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
	"opennamu/route/tool/markup/namumark"
)

func Test_namumark_internal_marker_bytes_are_not_trusted_html(t *testing.T) {
	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "MarkerDoc", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	script_source := "\x02<script>alert(document.domain)</script>\x03"
	rendered := render(script_source)
	if strings.Contains(rendered, "<script>") {
		t.Fatalf("internal marker bytes injected raw script: %s", rendered)
	}
	if !strings.Contains(rendered, "&lt;script&gt;") {
		t.Fatalf("script text was not rendered as escaped text: %s", rendered)
	}

	img_source := "\x02<img src=x onerror=alert(1)>\x03"
	rendered = render(img_source)
	if strings.Contains(rendered, "<img") {
		t.Fatalf("internal marker bytes injected raw img: %s", rendered)
	}

	markers_source := "before\x00\x01\x02\x03\x04\x06\x07after"
	rendered = render(markers_source)
	if strings.ContainsAny(rendered, "\x00\x01\x02\x03\x04\x06\x07") {
		t.Fatalf("internal marker bytes survived rendering: %q", rendered)
	}
	if !strings.Contains(rendered, "beforeafter") {
		t.Fatalf("plain text around markers was lost: %q", rendered)
	}

	if _, err := db.Exec("delete from data where title = 'MarkerTemplate'"); err != nil {
		t.Fatalf("reset marker template: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data) values ('MarkerTemplate', '@x@')"); err != nil {
		t.Fatalf("seed marker template: %v", err)
	}
	parameter_source := "[include(MarkerTemplate, x=&#2;<script>alert(1)</script>&#3;)]"
	rendered = render(parameter_source)
	if strings.Contains(rendered, "<script>") {
		t.Fatalf("include parameter decoded to internal marker bytes and injected raw script: %s", rendered)
	}
	if !strings.Contains(rendered, "&lt;script&gt;") {
		t.Fatalf("include parameter script text was not escaped: %s", rendered)
	}

	rendered = render("[include(MarkerTemplate, x=&#0;&#1;&#2;&#3;&#4;&#6;&#7;tail)]")
	if strings.ContainsAny(rendered, "\x00\x01\x02\x03\x04\x06\x07") {
		t.Fatalf("include parameter markers survived: %q", rendered)
	}
	if !strings.Contains(rendered, "tail") {
		t.Fatalf("include parameter text lost: %q", rendered)
	}

	rendered = render("[include(&#0;&#1;&#2;Missing&#3;&#4;&#6;&#7;)]")
	if strings.ContainsAny(rendered, "\x00\x01\x02\x03\x04\x06\x07") {
		t.Fatalf("include name markers survived: %q", rendered)
	}
	if !strings.Contains(rendered, "Missing") {
		t.Fatalf("include name text lost: %q", rendered)
	}
}

func Test_namumark_include_hook_markers_are_removed(t *testing.T) {
	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("delete from data where title = 'MarkerHookChild'"); err != nil {
		t.Fatalf("reset hook child: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data) values ('MarkerHookChild', 'child')"); err != nil {
		t.Fatalf("seed hook child: %v", err)
	}
	if _, err := db.Exec("insert into data_set (doc_name, set_name, set_data) values ('MarkerHookChild', 'document_markup', 'macromark')"); err != nil {
		t.Fatalf("seed hook markup: %v", err)
	}

	original_hook := namumark.Namumark_include_render_hook
	defer func() {
		namumark.Namumark_include_render_hook = original_hook
	}()
	namumark.Namumark_include_render_hook = func(*sql.DB, string, string, string, map[string]any, int, map[string]int) (string, bool) {
		return "hook\x00\x01\x02\x03\x04\x06\x07tail", true
	}

	rendered := markup.Get_render_direct_with_requester(
		db, "MarkerDoc", "[include(MarkerHookChild)]", "namumark", "test", "view", map[string]any{}, "1.2.3.4",
	)["data"]
	if strings.ContainsAny(rendered, "\x00\x01\x02\x03\x04\x06\x07") {
		t.Fatalf("include hook markers survived: %q", rendered)
	}
	if !strings.Contains(rendered, "hooktail") {
		t.Fatalf("include hook text lost: %q", rendered)
	}
}

func Test_other_renderers_do_not_trust_internal_markers(t *testing.T) {
	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	source := "\x02<script>alert(1)</script>\x03"
	for _, markup_name := range []string{"macromark", "markdown", "monimark"} {
		rendered := markup.Get_render_direct_with_requester(
			db, "MarkerOtherDoc", source, markup_name, "test", "view", map[string]any{}, "1.2.3.4",
		)["data"]
		if strings.Contains(rendered, "<script") {
			t.Fatalf("%s trusted internal marker bytes as raw HTML: %s", markup_name, rendered)
		}
	}
}
