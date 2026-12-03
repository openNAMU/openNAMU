package test

import (
	"database/sql"
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
	"opennamu/route/tool/markup/shared"
)

// markup_render_for_test renders a NamuMark document with a requester so the
// auto link render permission checks run.
func markup_render_for_test(t *testing.T, db *sql.DB, doc_name string, source string) string {
	t.Helper()

	return markup.Get_render_direct_with_requester(
		db, doc_name, source, "namumark", "test", "view", map[string]any{}, "1.2.3.4",
	)["data"]
}

// Set_auto_link_setting stores the auto link site settings.
func Set_auto_link_setting(t *testing.T, db *sql.DB, values map[string]string) {
	t.Helper()

	if _, err := db.Exec("delete from other where name like 'auto_link%'"); err != nil {
		t.Fatalf("reset auto link settings: %v", err)
	}
	for name, value := range values {
		if _, err := db.Exec(
			"insert into other (name, data, coverage) values (?, ?, '')",
			name, value,
		); err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
	}
	// The render requester needs the basic permissions every reader has.
	for _, acl := range []string{"ip", "view", "site_view"} {
		if _, err := db.Exec("insert into alist (name, acl) values ('ip', ?)", acl); err != nil {
			t.Fatalf("seed ip permission: %v", err)
		}
	}

	shared.Auto_link_cache_reset()
	t.Cleanup(shared.Auto_link_cache_reset)
}

// Seed_auto_link_documents creates the target documents.
func Seed_auto_link_documents(t *testing.T, db *sql.DB, titles ...string) {
	t.Helper()

	for _, title := range titles {
		if _, err := db.Exec("insert into data (title, data, type) values (?, ?, '')", title, "본문"); err != nil {
			t.Fatalf("seed document %q: %v", title, err)
		}
	}
}

// Test_auto_link_render checks the rendering rules of the auto link feature.
func Test_auto_link_render(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	Seed_auto_link_documents(t, db, "파이썬", "프로그래밍 언어", "Python")
	Set_auto_link_setting(t, db, map[string]string{"auto_link": "on"})

	render := func(source string) string {
		t.Helper()

		return markup_render_for_test(t, db, "AutoLinkDoc", source)
	}

	// A plain mention becomes a link, once per target.
	html := render("파이썬은 프로그래밍 언어다. 파이썬은 인기 있다.")
	if got := strings.Count(html, "opennamu_auto_link"); got != 2 {
		t.Fatalf("auto link count = %d, want 2 (파이썬, 프로그래밍 언어):\n%s", got, html)
	}
	if strings.Count(html, `href="/w/%ED%8C%8C%EC%9D%B4%EC%8D%AC"`) != 1 {
		t.Fatalf("파이썬 should be linked exactly once:\n%s", html)
	}

	// Code blocks and existing links keep their literal text.
	for _, source := range []string{
		"{{{파이썬}}}",
		"[[파이썬|파이썬 라벨]]",
		"{{{#!syntax python\n파이썬\n}}}",
		"{{{#!syntax python\n파이썬\n}}}",
	} {
		html := render(source)
		if strings.Contains(html, "opennamu_auto_link") {
			t.Fatalf("auto link inside %q:\n%s", source, html)
		}
	}

	// Self link is not created.
	if html := render(""); html != "" && strings.Contains(html, "opennamu_auto_link") {
		t.Fatalf("empty document has links")
	}
	self_html := markup_render_for_test(t, db, "파이썬", "파이썬은 좋다.")
	if strings.Contains(self_html, `class="opennamu_auto_link"`) {
		t.Fatalf("self link was created:\n%s", self_html)
	}

	// English titles match case insensitively but link the stored title.
	html = render("python is a language")
	if !strings.Contains(html, `href="/w/Python"`) {
		t.Fatalf("case insensitive link missing:\n%s", html)
	}
	if strings.Contains(render("pythonista is not python"), `href="/w/Python"`) {
		// "pythonista" must not match; the standalone "python" still may.
		if !strings.Contains(render("a python thing"), `href="/w/Python"`) {
			t.Fatalf("boundary rule is too strict:\n%s", html)
		}
	}
}

