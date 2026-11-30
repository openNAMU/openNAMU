package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_monimark_conversion locks the MoniMark -> NamuMark rewrites. The expected
// strings were checked against a locally running MoniWiki 1.1.x (php -S) with the
// same snippets.
func Test_monimark_conversion(t *testing.T) {
	type conv_case struct {
		name string
		in   string
		want []string
		deny []string
	}

	cases := []conv_case{
		{
			name: "single newline joins a paragraph",
			in:   "위\n아래",
			want: []string{"위 아래"},
			deny: []string{"<br>"},
		},
		{
			name: "blank line keeps the break",
			in:   "위\n\n아래",
			want: []string{"위", "", "아래"},
		},
		{
			name: "backtick code becomes a code span",
			in:   "코드 `x = 1` 끝",
			want: []string{"{{{x = 1}}}"},
		},
		{
			name: "single caret superscript",
			in:   "^^위^^ 와 ^짧은^",
			want: []string{"^^위^^ 와 ^^짧은^^"},
		},
		{
			name: "external link with label",
			in:   "[http://example.com 라벨]",
			want: []string{"[[http://example.com|라벨]]"},
		},
		{
			name: "external link without label",
			in:   "[http://example.com]",
			want: []string{"[[http://example.com]]"},
		},
		{
			name: "bare url becomes a link",
			in:   "참고 http://example.com/x 끝",
			want: []string{"[[http://example.com/x]]"},
		},
		{
			name: "quoted label",
			in:   `[["FrontPage" 라벨]]`,
			want: []string{"[[FrontPage|라벨]]"},
		},
		{
			name: "anchor",
			in:   "[#top]",
			want: []string{"[anchor(top)]"},
		},
		{
			name: "include macro",
			in:   "[[Include(틀:상자)]]",
			want: []string{"[include(틀:상자)]"},
		},
		{
			name: "angle include macro",
			in:   "<<Include(틀:상자)>>",
			want: []string{"[include(틀:상자)]"},
		},
		{
			name: "footnote macro",
			in:   "[[FootNote(각주 내용)]]",
			want: []string{"[* 각주 내용]"},
		},
		{
			name: "toc macro",
			in:   "[[TableOfContents]]",
			want: []string{"[tableofcontents]"},
		},
		{
			name: "unknown macro stays a page link",
			in:   "[[NoSuchMacro(x)]]",
			want: []string{"[[NoSuchMacro(x)]]"},
		},
		{
			name: "letter list becomes an ordered list",
			in:   " a. 하나\n b. 둘",
			want: []string{" 1. 하나", " 1. 둘"},
		},
		{
			name: "column zero list marker stays text",
			in:   "* 하나\n1. 둘",
			want: []string{`\* 하나`, `\1. 둘`},
		},
		{
			name: "list start value",
			in:   " 1.#3 하나\n 1. 둘",
			want: []string{" 1.#3 하나", " 1. 둘"},
		},
		{
			name: "bang escapes markup",
			in:   "![[FrontPage]]",
			want: []string{`\[[FrontPage]]`},
		},
		{
			name: "bang cancels camelcase",
			in:   "!FrontPage",
			want: []string{"FrontPage"},
			deny: []string{"!FrontPage"},
		},
		{
			name: "five quotes become bold italic",
			in:   "'''''둘다'''''",
			want: []string{"''' ''둘다'' '''"},
		},
		{
			name: "line continuation joins with a space",
			in:   "첫 줄&\n이어짐",
			want: []string{"첫 줄 이어짐"},
		},
		{
			name: "clear break directive",
			in:   "위\n====\n아래",
			want: []string{`{{{#!html <br clear="all">}}}`},
		},
		{
			name: "table header and colspan",
			in:   "|||| a ||<!> b ||",
			want: []string{"||<-2> a || b ||"},
		},
		{
			name: "table caption moves onto the row",
			in:   "| 캡션 |\n|| a || b ||",
			want: []string{"| 캡션 |", "|| a || b ||"},
			deny: []string{"\n| 캡션 |\n"},
		},
		{
			name: "monimarkup block becomes a wiki block",
			in:   "{{{#!monimarkup .quote\n인용 상자\n}}}",
			want: []string{`{{{#!wiki class="quote"`, "인용 상자"},
		},
		{
			name: "unknown processor becomes plain syntax",
			in:   "{{{#!geshi c\nint x;\n}}}",
			want: []string{"{{{#!syntax text", "int x;"},
		},
		{
			name: "html block passes through",
			in:   "{{{#!html\n<b>x</b>\n}}}",
			want: []string{"{{{#!html", "<b>x</b>"},
		},
		{
			name: "code body is never rewritten",
			in:   "{{{#!html\n[[Include(x)]] `y` ^z^\n}}}",
			want: []string{"[[Include(x)]] `y` ^z^"},
		},
		{
			name: "quote marker keeps depth",
			in:   "> 인용\n>> 깊은 인용",
			want: []string{"> 인용", ">> 깊은 인용"},
		},
		{
			name: "quote class is dropped",
			in:   ">.quote 인용",
			want: []string{"> 인용"},
			deny: []string{".quote"},
		},
		{
			name: "comment stays",
			in:   "위\n## 주석\n아래",
			want: []string{"## 주석"},
		},
	}

	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			got := markup.Monimark(test_case.in)
			for _, want := range test_case.want {
				if !strings.Contains(got, want) {
					t.Fatalf("%q -> %q, want %q", test_case.in, got, want)
				}
			}
			for _, deny := range test_case.deny {
				if strings.Contains(got, deny) {
					t.Fatalf("%q -> %q, must not contain %q", test_case.in, got, deny)
				}
			}
		})
	}
}

// Test_monimark_render locks the renderer wiring: a document stored as monimark
// is rendered through the NamuMark renderer after conversion.
func Test_monimark_render(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	source := "= 제목 =\n'''굵게''' 그리고 `코드` 와 ^위^\n\n * 하나\n * 둘\n"
	rendered := markup.Get_render_direct_with_requester(db, "MoniDoc", source, "monimark", "test", "view", map[string]any{}, "1.2.3.4")["data"]

	for _, want := range []string{"<b>굵게</b>", "<code>코드</code>", "<sup>위</sup>", "<li"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("monimark render missing %q: %s", want, rendered)
		}
	}
	for _, deny := range []string{"`코드`", "^위^", "* 하나"} {
		if strings.Contains(rendered, deny) {
			t.Fatalf("monimark render leaked %q: %s", deny, rendered)
		}
	}

	// The same text stored as namumark keeps its own behaviour.
	plain := markup.Get_render_direct_with_requester(db, "NamuDoc", "`코드`", "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	if !strings.Contains(plain, "`코드`") {
		t.Fatalf("namumark behaviour changed: %s", plain)
	}
}
