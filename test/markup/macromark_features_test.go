package test

import (
	"database/sql"
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

func Setup_macromark_features_db(t *testing.T) *sql.DB {
	t.Helper()
	db := Setup_namumark_db(t)

	tool.First_init(db)
	if _, err := db.Exec("insert into alist (name, acl) values ('ip', 'view')"); err != nil {
		t.Fatalf("seed alist: %v", err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	set_markup := func(title string, markup string) {
		t.Helper()
		exec("insert into data_set (doc_name, set_name, set_data) values (?, 'document_markup', ?)", title, markup)
	}

	exec("insert into data (title, data) values (?, ?)", "MMChild", "[b(자식)] 값=@x@")
	set_markup("MMChild", "macromark")

	exec("insert into data (title, data) values (?, ?)", "MMParent", "[include(MMChild, x=9)]\n[include(MMChild)]")
	set_markup("MMParent", "macromark")

	exec("insert into data (title, data) values (?, ?)", "NMParent", "[include(MMChild, x=3)]")
	return db
}

func Test_macromark_div_class_and_tag(t *testing.T) {
	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	cases := []struct {
		name    string
		input   string
		want    []string
		notWant []string
	}{
		{
			name:  "class and style together",
			input: "[div(본문, style=color:red;, class=note)]",
			want:  []string{`<div class="note" style="color:red;">본문</div>`},
		},
		{
			name:  "class only",
			input: "[div(본문, class=only)]",
			want:  []string{`<div class="only" style="">본문</div>`},
		},
		{
			name:  "tag replaces the element",
			input: "[div(본문, tag=span)]",
			want:  []string{`<span style="">본문</span>`},
		},
		{
			name:    "disallowed tag falls back to div",
			input:   "[div(본문, tag=script)]",
			want:    []string{`<div style="">본문</div>`},
			notWant: []string{"<script"},
		},
	}
	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			html := markup.Get_render_direct_with_requester(db, "DivDoc", test_case.input, "macromark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
			for _, needle := range test_case.want {
				if !strings.Contains(html, needle) {
					t.Fatalf("output missing %q\n got: %s", needle, html)
				}
			}
			for _, needle := range test_case.notWant {
				if strings.Contains(html, needle) {
					t.Fatalf("output must not contain %q\n got: %s", needle, html)
				}
			}
		})
	}
}

func Test_macromark_if_macro(t *testing.T) {
	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	cases := []struct {
		name      string
		input     string
		parameter map[string]any
		want      string
		notWant   string
	}{
		{name: "true branch", input: "[if(1 == 1, 참, 거짓)]", want: "참", notWant: "거짓"},
		{name: "false branch", input: "[if(1 == 2, 참, 거짓)]", want: "거짓", notWant: "참"},
		{name: "missing else renders nothing", input: "[if(1 == 2, 참)]", want: "", notWant: "참"},
		{name: "logical operators", input: "[if(2 > 1 && 3 >= 3, 참)]", want: "참"},
		{name: "assignment and use", input: "[if(a = 5; a == 5, 참)]", want: "참"},
		{name: "parameter comparison", input: "[if(x == null, 없음, 있음)]", parameter: map[string]any{"x": "1"}, want: "있음"},
	}
	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			parameter := test_case.parameter
			if parameter == nil {
				parameter = map[string]any{}
			}
			rendered := markup.Get_render_direct_with_requester(db, "IfDoc", test_case.input, "macromark", "test", "view", parameter, "1.2.3.4")["data"]
			html := strings.TrimSuffix(strings.TrimPrefix(rendered, `<div id="opennamu_render_complete" class="opennamu_render_complete">`), "</div>")
			if html != test_case.want {
				t.Fatalf("output = %q, want %q", html, test_case.want)
			}
			if test_case.notWant != "" && strings.Contains(html, test_case.notWant) {
				t.Fatalf("output must not contain %q: %q", test_case.notWant, html)
			}
		})
	}
}

func Test_macromark_theme_blocks(t *testing.T) {
	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	light := map[string]any{}
	dark := map[string]any{"__opennamu_skin_set": map[string]string{"main_css_darkmode": "1"}}
	cases := []struct {
		name      string
		input     string
		parameter map[string]any
		want      string
	}{
		{name: "dark block in light mode", input: "[dark(다크)]", parameter: light, want: ""},
		{name: "white block in light mode", input: "[white(라이트)]", parameter: light, want: "라이트"},
		{name: "dark block in dark mode", input: "[dark(다크)]", parameter: dark, want: "다크"},
		{name: "white block in dark mode", input: "[white(라이트)]", parameter: dark, want: ""},
	}
	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			rendered := markup.Get_render_direct_with_requester(db, "ThemeDoc", test_case.input, "macromark", "test", "view", test_case.parameter, "1.2.3.4")["data"]
			html := strings.TrimSuffix(strings.TrimPrefix(rendered, `<div id="opennamu_render_complete" class="opennamu_render_complete">`), "</div>")
			if html != test_case.want {
				t.Fatalf("output = %q, want %q", html, test_case.want)
			}
		})
	}
}