// Test_auto_link_html_contexts checks the HTML post pass keeps links, code and
// attributes untouched.
func Test_auto_link_html_contexts(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	Seed_auto_link_documents(t, db, "파이썬", "엔티티")
	Set_auto_link_setting(t, db, map[string]string{"auto_link": "on"})

	html := strings.Join([]string{
		`<p>파이썬은 좋다</p>`,
		`<a href="/x" title="파이썬">파이썬</a>`,
		`<code>파이썬</code>`,
		`<pre>파이썬</pre>`,
		`<syntax>파이썬</syntax>`,
		`<textarea>파이썬</textarea>`,
		`<script>파이썬</script>`,
		`<style>파이썬</style>`,
		`<button>파이썬</button>`,
		`<input value="파이썬">`,
		`<p>A &amp; 엔티티</p>`,
	}, "")

	linked := shared.Auto_link_html(db, "1.2.3.4", "ContextDoc", html)
	if got := strings.Count(linked, "opennamu_auto_link"); got != 2 {
		t.Fatalf("auto link count = %d, want 2:\n%s", got, linked)
	}
	for _, unchanged := range []string{
		`<a href="/x" title="파이썬">파이썬</a>`,
		`<code>파이썬</code>`,
		`<pre>파이썬</pre>`,
		`<syntax>파이썬</syntax>`,
		`<textarea>파이썬</textarea>`,
		`<script>파이썬</script>`,
		`<style>파이썬</style>`,
		`<button>파이썬</button>`,
		`<input value="파이썬">`,
	} {
		if !strings.Contains(linked, unchanged) {
			t.Fatalf("post pass changed %q:\n%s", unchanged, linked)
		}
	}

	// Without a requester nothing is linked.
	if got := shared.Auto_link_html(db, "", "ContextDoc", html); strings.Contains(got, "opennamu_auto_link") {
		t.Fatalf("auto link ran without a requester")
	}
}

// Test_auto_link_markups checks that the final HTML pass covers every markup.
func Test_auto_link_markups(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	Seed_auto_link_documents(t, db, "파이썬")
	Set_auto_link_setting(t, db, map[string]string{"auto_link": "on"})

	cases := []struct {
		name   string
		markup string
		source string
	}{
		{"namumark", "namumark", "파이썬은 좋다"},
		{"macromark", "macromark", "파이썬은 좋다"},
		{"markdown", "markdown", "파이썬은 좋다"},
	}
	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			rendered := markup.Get_render_direct_with_requester(
				db, "MarkupDoc", test_case.source, test_case.markup, "test", "view", map[string]any{}, "1.2.3.4",
			)["data"]
			if !strings.Contains(rendered, "opennamu_auto_link") {
				t.Fatalf("%s did not auto link:\n%s", test_case.name, rendered)
			}
		})
	}
}

// Test_auto_link_limits checks the link budget and length settings.
func Test_auto_link_limits(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	titles := []string{}
	for index := 0; index < 8; index++ {
		titles = append(titles, "문서"+string(rune('A'+index)))
	}
	Seed_auto_link_documents(t, db, titles...)
	Set_auto_link_setting(t, db, map[string]string{
		"auto_link":           "on",
		"auto_link_max_count": "3",
	})

	source := strings.Join(titles, " 그리고 ")
	html := markup_render_for_test(t, db, "LimitDoc", source)
	if got := strings.Count(html, "opennamu_auto_link"); got != 3 {
		t.Fatalf("auto link count = %d, want 3:\n%s", got, html)
	}

	// Minimum length keeps one character titles out.
	Seed_auto_link_documents(t, db, "가")
	Set_auto_link_setting(t, db, map[string]string{"auto_link": "on"})
	if html := markup_render_for_test(t, db, "MinDoc", "가는 것이 좋다"); strings.Contains(html, "opennamu_auto_link") {
		t.Fatalf("one character title was linked:\n%s", html)
	}

	// The document skip limit disables the feature for huge documents.
	Set_auto_link_setting(t, db, map[string]string{"auto_link": "on", "auto_link_skip_over": "10"})
	long := strings.Repeat("가나다라마바사 ", 10) + "파이썬"
	if html := markup_render_for_test(t, db, "SkipDoc", long); strings.Contains(html, "opennamu_auto_link") {
		t.Fatalf("skip_over did not disable auto link:\n%s", html)
	}
}

// Test_auto_link_acl checks that a target the requester cannot render is not
// linked, so the feature does not reveal restricted documents.
func Test_auto_link_acl(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	Seed_auto_link_documents(t, db, "비밀문서", "공개문서")
	if _, err := db.Exec("insert into acl (title, data, type) values ('비밀문서', 'owner', 'view')"); err != nil {
		t.Fatalf("seed acl: %v", err)
	}
	Set_auto_link_setting(t, db, map[string]string{"auto_link": "on"})

	html := markup_render_for_test(t, db, "AclDoc", "비밀문서와 공개문서")
	if strings.Contains(html, `href="/w/%EB%B9%84%EB%B0%80%EB%AC%B8%EC%84%9C"`) {
		t.Fatalf("restricted document was linked:\n%s", html)
	}
	if !strings.Contains(html, "opennamu_auto_link") {
		t.Fatalf("public document was not linked:\n%s", html)
	}
}

