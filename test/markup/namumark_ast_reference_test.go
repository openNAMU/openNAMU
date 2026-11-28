package test

import (
	"strings"
	"testing"

	"opennamu/route/tool/markup"
)

// Test_namumark_ast_reference_behaviours locks the behaviours that the
// reference suite and the three independent audits asked to be verified:
// table captions, lists inside quotes, the documented #!if expression
// language, <rowif>, macro argument precedence, category #blur, cell alignment
// by surrounding spaces, and case-insensitive macro names.
func Test_namumark_ast_reference_behaviours(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		parameter map[string]any
		want      []string
		notWant   []string
	}{
		{
			name:    "unknown macro stays literal",
			input:   "[b(x)] [foo(bar)] [checkbox(a,b)]",
			want:    []string{"[b(x)]", "[foo(bar)]", "[checkbox(a,b)]"},
			notWant: []string{"<b>x</b>", "<b>bar</b>"},
		},
		{
			name:  "macro inside bold still expands",
			input: "'''[pagecount(invalid)]'''",
			want:  []string{"<b>0</b>"},
		},
		{
			name:  "macro inside list item still expands",
			input: " * '''[pagecount(invalid)]''' - x",
			want:  []string{"<b>0</b>"},
		},
		{
			name:  "macro inside table cell still expands",
			input: "|| [pagecount(invalid)] || b ||",
			want:  []string{">0</td>"},
		},
		{
			name:  "macro inside link label still expands",
			input: "[[문서|[pagecount(invalid)]]]",
			want:  []string{">0</a>"},
		},
		{
			name:  "macro inside footnote body still expands",
			input: "본문[* [pagecount(invalid)]]",
			want:  []string{"<sup>", "0"},
		},
		{
			name:    "escaped multiline character stays valid",
			input:   `\가 \😀`,
			want:    []string{"가", "😀"},
			notWant: []string{"&#xFFFD;"},
		},
		{
			name:  "bold inside italic keeps nesting",
			input: "''a'''b'''c''",
			want:  []string{"<i>a<b>b</b>c</i>"},
		},
		{
			name:  "heading keeps literal commas and brackets",
			input: "== a, b [c] ==\n본문",
			want:  []string{`id="a, b [c]"`, "a, b [c] <a href="},
		},
		{
			name:  "table border colour resolves the dark channel",
			input: "||<tablebordercolor=#00a495,#111111> a ||",
			want:  []string{"border:2px solid #00a495;"},
		},
		{
			name:    "table border colour is not left as a pair",
			input:   "||<tablebordercolor=#00a495,#111111> a ||",
			want:    []string{"border:2px solid #00a495;"},
			notWant: []string{"#00a495,#111111"},
		},
		{
			name:  "category blur survives the inline link path",
			input: "본문\n[[분류:위키#blur]]",
			want:  []string{"opennamu_category_blur"},
		},
		{
			name:    "heading inside a quote stays literal",
			input:   "> == 제목 ==",
			want:    []string{"== 제목 =="},
			notWant: []string{`<h2 id="제목">`},
		},
		{
			name:  "macro names are case insensitive",
			input: "[MATH(x)] [PageCount(invalid)]",
			want:  []string{`data-math="x"`, "x</code> 0"},
		},
		{
			name:  "table options apply from any row",
			input: "||<nopad> a ||\n||<tablebordercolor=black><tablebgcolor=white> b ||",
			want:  []string{"border:2px solid black;", "background:white;"},
		},
		{
			name:  "category gap between links stays visible",
			input: "[[분류:a]] [[분류:b]]\n본문",
			want:  []string{"opennamu_category"},
		},
		{
			name:    "empty emphasis delimiters stay literal",
			input:   "''''''링크",
			want:    []string{"&#x27;&#x27;&#x27;&#x27;&#x27;&#x27;링크"},
			notWant: []string{"<b></b>"},
		},
		{
			name:  "multiline colour middle styles the body",
			input: "{{{#red\nA\n\nB}}}",
			want:  []string{`<span style="color:red">A<br><br>B</span>`},
		},
		{
			name:  "redirect first line becomes go link",
			input: "#redirect 다른 문서\n본문",
			want:  []string{`href="/w_from/`, `(GO)</a>`, "본문"},
		},
		{
			name:    "text before redirect keeps it literal",
			input:   "본문\n#redirect 다른 문서",
			want:    []string{"#redirect 다른 문서"},
			notWant: []string{"(GO)"},
		},
		{
			name:    "comment line before redirect keeps it literal",
			input:   "## 주석\n#redirect 다른 문서",
			want:    []string{"#redirect 다른 문서"},
			notWant: []string{"(GO)"},
		},
		{
			name:  "table caption",
			input: "|표 제목| || A || B ||",
			want:  []string{"<caption>표 제목</caption>", ">A</td>", ">B</td>"},
		},
		{
			name:  "list inside quote",
			input: "> * 인용 안 목록\n>  * 내부 목록",
			want:  []string{"<blockquote>", "<ul>", "인용 안 목록", "내부 목록"},
		},
		{
			name:  "if truthy literal",
			input: "{{{#!if true\n보임}}}",
			want:  []string{"보임"},
		},
		{
			name:  "if assignment and comparison",
			input: "{{{#!if x = 2; x > 1\n보임}}}",
			want:  []string{"보임"},
		},
		{
			name:  "if bitwise assignment",
			input: "{{{#!if a = 2; b = a << 1; b == 4\n보임}}}",
			want:  []string{"보임"},
		},
		{
			name: "if string literal comparison",
			input: `{{{#!if name == "alice"
보임}}}`,
			parameter: map[string]any{"name": "alice"},
			want:      []string{"보임"},
		},
		{
			name:    "if false hides body",
			input:   "{{{#!if 1 == 2\n숨김}}}",
			notWant: []string{"숨김"},
		},
		{
			name:  "hex literal comparison",
			input: "{{{#!if 0xAC00 == 44032\n보임}}}",
			want:  []string{"보임"},
		},
		{
			name: "string indexing utf16",
			input: `{{{#!if "ab"[0] == "a"
보임}}}`,
			want: []string{"보임"},
		},
		{
			name: "include parameter is a string needing numeric cast",
			input: `{{{#!if (num * 1) > 3
보임}}}`,
			parameter: map[string]any{"num": "5"},
			want:      []string{"보임"},
		},
		{
			name: "utf16 string length",
			input: `{{{#!if "🍈".length == 2
보임}}}`,
			want: []string{"보임"},
		},
		{
			name:  "rowif keeps matching row",
			input: "{{{#!if b = 5; b < 9\n||<rowif=b < 9> 살림 || ok ||}}}",
			want:  []string{"살림", "ok"},
		},
		{
			name:    "rowif drops failing row",
			input:   "{{{#!if b = 5; b < 9\n||<rowif=b < 1> 숨김 || no ||\n|| 남음 || yes ||}}}",
			notWant: []string{"숨김", "no"},
			want:    []string{"남음", "yes"},
		},
		{
			name:    "macro argument wins over cell delimiter",
			input:   "|| [include(||)] ||",
			want:    []string{"<table", "(||)"},
			notWant: []string{">(", ")</a>"},
		},
		{
			name:    "category blur is a display option",
			input:   "[[분류:테스트분류#blur]]",
			want:    []string{"opennamu_category_blur", `title="테스트분류"`},
			notWant: []string{`title="테스트분류#blur"`},
		},
		{
			name:  "cell alignment from surrounding spaces",
			input: "|| A ||\n||A ||\n|| A||",
			want:  []string{"text-align: center;", "text-align: left;", "text-align: right;"},
		},
		{
			name:  "macro names are case insensitive",
			input: "x[BR]y",
			want:  []string{"x<br>y"},
		},
		{
			name:  "column colour applies from its own row down",
			input: "|| x || y ||\n||<colbgcolor=#abc> a || b ||",
			want:  []string{`>x</td>`, `>a</td>`, `background:#abc`},
			// The first row must not inherit the colour declared in the second.
			notWant: []string{`background:#abc;text-align: left;">x`},
		},
		{
			name:  "rowspan cell keeps its span",
			input: "||<^|2> a || b ||\n|| c ||",
			want:  []string{`rowspan="2"`},
		},
		{
			name:  "empty cell still renders",
			input: "|| a || ||",
			want:  []string{"</td>", "<td "},
		},
		{
			name:  "wiki class attribute",
			input: "{{{#!wiki class=\"foo\" style=\"color:red\"\ncontent}}}",
			want:  []string{`<div class="foo" style="color:red">content</div>`},
		},
		{
			name:  "wiki tag attribute",
			input: "{{{#!wiki tag=\"span\" style=\"color:red\"\ncontent}}}",
			want:  []string{`<span style="color:red">content</span>`},
		},
		{
			name:    "wiki tag allowlist rejects script",
			input:   "{{{#!wiki tag=\"script\" style=\"color:red\"\ncontent}}}",
			want:    []string{`<div style="color:red">content</div>`},
			notWant: []string{"<script"},
		},
		{
			name:  "legacy math tag",
			input: "<math>x^2</math>",
			want:  []string{`<code class="opennamu_math" data-math="x^2">x^2</code>`},
		},
		{
			name:  "math macro",
			input: "[math(x^2)]",
			want:  []string{`<code class="opennamu_math" data-math="x^2">x^2</code>`},
		},
		{
			name:  "latex shebang renders display math",
			input: "{{{#!latex\n\\frac{1}{2}\n}}}",
			want:  []string{"opennamu_math katex-display", `data-math="\displaystyle \frac{1}{2}"`},
		},
		{
			name:    "unknown macro stays literal",
			input:   "x[UNKNOWN]y",
			want:    []string{"x[UNKNOWN]y"},
			notWant: []string{"<br>"},
		},
	}

	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			html := markup.Get_render_direct(nil, "RefDoc", test_case.input, "namumark", "ref", "view", test_case.parameter)["data"]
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

// Test_namumark_ast_reference_no_panic feeds delimiter runs and malformed input
// to the renderer; the parser must never panic or loop forever.
func Test_namumark_ast_reference_no_panic(t *testing.T) {
	inputs := []string{
		"", "{{{", "}}}", "||", "|", "[", "]", "[[", "]]",
		strings.Repeat("{", 40), strings.Repeat("}", 40),
		strings.Repeat("|", 40), "{{{" + strings.Repeat("}", 40),
		"||" + strings.Repeat("[", 30), "[include(", "[include()]",
		"[[[[[[[[", "* * * *", ">", "> > >", "#redirect",
		"{{{#!if", "{{{#!if \n", "{{{#!wiki", "{{{#!html",
	}
	for index, input := range inputs {
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Fatalf("input %d (%q) panicked: %v", index, input, recovered)
				}
			}()
			_ = markup.Get_render_direct(nil, "RefDoc", input, "namumark", "ref", "view")["data"]
		}()
	}
}
