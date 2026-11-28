package test

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
	"opennamu/route/tool/markup/namumark"
)

// Setup_namumark_db builds a full schema and returns a connected sqlite DB.
func Setup_namumark_db(t *testing.T) *sql.DB {
	t.Helper()

	db_dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(db_dir, 0755); err != nil {
		t.Fatalf("mkdir db dir: %v", err)
	}
	os.Setenv("NAMU_DB", db_dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")

	tool.DB_init()
	return tool.DB_connect()
}

func Count_rows(db *sql.DB, t *testing.T, query string, args ...any) int {
	var c int
	if err := db.QueryRow(query, args...).Scan(&c); err != nil {
		t.Errorf("count query failed: %v", err)
	}
	return c
}

// Test_Namumark_external_backlink_collect verifies that a namumark document
// containing an inline external link produces an external backlink row with the
// normalized host title, and that link_count is NOT incremented for it.
func Test_Namumark_external_backlink_collect(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	doc_name := "ExtLinkDoc"
	content := "intro line\n[[https://Example.Com/Page|label text]]\nfinal"

	if _, err := db.Exec("insert into data (title, data) values (?, ?)", doc_name, content); err != nil {
		t.Fatalf("seed: %v", err)
	}

	markup.Render_namumark_backlink(db, doc_name, content)

	if Count_rows(db, t, "select count(*) from back where title=? and link=? and type='external'", "example.com", doc_name) != 1 {
		t.Fatalf("external backlink not persisted for %s", doc_name)
	}
	if c := Count_rows(db, t, "select count(*) from back where link=? and type='external'", doc_name); c != 1 {
		t.Fatalf("expected exactly 1 external backlink, got %d", c)
	}

	var lc int
	if err := db.QueryRow("select set_data from data_set where doc_name=? and set_name='link_count'", doc_name).Scan(&lc); err == nil && lc != 0 {
		t.Fatalf("link_count should be 0 for an external-only document, got %d", lc)
	}
}

// Test_Namumark_external_link_with_anchor_collect verifies that a namumark
// external link with query and fragment normalizes to just the host (the
// host is the only thing stored in V5).
func Test_Namumark_external_link_with_anchor_collect(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	doc_name := "AnchorDoc"
	content := "[[https://example.com/a?b=1#c]]\n"

	if _, err := db.Exec("insert into data (title, data) values (?, ?)", doc_name, content); err != nil {
		t.Fatalf("seed: %v", err)
	}

	markup.Render_namumark_backlink(db, doc_name, content)

	if Count_rows(db, t, "select count(*) from back where title=? and link=? and type='external'", "example.com", doc_name) != 1 {
		t.Fatalf("external backlink with host-normalized title not persisted for %s", doc_name)
	}
}

// Test_Namumark_external_redirect_collect verifies that a namumark document
// whose first line redirects to an external URL produces an external backlink
// row (the redirect branch calls Add_backlink before the collect_only
// early-return). The host is normalized (case lowercased) and stored.
func Test_namumark_redirect_first_line_differential_corpus(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name          string
		input         string
		render_type   string
		collect       bool
		want_data     string
		want_redirect bool
	}{
		{name: "external redirect and trailing lines", input: "#redirect https://Example.com/path#section\ntail", render_type: "view", want_data: `<a href="https://Example.com/path#section">(GO)</a><br>tail`, want_redirect: true},
		{name: "case-insensitive piped internal redirect", input: "  #ReDiReCt [[Target|label]]  \ntail", render_type: "view", want_data: `<a href="/w_from/Target">(GO)</a><br>tail`, want_redirect: true},
		{name: "Korean redirect and anchor", input: "#넘겨주기 Target#anchor\ntail", render_type: "view", want_data: `<a href="/w_from/Target#anchor">(GO)</a><br>tail`, want_redirect: true},
		{name: "later line is not a redirect", input: "body\n#redirect Target", render_type: "view", want_data: "body<br>#redirect Target"},
		{name: "limited rendering leaves redirect text", input: "#redirect Target\ntail", render_type: "thread", want_data: "#redirect Target<br>tail"},
		{name: "collect-only records redirect without output", input: "#redirect https://Example.com/path#section\ntail", render_type: "backlink", collect: true, want_redirect: true},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := namumark.Render_namumark(db, "RedirectCorpus", test_case.input, test_case.render_type, nil, 0, test_case.collect)
			got_data, _ := result["data"].(string)
			got_redirect, _ := result["redirect"].(bool)
			if got_data != test_case.want_data {
				t.Fatalf("rendered data = %q, want %q", got_data, test_case.want_data)
			}
			if got_redirect != test_case.want_redirect {
				t.Fatalf("redirect flag = %v, want %v", got_redirect, test_case.want_redirect)
			}
		})
	}
}