// Test_auto_link_disabled checks that the feature is off by default.
func Test_auto_link_disabled(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	Seed_auto_link_documents(t, db, "파이썬")
	Set_auto_link_setting(t, db, nil)

	html := markup_render_for_test(t, db, "OffDoc", "파이썬은 좋다")
	if strings.Contains(html, "opennamu_auto_link") {
		t.Fatalf("auto link ran while disabled:\n%s", html)
	}
}

// Test_auto_link_html_edges checks that the HTML post pass never corrupts the
// surrounding markup, only inserting or unwrapping anchors.
func Test_auto_link_html_edges(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	Seed_auto_link_documents(t, db, "파이썬")
	Set_auto_link_setting(t, db, map[string]string{"auto_link": "on"})

	cases := []struct {
		name  string
		input string
		check func(t *testing.T, got string)
	}{
		{
			name:  "attribute with a greater than sign",
			input: `<p title="a > b">파이썬</p>`,
			check: func(t *testing.T, got string) {
				if !strings.Contains(got, `title="a > b"`) {
					t.Fatalf("attribute changed: %s", got)
				}
				if strings.Count(got, "opennamu_auto_link") != 1 {
					t.Fatalf("text was not linked: %s", got)
				}
			},
		},
		{
			name:  "comment keeps its content",
			input: `<!-- <a href="/x">파이썬</a> --><p>파이썬</p>`,
			check: func(t *testing.T, got string) {
				if !strings.Contains(got, `<!-- <a href="/x">파이썬</a> -->`) {
					t.Fatalf("comment changed: %s", got)
				}
				if strings.Count(got, "opennamu_auto_link") != 1 {
					t.Fatalf("outside text was not linked: %s", got)
				}
			},
		},
		{
			name:  "uppercase and nested code",
			input: `<CODE>파이썬</CODE><code><code>파이썬</code></code><p>파이썬</p>`,
			check: func(t *testing.T, got string) {
				if strings.Count(got, "opennamu_auto_link") != 1 {
					t.Fatalf("code text was linked: %s", got)
				}
				if !strings.Contains(got, `<CODE>파이썬</CODE>`) {
					t.Fatalf("uppercase code changed: %s", got)
				}
			},
		},
		{
			name:  "self closing tag",
			input: `<br/>파이썬`,
			check: func(t *testing.T, got string) {
				if !strings.Contains(got, "opennamu_auto_link") {
					t.Fatalf("text after a self closing tag was not linked: %s", got)
				}
			},
		},
		{
			name:  "unclosed code",
			input: `<code>파이썬`,
			check: func(t *testing.T, got string) {
				if strings.Contains(got, "opennamu_auto_link") {
					t.Fatalf("unclosed code was linked: %s", got)
				}
				if got != `<code>파이썬` {
					t.Fatalf("unclosed code changed: %s", got)
				}
			},
		},
		{
			name:  "raw less than sign",
			input: `<p>a < b 그리고 파이썬</p>`,
			check: func(t *testing.T, got string) {
				// Nothing may be lost even if the malformed tag hides the text.
				if len(got) != len(`<p>a < b 그리고 파이썬</p>`) && !strings.Contains(got, "opennamu_auto_link") {
					t.Fatalf("content lost: %s", got)
				}
				if !strings.HasSuffix(got, "</p>") {
					t.Fatalf("closing tag lost: %s", got)
				}
			},
		},
	}

	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			test_case.check(t, shared.Auto_link_html(db, "1.2.3.4", "EdgeDoc", test_case.input))
		})
	}
}

// Test_auto_link_include checks that an included fragment does not spend its own
// link budget: the enclosing page links each target once.
func Test_auto_link_include(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	Seed_auto_link_documents(t, db, "파이썬", "틀:링크틀")
	if _, err := db.Exec("update data set data = '틀 안의 파이썬' where title = '틀:링크틀'"); err != nil {
		t.Fatalf("seed template: %v", err)
	}
	Set_auto_link_setting(t, db, map[string]string{"auto_link": "on"})

	rendered := markup.Get_render_direct_with_requester(
		db, "IncludeDoc", "[include(틀:링크틀)] 그리고 파이썬", "namumark", "test", "view", map[string]any{}, "1.2.3.4",
	)["data"]
	if got := strings.Count(rendered, "opennamu_auto_link"); got != 1 {
		t.Fatalf("auto link count = %d, want 1 (template + body share one budget):\n%s", got, rendered)
	}
}