func Test_macromark_include_macro(t *testing.T) {
	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	render := func(doc_name string, input string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, doc_name, input, "macromark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	t.Run("child document renders", func(t *testing.T) {
		html := render("Parent", "[include(MMChild, x=42)]")
		if !strings.Contains(html, "<b>자식</b>") || !strings.Contains(html, "값=42") {
			t.Fatalf("include did not render the child: %s", html)
		}
	})
	t.Run("missing document becomes a link", func(t *testing.T) {
		html := render("Parent", "[include(없는문서)]")
		if !strings.Contains(html, "opennamu_not_exist_link") || !strings.Contains(html, "(없는문서)") {
			t.Fatalf("missing include did not become a link: %s", html)
		}
	})
	t.Run("self include is not expanded", func(t *testing.T) {
		html := render("SelfDoc", "[include(SelfDoc)]")
		if strings.Contains(html, "[include(SelfDoc)]") {
			t.Fatalf("self include stayed literal: %s", html)
		}
	})
	t.Run("include budget stops after five", func(t *testing.T) {
		html := render("BudgetDoc", strings.Repeat("[include(MMChild)]", 8))
		if count := strings.Count(html, "<b>자식</b>"); count != 5 {
			t.Fatalf("budget rendered %d includes, want 5: %s", count, html)
		}
	})
	t.Run("namumark parent can include a macromark child", func(t *testing.T) {
		html := markup.Get_render_direct_with_requester(db, "NMParentDoc", "[include(MMChild, x=3)]", "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
		if !strings.Contains(html, "<b>자식</b>") || !strings.Contains(html, "값=3") {
			t.Fatalf("cross-markup include failed: %s", html)
		}
	})
	t.Run("include follows read permission", func(t *testing.T) {
		if _, err := db.Exec("insert into acl (title, data, type) values ('MMChild', 'owner', 'view')"); err != nil {
			t.Fatalf("seed acl: %v", err)
		}
		html := render("AclParent", "[include(MMChild)]")
		if strings.Contains(html, "<b>자식</b>") {
			t.Fatalf("include ignored the render ACL: %s", html)
		}
	})
}

func Test_macromark_include_parameter_escape(t *testing.T) {
	db := Setup_macromark_features_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values (?, ?)", "EscapeMacroTemplate", `[b(@a@)] [a(@a@)] [code(@a@)]`); err != nil {
		t.Fatalf("seed macromark template: %v", err)
	}
	if _, err := db.Exec("insert into data_set (doc_name, set_name, set_data) values (?, 'document_markup', ?)", "EscapeMacroTemplate", "macromark"); err != nil {
		t.Fatalf("seed macromark template markup: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data) values (?, ?)", "EscapeNamuTemplate", `[math(@a@)] [[@a@|L]]`); err != nil {
		t.Fatalf("seed namumark template: %v", err)
	}

	for _, parent_markup := range []string{"namumark", "macromark"} {
		for _, template_name := range []string{"EscapeMacroTemplate", "EscapeNamuTemplate"} {
			t.Run(parent_markup+"_"+template_name, func(t *testing.T) {
				html := markup.Get_render_direct_with_requester(db, "EscapeParent", `[include(`+template_name+`, a=foo\)bar)]`, parent_markup, "test", "view", map[string]any{}, "1.2.3.4")["data"]
				if !strings.Contains(html, `foo)bar`) || strings.Contains(html, `\)`) {
					t.Fatalf("escaped parameter was not preserved: %s", html)
				}
				switch template_name {
				case "EscapeMacroTemplate":
					if !strings.Contains(html, `<b>foo)bar</b>`) || !strings.Contains(html, `<code>foo)bar</code>`) || !strings.Contains(html, `>foo)bar</a>`) {
						t.Fatalf("macromark template macro or link broke: %s", html)
					}
				case "EscapeNamuTemplate":
					if !strings.Contains(html, `data-math="foo)bar"`) || !strings.Contains(html, `>L</a>`) {
						t.Fatalf("namumark template macro or link broke: %s", html)
					}
				}
			})
		}
	}
}