func Test_Namumark_external_redirect_collect(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	doc_name := "RedirectDoc"
	content := "#redirect https://Example.Com/Article#frag\ntail"

	if _, err := db.Exec("insert into data (title, data) values (?, ?)", doc_name, content); err != nil {
		t.Fatalf("seed: %v", err)
	}

	markup.Render_namumark_backlink(db, doc_name, content)

	if Count_rows(db, t, "select count(*) from back where title=? and link=? and type='external'", "example.com", doc_name) != 1 {
		t.Fatalf("external redirect backlink not persisted for %s", doc_name)
	}
}

// Test_Namumark_external_and_internal_counts verifies that a document with both
// internal and external links has both backlinks collected, and link_count
// reflects only the internal link.
func Test_Namumark_external_and_internal_counts(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('RealTarget','target content')"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	doc_name := "MixedDoc"
	content := "intro\n[[RealTarget]]\n[[https://example.com/Other]]\n"
	if _, err := db.Exec("insert into data (title, data) values (?, ?)", doc_name, content); err != nil {
		t.Fatalf("seed: %v", err)
	}

	markup.Render_namumark_backlink(db, doc_name, content)

	if Count_rows(db, t, "select count(*) from back where title=? and link=? and type=''", "RealTarget", doc_name) != 1 {
		t.Fatalf("internal backlink to RealTarget not persisted")
	}
	if Count_rows(db, t, "select count(*) from back where title=? and link=? and type='external'", "example.com", doc_name) != 1 {
		t.Fatalf("external backlink to example.com not persisted")
	}

	var lc int
	if err := db.QueryRow("select set_data from data_set where doc_name=? and set_name='link_count'", doc_name).Scan(&lc); err != nil {
		t.Fatalf("link_count query failed: %v", err)
	}
	if lc != 1 {
		t.Fatalf("link_count should be 1 (only the internal link), got %d", lc)
	}
}

// Test_Namumark_middle_conditional_block verifies that a conditional middle
// block renders its body only when the parameter matches.
func Test_Namumark_middle_conditional_block(t *testing.T) {
	for _, test_case := range []struct {
		name      string
		input     string
		parameter map[string]any
		want      string
	}{
		{name: "match", input: "{{{#!if name == \"alice\"\nvisible}}}", parameter: map[string]any{"name": "alice"}, want: "visible"},
		{name: "mismatch", input: "{{{#!if name == \"alice\"\nvisible}}}", parameter: map[string]any{"name": "bob"}, want: ""},
		{name: "unset", input: "{{{#!if name == \"alice\"\nvisible}}}", want: ""},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			got := markup.Get_render_direct(nil, "MiddleTest", test_case.input, "namumark", "middle", "view", test_case.parameter)["data"]
			want := `<div class="opennamu_render_complete">` + test_case.want + `</div>`
			if got != want {
				t.Fatalf("rendered data = %q, want %q", got, want)
			}
		})
	}
}

