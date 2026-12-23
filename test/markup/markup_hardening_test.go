package test

import (
	"strings"
	"testing"

	"opennamu/route/tool/markup"
	"opennamu/route/tool/markup/shared"
)

func Test_markup_style_and_parameter_hardening(t *testing.T) {
	for _, raw := range []string{
		"bgcolor=url(https://evil.test/p)",
		"bgcolor=image-set(https://evil.test/p)",
		"width=expression(alert(1))",
		"width=1px\\;background:red",
	} {
		_, style, _ := shared.Namumark_file_options(raw, "x")
		if strings.Contains(strings.ToLower(style), "url(") || strings.Contains(strings.ToLower(style), "image-set") || strings.Contains(strings.ToLower(style), "expression") || strings.Contains(style, "\\") {
			t.Fatalf("unsafe file style survived for %q: %q", raw, style)
		}
	}

	for _, style := range []string{
		"background:url(https://evil.test/p)",
		"background:u\\72 l(https://evil.test/p)",
		"background-image:\\75 rl(https://evil.test/p)",
		"color:red\x00",
	} {
		if got := shared.Namumark_html_safe_style(style); got != "" {
			t.Fatalf("unsafe html style survived for %q: %q", style, got)
		}
	}

	db := Setup_macromark_features_db(t)
	rendered := markup.Get_render_direct_with_requester(
		db, "StyleDoc", `{{{#!html <div style="background:u\72 l(https://evil.test/p)">x</div>}}}`, "namumark", "test", "view", map[string]any{}, "1.2.3.4",
	)["data"]
	if strings.Contains(rendered, "evil.test") || strings.Contains(strings.ToLower(rendered), "url(") {
		t.Fatalf("unsafe style reached rendered html: %s", rendered)
	}

	for _, source := range []string{
		strings.Repeat("[ [", 2000),
		strings.Repeat("[[|", 2000) + "]]",
		"'''" + strings.Repeat("[[", 2000) + strings.Repeat("a", 2000),
	} {
		html := markup.Get_render_direct_with_requester(db, "MarkerDoc", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
		if len(html) == 0 {
			t.Fatalf("adversarial input produced empty output")
		}
	}

	data := strings.Repeat("@a@", 2000)
	out := shared.Namumark_render_parameter_data(data, map[string]any{"a": strings.Repeat("A", 100000)})
	if len(out) > 512*1024 {
		t.Fatalf("parameter expansion exceeded budget: input=%d output=%d", len(data), len(out))
	}
	if got := shared.Namumark_render_parameter_data("prefix @a@ suffix", map[string]any{"a": "value"}); got != "prefix value suffix" {
		t.Fatalf("normal parameter substitution broken: %q", got)
	}
}