// Test_Namumark_middle_size_and_color_share_rendering_contract verifies that
// size and colour middle literals render as spans and that a collect-only
// render still walks their body for links.
func Test_Namumark_middle_size_and_color_share_rendering_contract(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name    string
		input   string
		want    string
		collect string
	}{
		{name: "size", input: "{{{+2 text}}}", want: `<span style="font-size:140%">text</span>`},
		{name: "color", input: "{{{#f00 text}}}", want: `<span style="color:#f00">text</span>`},
		{name: "size with link", input: "{{{+2 [[Target]]}}}", want: `<span style="font-size:140%"><a class="opennamu_not_exist_link " title="Target" href="/w/Target">Target</a></span>`, collect: "Target"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			got := markup.Get_render_direct(db, "MiddleStyleTest", test_case.input, "namumark", "middle", "view")["data"]
			want := `<div class="opennamu_render_complete">` + test_case.want + `</div>`
			if got != want {
				t.Fatalf("rendered middle = %q, want %q", got, want)
			}

			markup.Render_namumark_backlink(db, "MiddleStyleTest", test_case.input)
			if test_case.collect != "" {
				if Count_rows(db, t, "select count(*) from back where link=? and title=? and type=''", "MiddleStyleTest", test_case.collect) != 1 {
					t.Fatalf("link inside a middle literal was not collected")
				}
			}
		})
	}
}

// Test_namumark_middle_differential_corpus covers nested and malformed middle
// literals through the public renderer.
func Test_namumark_middle_differential_corpus(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		parameter map[string]any
		want      string
	}{
		{name: "empty input", input: "", want: ""},
		{name: "nested unknown literal", input: "{{{outer {{{inner}}} tail}}}", want: "outer {{{inner}}} tail"},
		{name: "nested style blocks", input: "{{{+2 outer {{{#f00 inner}}} tail}}}", want: `<span style="font-size:140%">outer <span style="color:#f00">inner</span> tail</span>`},
		{name: "conditional", input: "{{{#!if name == \"alice\"\nvisible}}}", parameter: map[string]any{"name": "alice"}, want: "visible"},
		{name: "nested conditional", input: "{{{#!if name == \"alice\"\n{{{#f00 visible}}}\n}}}", parameter: map[string]any{"name": "alice"}, want: `<span style="color:#f00">visible</span><br>`},
		{name: "HTML entity", input: "{{{#!html\n<b>A &amp; B</b>}}}", want: "<b>A &amp; B</b>"},
		{name: "HTML with nested literal", input: "{{{#!html\n<b>{{{+2 bold}}}</b>\n}}}", want: "<b>{{{+2 bold}}}</b>"},
		{name: "HTML with multiple nested literals", input: "{{{#!html\n<b>{{{+2 bold}}}</b> and {{{#f00 red}}}\n}}}", want: "<b>{{{+2 bold}}}</b> and {{{#f00 red}}}"},
		{name: "HTML nested child with deep braces", input: "{{{#!html\n<div>{{{#f00 outer {{{+2 inner}}} tail}}}</div>\n}}}", want: "<div>{{{#f00 outer {{{+2 inner}}} tail}}}</div>"},
		{name: "six brace legacy block", input: "{{{{{{#!html\n<b>legacy</b>\n}}}}}}", want: "{{{#!html\n&lt;b&gt;legacy&lt;/b&gt;\n}}}"},
		{name: "incomplete triple token", input: "before {{{#!if\nname==alice\nunfinished", want: "before {{{#!if<br>name==alice<br>unfinished"},
		{name: "incomplete six brace token", input: "before {{{{{{#!html\nunfinished", want: "before {{{{{{#!html<br>unfinished"},
		{name: "repeated middle tokens", input: "{{{+1 x}}} {{{+1 y}}} {{{#0f0 z}}}", want: `<span style="font-size:120%">x</span> <span style="font-size:120%">y</span> <span style="color:#0f0">z</span>`},
		{name: "deep nesting", input: strings.Repeat("{{{", 8) + "deep" + strings.Repeat("}}}", 8), want: strings.Repeat("{", 21) + "deep" + strings.Repeat("}", 21)},
		{name: "mixed nested syntax", input: "{{{+1 outer {{{#!if name == \"alice\"\ninner}}} tail}}}", parameter: map[string]any{"name": "alice"}, want: `<span style="font-size:120%">outer inner tail</span>`},
	}
	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			input := strings.ReplaceAll(test_case.input, `\n`, "\n")
			want := strings.ReplaceAll(test_case.want, `\n`, "\n")
			got := markup.Get_render_direct(nil, "MiddleCorpus", input, "namumark", "middle", "view", test_case.parameter)["data"]
			if got != `<div class="opennamu_render_complete">`+want+`</div>` {
				t.Fatalf("rendered middle = %q, want %q", got, want)
			}
		})
	}
}

func Test_Namumark_table_parameter_prefix_rendering(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "raw parameters and cell styles",
			input: "||<bgcolor=#123456><color=white>Head||\n||<width=120><keepall>Value||",
			want:  `<div class="table_safe" style=""><table class="" style=""><tr style=""><td colspan="1" rowspan="" style="background:#123456;color:white;text-align: left;">Head</td></tr><tr style=""><td colspan="1" rowspan="" style="width:120px;word-break:keep-all !important;text-align: left;">Value</td></tr></table></div>`,
		},
		{
			name:  "escaped parameters remain escaped",
			input: "||&lt;bgcolor=#123456&gt;&lt;color=white&gt;Head||\n||&lt;width=120&gt;&lt;keepall&gt;Value||",
			want:  `<div class="table_safe" style=""><table class="" style=""><tr style=""><td colspan="1" rowspan="" style="text-align: left;">&amp;lt;bgcolor=#123456&amp;gt;&amp;lt;color=white&amp;gt;Head</td></tr><tr style=""><td colspan="1" rowspan="" style="text-align: left;">&amp;lt;width=120&amp;gt;&amp;lt;keepall&amp;gt;Value</td></tr></table></div>`,
		},
		{
			name:  "unknown and incomplete parameters",
			input: "||<color=red>&lt;width=50&gt;Mixed||\n||<bogus>literal||\n||<span>safe tag||\n||<width=80>Valid||<width=20 Broken||",
			want:  `<div class="table_safe" style=""><table class="" style=""><tr style=""><td colspan="1" rowspan="" style="color:red;text-align: left;">&amp;lt;width=50&amp;gt;Mixed</td></tr><tr style=""><td colspan="1" rowspan="" style="background:bogus;text-align: left;">literal</td></tr><tr style=""><td colspan="1" rowspan="" style="text-align: left;">&lt;span&gt;safe tag</td></tr><tr style=""><td colspan="1" rowspan="" style="width:80px;text-align: left;">Valid</td><td colspan="1" rowspan="" style="text-align: left;">&lt;width=20 Broken</td></tr></table></div>`,
		},
		{
			name:  "colspan rowspan and row styles",
			input: "||<-2><rowbgcolor=#eeeeee><bgcolor=blue>Span||<^|2><color=red>Top||\n||Next||",
			want:  `<div class="table_safe" style=""><table class="" style=""><tr style="background:#eeeeee;"><td colspan="2" rowspan="" style="background:blue;text-align: left;">Span</td><td colspan="1" rowspan="2" style="vertical-align:top;color:red;text-align: left;">Top</td></tr><tr style=""><td colspan="1" rowspan="" style="text-align: left;">Next</td></tr></table></div>`,
		},
	}

	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			result := namumark.Render_namumark(nil, "TableTest", test_case.input, "view", nil, 0, false)
			got, ok := result["data"].(string)
			if !ok || got != test_case.want {
				t.Fatalf("rendered table = %q (type %T), want %q", result["data"], result["data"], test_case.want)
			}
		})
	}
}

// Test_namumark_include_backlink_scope verifies that an included document is
// recorded as an include backlink for the including page and that the included
// document's own external links do not leak into the parent page.
func Test_namumark_include_backlink_scope(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('Child', '[[Internal]] [[https://child.example.com/e]]')"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	parent := "Parent\n[include(Child)]"
	if _, err := db.Exec("insert into data (title, data) values (?, ?)", "Parent", parent); err != nil {
		t.Fatalf("seed: %v", err)
	}

	markup.Render_namumark_backlink(db, "Parent", parent)

	if Count_rows(db, t, "select count(*) from back where link=? and title=? and type='include'", "Parent", "Child") != 1 {
		t.Fatalf("include target was not recorded for the parent")
	}
	if Count_rows(db, t, "select count(*) from back where link=? and title=?", "Parent", "child.example.com") != 0 {
		t.Fatalf("included document's external link leaked into the parent")
	}
}
