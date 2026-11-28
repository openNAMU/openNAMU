package test

import (
	"strings"
	"testing"

	"opennamu/route/tool/markup/macro"
)

func Test_markdown_macromark_source_escaping_and_attributes(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "image attributes and escaped delimiters",
			input: `![alt, (x)](https://example.test/a_(b).png)`,
			want:  `[p([img(alt\, \(x\),src=https://example.test/a_\(b\).png)])]`,
		},
		{
			name:  "external link attributes and escaped delimiters",
			input: `[label, (x)](https://example.test/a_(b).html)`,
			want:  `[p([ex(label\, \(x\),target=https://example.test/a_\(b\).html)])]`,
		},
		{
			name:  "image title attribute",
			input: `![alt](https://example.test/image.png "tooltip, text")`,
			want:  `[p([img(alt,src=https://example.test/image.png,title=tooltip\, text)])]`,
		},
		{
			name:  "link title attribute",
			input: `[label](https://example.test/page "tooltip, text")`,
			want:  `[p([ex(label,target=https://example.test/page,title=tooltip\, text)])]`,
		},
		{
			name:  "nested parentheses in external link destination",
			input: `[label](https://example.test/a_(b_(c)))`,
			want:  `[p([ex(label,target=https://example.test/a_\(b_\(c\)\))])]`,
		},
		{
			name:  "nested parentheses in image destination",
			input: `![alt](https://example.test/a_(b_(c)).png)`,
			want:  `[p([img(alt,src=https://example.test/a_\(b_\(c\)\).png)])]`,
		},
		{
			name:  "escaped parentheses in internal destination",
			input: `[label](Page_\(one\))`,
			want:  `[p([a(label,target=Page_\(one\))])]`,
		},
		{
			name:  "nested destination and title parentheses",
			input: `[label](https://example.test/a_(b_(c)) "a (title)")`,
			want:  `[p([ex(label,target=https://example.test/a_\(b_\(c\)\),title=a \(title\))])]`,
		},
		{
			name:  "inline code macro",
			input: "`f(a, b)`",
			want:  `[p([code(f\(a\, b\))])]`,
		},
		{
			name:  "escaped backticks remain literal",
			input: "\\`literal\\`",
			want:  "[p(`literal`)]",
		},
		{
			name:  "fenced code macro",
			input: "```go\nfmt.Println(x, y)\n```",
			want:  "[code(fmt.Println\\(x\\, y\\)\n,lang=go,block=true)]",
		},
		{
			name:  "closing fence may be longer than opener",
			input: "```\n**not bold**\n````",
			want:  "[code(**not bold**\n,lang=text,block=true)]",
		},
		{
			name:  "fenced code in blockquote",
			input: "> ```\n> **not bold**\n> ````",
			want:  "[q([code(**not bold**\n,lang=text,block=true)])]",
		},
		{
			name:  "fenced code in list item",
			input: "- ```\n  **not bold**\n  ````",
			want:  "[ul([li([code(**not bold**\n,lang=text,block=true)])])]",
		},
		{
			name:  "four space indented code",
			input: "    **not bold**",
			want:  "[code(**not bold**\n,lang=text,block=true)]",
		},
		{
			name:  "multiline inline code protects emphasis",
			input: "before `code\n**not bold**` after",
			want:  "[p(before [code(code **not bold**)] after)]",
		},
		{
			name:  "ordered list preserves start number",
			input: "3. first\n4. second",
			want:  `[ol([li(first)][li(second)],start=3)]`,
		},
		{
			name:  "ordered list preserves zero start",
			input: "0. zero",
			want:  `[ol([li(zero)],start=0)]`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			if got := macro.Markdown_to_macromark_source(test_case.input); got != test_case.want {
				t.Fatalf("Markdown_to_macromark_source(%q) = %q, want %q", test_case.input, got, test_case.want)
			}
		})
	}
}

func Test_markdown_ast_preserves_direct_macromark_calls_as_opaque_nodes(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "direct call body is not parsed as Markdown",
			input: "[b(**not Markdown**)]",
			want:  "[p([b(**not Markdown**)])]",
		},
		{
			name:  "direct call inside Markdown emphasis",
			input: "**before [i(raw)] after**",
			want:  "[p([b(before [i(raw)] after)])]",
		},
		{
			name:  "multiline direct call",
			input: "[b(first\nsecond)]",
			want:  "[p([b(first\nsecond)])]",
		},
		{
			name:  "multiline direct call in blockquote",
			input: "> [b(first\n> second)]",
			want:  "[q([p([b(first\nsecond)])])]",
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			if got := macro.Markdown_to_macromark_source(test_case.input); got != test_case.want {
				t.Fatalf("Markdown_to_macromark_source(%q) = %q, want %q", test_case.input, got, test_case.want)
			}
		})
	}

	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "direct call remains MacroMark", input: "[b(**not Markdown**)]", want: "<b>**not Markdown**</b>"},
		{name: "code span keeps MacroMark-looking text literal", input: "`[b(not macro)]`", want: "<code>[b(not macro)]</code>"},
		{name: "escaped call opener remains literal", input: "\\[b(literal)]", want: "[b(literal)]"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			got := macro.Markdown(nil, map[string]string{"data": test_case.input})["data"].(string)
			if !strings.Contains(got, test_case.want) {
				t.Fatalf("Markdown HTML = %q, want to contain %q", got, test_case.want)
			}
		})
	}
}

func Test_markdown_multiline_emphasis_within_paragraph(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "strong", input: "**Trusted\nproxies**", want: "[p([b(Trusted proxies)])]"},
		{name: "underscore strong", input: "__Trusted\nproxies__", want: "[p([b(Trusted proxies)])]"},
		{name: "triple asterisk emphasis", input: "***Trusted\nproxies***", want: "[p([b([i(Trusted proxies)])])]"},
		{name: "asterisk emphasis", input: "*Trusted\nproxies*", want: "[p([i(Trusted proxies)])]"},
		{name: "underscore emphasis", input: "_Trusted\nproxies_", want: "[p([i(Trusted proxies)])]"},
		{name: "strikethrough", input: "~~Trusted\nproxies~~", want: "[p([s(Trusted proxies)])]"},
		{name: "multiline list item", input: "- **Trusted\n  proxies**", want: "[ul([li([b(Trusted proxies)])])]"},
		{name: "multiline blockquote", input: "> **Trusted\n> proxies**", want: "[q([p([b(Trusted proxies)])])]"},
		{name: "inline code inside multiline emphasis", input: "**Trusted\n`code`**", want: "[p([b(Trusted [code(code)])])]"},
		{name: "heading emphasis", input: "# **Trusted**", want: "[h1([b(Trusted)])]"},
		{name: "setext heading emphasis", input: "**Trusted**\n---", want: "[h2([b(Trusted)])]"},
		{name: "heading inside list", input: "- # heading", want: "[ul([li([h1(heading)])])]"},
		{name: "heading inside blockquote", input: "> # heading", want: "[q([h1(heading)])]"},
		{name: "setext heading inside blockquote", input: "> heading\n> ---", want: "[q([h2(heading)])]"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			if got := macro.Markdown_to_macromark_source(test_case.input); got != test_case.want {
				t.Fatalf("Markdown_to_macromark_source(%q) = %q, want %q", test_case.input, got, test_case.want)
			}
		})
	}

	rendered := macro.Markdown(nil, map[string]string{"data": "**Trusted\nproxies**"})["data"].(string)
	if !strings.Contains(rendered, "<b>Trusted proxies</b>") {
		t.Fatalf("multiline emphasis did not render across a soft line break: %q", rendered)
	}
	triple_rendered := macro.Markdown(nil, map[string]string{"data": "***Trusted\nproxies***"})["data"].(string)
	if !strings.Contains(triple_rendered, "<b><i>Trusted proxies</i></b>") {
		t.Fatalf("triple asterisk emphasis did not render as bold and italic: %q", triple_rendered)
	}

	link_source := macro.Markdown_to_macromark_source("[**bold**](https://example.test)")
	if !strings.Contains(link_source, "[p([ex([b(bold)],target=https://example.test)])]") {
		t.Fatalf("emphasis inside a link label was lost: %q", link_source)
	}
	table_source := macro.Markdown_to_macromark_source("| **bold** | header |\n|---|---|\n| *italic* | row |")
	if !strings.Contains(table_source, "[th([b(bold)])]") || !strings.Contains(table_source, "[td([i(italic)])]") {
		t.Fatalf("emphasis inside table cells was lost: %q", table_source)
	}
}

func Test_markdown_gfm_single_column_table(t *testing.T) {
	input := "| Header |\n| --- |\n| Cell |"
	source := macro.Markdown_to_macromark_source(input)
	if !strings.Contains(source, "[table([tr([th(Header)])][tr([td(Cell)])])]") {
		t.Fatalf("single-column table was not converted: %q", source)
	}

	rendered := macro.Markdown(nil, map[string]string{"data": input})["data"].(string)
	if !strings.Contains(rendered, `<div class="table_safe" style=""><table class="" style=""><tr style=""><th colspan="1" rowspan="" style="text-align: left;">Header</th></tr>`) || !strings.Contains(rendered, `<td colspan="1" rowspan="" style="text-align: left;">Cell</td>`) {
		t.Fatalf("single-column table did not render: %q", rendered)
	}
}

func Test_markdown_additional_extensions_convert_to_macromark(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "bare URL becomes an external link",
			input: "https://example.test/path",
			want:  "[p([ex(https://example.test/path,target=https://example.test/path)])]",
		},
		{
			name:  "www URL gets an HTTP destination",
			input: "www.example.test/path",
			want:  "[p([ex(www.example.test/path,target=http://www.example.test/path)])]",
		},
		{
			name:  "superscript subscript and highlight",
			input: "x^2^ and H~2~O and ==marked==",
			want:  "[p(x[sup(2)] and H[sub(2)]O and [mark(marked)])]",
		},
		{
			name:  "single tilde does not replace strikethrough",
			input: "~~removed~~ and H~2~O",
			want:  "[p([s(removed)] and H[sub(2)]O)]",
		},
		{
			name:  "inline math becomes MacroMark math",
			input: "Area is $x^2$.",
			want:  "[p(Area is [math(x^2)].)]",
		},
		{
			name:  "inline code protects additional syntax",
			input: "`x^2^ and $y$`",
			want:  "[p([code(x^2^ and $y$)])]",
		},
		{
			name:  "display math block becomes a MacroMark math call",
			input: "$$\nx^2 + y^2 = z^2\n$$",
			want:  "[math(x^2 + y^2 = z^2,display=true)]",
		},
		{
			name:  "one-line display math block becomes a MacroMark math call",
			input: "$$x^2$$",
			want:  "[math(x^2,display=true)]",
		},
		{
			name:  "display math inside a blockquote",
			input: "> $$\n> x^2\n> $$",
			want:  "[q([math(x^2,display=true)])]",
		},
		{
			name:  "display math inside a list item",
			input: "- $$\n  x^2\n  $$",
			want:  "[ul([li([math(x^2,display=true)])])]",
		},
		{
			name:  "display delimiters inside a paragraph remain literal",
			input: "Before $$x^2$$ after",
			want:  "[p(Before $$x^2$$ after)]",
		},
		{
			name:  "definition list structure",
			input: "Term\n: definition",
			want:  "[dl([dt(Term)][dd(definition)])]",
		},
		{
			name:  "inline HTML comments are removed",
			input: "before<!-- hidden -->after",
			want:  "[p(beforeafter)]",
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			if got := macro.Markdown_to_macromark_source(test_case.input); got != test_case.want {
				t.Fatalf("Markdown_to_macromark_source(%q) = %q, want %q", test_case.input, got, test_case.want)
			}
		})
	}

	for _, alert_name := range []string{"NOTE", "TIP", "IMPORTANT", "WARNING", "CAUTION"} {
		t.Run("GitHub alert "+alert_name, func(t *testing.T) {
			input := "> [!" + alert_name + "]\n> alert body"
			want := "[q([p([b(" + alert_name + ":)] alert body)])]"
			if got := macro.Markdown_to_macromark_source(input); got != want {
				t.Fatalf("Markdown_to_macromark_source(%q) = %q, want %q", input, got, want)
			}
		})
	}

	front_matter_source := "---\nname: Bug report\nabout: Report a bug\n---\n# Report"
	if got := macro.Markdown_to_macromark_source(front_matter_source); got != "[h1(Report)]" {
		t.Fatalf("YAML front matter was not excluded from rendered content: %q", got)
	}
	ordinary_rule_source := "---\n\ntext"
	if got := macro.Markdown_to_macromark_source(ordinary_rule_source); got != "[hr()]\n[p(text)]" {
		t.Fatalf("ordinary thematic break was treated as front matter: %q", got)
	}
	unclosed_display_math := "$$\nx^2"
	if got := macro.Markdown_to_macromark_source(unclosed_display_math); got != unclosed_display_math {
		t.Fatalf("unclosed display math delimiter was not preserved: %q", got)
	}
	code_display_math := macro.Markdown_to_macromark_source("```\n$$\nx^2\n$$\n```")
	if strings.Contains(code_display_math, "display=true") || !strings.Contains(code_display_math, "$$") {
		t.Fatalf("display math syntax inside a code fence was parsed as math: %q", code_display_math)
	}
	unclosed_front_matter := "---\nname: incomplete\n# Report"
	if got := macro.Markdown_to_macromark_source(unclosed_front_matter); !strings.Contains(got, "name: incomplete") {
		t.Fatalf("unclosed front matter was silently removed: %q", got)
	}

	comment_rendered := macro.Markdown(nil, map[string]string{"data": "<!-- hidden -->"})["data"].(string)
	if strings.Contains(comment_rendered, "hidden") || strings.Contains(comment_rendered, "&lt;!--") {
		t.Fatalf("HTML comment was visible after rendering: %q", comment_rendered)
	}
	raw_html_rendered := macro.Markdown(nil, map[string]string{"data": "<b>escaped HTML</b>"})["data"].(string)
	if strings.Contains(raw_html_rendered, "<b>escaped HTML</b>") || !strings.Contains(raw_html_rendered, "&lt;b&gt;escaped HTML&lt;/b&gt;") {
		t.Fatalf("raw HTML was not kept escaped: %q", raw_html_rendered)
	}

	for _, test_case := range []struct {
		input string
		want  string
	}{
		{input: `[checkbox(false)]`, want: `<input disabled="" type="checkbox">`},
		{input: `[checkbox(true)]`, want: `<input checked="" disabled="" type="checkbox">`},
		{input: `[mark(highlight)]`, want: `<mark>highlight</mark>`},
		{input: `[dl([dt(term)][dd(definition)])]`, want: `<dl><dt>term</dt><dd>definition</dd></dl>`},
		{input: `[math(x^2)]`, want: `<code class="opennamu_math" data-math="x^2">x^2</code>`},
		{input: `[math(a'b)]`, want: `<code class="opennamu_math" data-math="a&#x27;b">a&#x27;b</code>`},
		{input: `[math(x^2,display=true)]`, want: `<span class="opennamu_math katex-display" data-math="\displaystyle x^2">x^2</span>`},
	} {
		result := macro.Macromark_new(nil, map[string]string{"data": test_case.input}, "html").Main()
		got, _ := result["data"].(string)
		if got != test_case.want {
			t.Errorf("Macromark render(%q) = %q, want %q", test_case.input, got, test_case.want)
		}
	}

	unsafe_math := macro.Macromark_new(nil, map[string]string{"data": `[math(</code><script>alert(1)</script>)]`}, "html").Main()
	unsafe_math_html, _ := unsafe_math["data"].(string)
	if strings.Contains(unsafe_math_html, "<script>") || !strings.Contains(unsafe_math_html, "&lt;script&gt;") {
		t.Fatalf("math expression was not escaped for HTML: %q", unsafe_math_html)
	}

	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "bare URL", input: "https://example.test/path", want: `<a class="opennamu_link_out" target="_blank" title="https://example.test/path" href="https://example.test/path">https://example.test/path</a>`},
		{name: "task checkbox", input: "- [x] done", want: `<input checked="" disabled="" type="checkbox"> done`},
		{name: "superscript", input: "x^2^", want: "x<sup>2</sup>"},
		{name: "subscript", input: "H~2~O", want: "H<sub>2</sub>O"},
		{name: "highlight", input: "==marked==", want: "<mark>marked</mark>"},
		{name: "definition list", input: "Term\n: definition", want: "<dl><dt>Term</dt><dd>definition</dd></dl>"},
		{name: "GitHub alert", input: "> [!NOTE]\n> alert body", want: `<hr class="mini_hr"><blockquote><div><b>NOTE:</b> alert body</div></blockquote><hr class="mini_hr">`},
		{name: "inline math", input: "$x^2$", want: `<code class="opennamu_math" data-math="x^2">x^2</code>`},
		{name: "display math", input: "$$\nx^2\n$$", want: `<span class="opennamu_math katex-display" data-math="\displaystyle x^2">x^2</span>`},
	} {
		t.Run("render "+test_case.name, func(t *testing.T) {
			got := macro.Markdown(nil, map[string]string{"data": test_case.input})["data"].(string)
			if !strings.Contains(got, test_case.want) {
				t.Fatalf("Markdown HTML = %q, want to contain %q", got, test_case.want)
			}
		})
	}

	code_comment := macro.Markdown(nil, map[string]string{"data": "`<!-- code comment -->`"})["data"].(string)
	if !strings.Contains(code_comment, "&lt;!-- code comment --&gt;") {
		t.Fatalf("HTML comment syntax in code span was removed: %q", code_comment)
	}
}

func Test_markdown_footnotes_convert_to_macromark_ref(t *testing.T) {
	input := "First[^NOTE] and again[^note].\n\n[^note]: note **bold**, with [link](https://example.test/path)."
	source := macro.Markdown_to_macromark_source(input)
	if strings.Contains(source, "[^note]:") || strings.Count(source, "[ref(") != 2 || !strings.Contains(source, "[b(bold)]") || !strings.Contains(source, "[ex(link,target=https://example.test/path)]") {
		t.Fatalf("Markdown footnotes were not converted with inline formatting: %q", source)
	}

	rendered := macro.Markdown(nil, map[string]string{"data": input})["data"].(string)
	if strings.Count(rendered, "<footnote_title") != 1 || !strings.Contains(rendered, "<b>bold</b>") || !strings.Contains(rendered, "https://example.test/path") {
		t.Fatalf("converted Markdown footnote did not render: %q", rendered)
	}
	if !strings.Contains(rendered, `rfn_1" href="#`) || !strings.Contains(rendered, `rfn_2" href="#`) {
		t.Fatalf("repeated Markdown references were not numbered: %q", rendered)
	}

	escaped_input := "See[^note].\n\n[^note]: literal \\[brackets\\] and a\\,b"
	escaped_rendered := macro.Markdown(nil, map[string]string{"data": escaped_input})["data"].(string)
	if !strings.Contains(escaped_rendered, "literal [brackets] and a,b") {
		t.Fatalf("escaped MacroMark delimiters in a Markdown footnote were not preserved: %q", escaped_rendered)
	}

	unsafe_input := "See[^html].\n\n[^html]: <script>alert(1)</script>"
	unsafe_rendered := macro.Markdown(nil, map[string]string{"data": unsafe_input})["data"].(string)
	if strings.Contains(unsafe_rendered, "<script>") || !strings.Contains(unsafe_rendered, "&lt;script&gt;") {
		t.Fatalf("Markdown footnote HTML was not escaped: %q", unsafe_rendered)
	}
}

func Test_markdown_footnotes_support_continuations_and_blocks(t *testing.T) {
	input := "Reference[^note].\n\n[^note]: first paragraph\n    continued **bold**\n\n    - first item\n    - second item\n\n    | Header |\n    | --- |\n    | Cell |\n\n    ```go\n    fmt.Println(1)\n    ```\n        indented code"
	rendered := macro.Markdown(nil, map[string]string{"data": input})["data"].(string)
	if strings.Count(rendered, "<footnote_title") != 1 || !strings.Contains(rendered, "first paragraph continued <b>bold</b>") {
		t.Fatalf("multiline Markdown footnote paragraph was not rendered: %q", rendered)
	}
	if strings.Contains(rendered, "<back_br>") || strings.Contains(rendered, "<front_br>") {
		t.Fatalf("internal block separators leaked into footnote HTML: %q", rendered)
	}
	if !strings.Contains(rendered, "<ul>") || !strings.Contains(rendered, `<li style="margin-left: 0px;" class="opennamu_list_1">first item</li>`) || !strings.Contains(rendered, `<li style="margin-left: 0px;" class="opennamu_list_1">second item</li>`) {
		t.Fatalf("list block in Markdown footnote was not rendered: %q", rendered)
	}
	if strings.Count(rendered, `<th colspan="1" rowspan="" style="text-align: left;">Header</th>`) != 1 || !strings.Contains(rendered, `<td colspan="1" rowspan="" style="text-align: left;">Cell</td>`) {
		t.Fatalf("table block in Markdown footnote was not rendered: %q", rendered)
	}
	if !strings.Contains(rendered, `<button class="__ON_BUTTON__ opennamu_syntax_copy" type="button" data-syntax-id="opennamu_syntax_0">copy</button><pre id="syntax"><code class="go" id="opennamu_syntax_0">fmt.Println(1)&#10;</code></pre>`) || !strings.Contains(rendered, `<button class="__ON_BUTTON__ opennamu_syntax_copy" type="button" data-syntax-id="opennamu_syntax_1">copy</button><pre id="syntax"><code class="text" id="opennamu_syntax_1">indented code&#10;</code></pre>`) {
		t.Fatalf("fenced or indented code block in Markdown footnote was not preserved: %q", rendered)
	}

	empty_body_input := "Reference[^empty].\n\n[^empty]:\n    continuation body"
	empty_body_rendered := macro.Markdown(nil, map[string]string{"data": empty_body_input})["data"].(string)
	if !strings.Contains(empty_body_rendered, "continuation body") {
		t.Fatalf("empty-first-line Markdown footnote body was not collected: %q", empty_body_rendered)
	}
}

func Test_markdown_footnote_reference_inside_nested_block_macro_is_rendered(t *testing.T) {
	input := "- Reference[^note]\n\n[^note]: note body"
	rendered := macro.Markdown(nil, map[string]string{"data": input})["data"].(string)
	if !strings.Contains(rendered, `Reference<sup><a title="note body" id="open_namu_fn_`) || !strings.Contains(rendered, "note body") || !strings.Contains(rendered, "<footnote_title") {
		t.Fatalf("nested footnote reference was not rendered: %q", rendered)
	}
	if strings.Contains(rendered, `<br><div class="opennamu_footnote">`) {
		t.Fatalf("footnote block has a leading presentation break: %q", rendered)
	}
	if strings.Contains(rendered, "OpenNamuFootnoteReference") || strings.Contains(rendered, "<temp_save_") {
		t.Fatalf("nested footnote placeholder leaked into output: %q", rendered)
	}
}

func Test_markdown_footnotes_first_definition_wins_and_unused_definitions_are_omitted(t *testing.T) {
	input := "Reference[^note].\n\n[^note]: first body\n[^note]: duplicate body\n\n[^unused]: unused body"
	rendered := macro.Markdown(nil, map[string]string{"data": input})["data"].(string)
	if strings.Count(rendered, "<footnote_title") != 1 || !strings.Contains(rendered, "first body") || strings.Contains(rendered, "duplicate body") || strings.Contains(rendered, "unused body") {
		t.Fatalf("footnote definition precedence or orphan handling changed: %q", rendered)
	}
}

func Test_markdown_footnotes_ignore_link_and_image_destinations(t *testing.T) {
	input := "<https://example.test/auto/[^note]> [link](https://example.test/[^note]) ![image](https://example.test/image/[^note].png) Reference[^note].\n\n[^note]: footnote"
	source := macro.Markdown_to_macromark_source(input)
	if strings.Count(source, "[ref(") != 1 {
		t.Fatalf("footnote syntax in link/image destinations was converted: %q", source)
	}

	rendered := macro.Markdown(nil, map[string]string{"data": input})["data"].(string)
	if !strings.Contains(rendered, `href="https://example.test/auto/[^note]"`) || !strings.Contains(rendered, `href="https://example.test/[^note]"`) || !strings.Contains(rendered, `src="https://example.test/image/[^note].png"`) {
		t.Fatalf("link or image destination was changed by footnote parsing: %q", rendered)
	}
}

func Test_markdown_footnotes_preserve_unresolved_and_code_references(t *testing.T) {
	input := "```\n[^inside]: code definition\n[^inside]\n```\n\nUnresolved [^missing]."
	source := macro.Markdown_to_macromark_source(input)
	if strings.Contains(source, "[ref(") || !strings.Contains(source, "[code(") || !strings.Contains(source, "code definition") || !strings.Contains(source, macro.Macromark_escape_argument("[^missing]")) {
		t.Fatalf("code or unresolved footnote syntax was changed: %q", source)
	}

	escaped_source := macro.Markdown_to_macromark_source("\\[^known]\n\n[^known]: body")
	if strings.Contains(escaped_source, "[ref(") {
		t.Fatalf("escaped footnote reference was converted: %q", escaped_source)
	}
}

func Test_markdown_emphasis_follows_commonmark_block_boundaries(t *testing.T) {
	for _, test_case := range []struct {
		name          string
		input         string
		want_emphasis bool
	}{
		{name: "blank paragraph", input: "**open\n\nclose**"},
		{name: "ATX heading", input: "**open\n# close**"},
		{name: "setext heading content", input: "**open\nclose**\n---", want_emphasis: true},
		{name: "list", input: "**open\n- close**"},
		{name: "blockquote", input: "**open\n> close**"},
		{name: "fenced code", input: "**open\n```text\ncode\n```\nclose**"},
		{name: "indented continuation in paragraph", input: "**open\n    code**", want_emphasis: true},
		{name: "table", input: "**open\n| a | b |\n|---|---|\n| c | d |\nclose**"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			got := macro.Markdown_to_macromark_source(test_case.input)
			got_emphasis := strings.Contains(got, "[b(")
			if got_emphasis != test_case.want_emphasis {
				t.Fatalf("CommonMark emphasis boundary conversion = %q, want emphasis %t", got, test_case.want_emphasis)
			}
		})
	}
}

func Test_markdown_macromark_nested_block_conversion(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "nested unordered lists",
			input: "- outer\n  - inner\n  - sibling\n- next",
			want:  `[ul([li(outer[ul([li(inner)][li(sibling)])])][li(next)])]`,
		},
		{
			name:  "tab-indented nested list",
			input: "- outer\n\t- inner",
			want:  `[ul([li(outer[ul([li(inner)])])])]`,
		},
		{
			name:  "blank line before nested list",
			input: "- outer\n\n  - inner",
			want:  `[ul([li([p(outer)][ul([li(inner)])])])]`,
		},
		{
			name:  "blank line between nested siblings",
			input: "- outer\n  - inner\n\n  - sibling",
			want:  `[ul([li(outer[ul([li([p(inner)])][li([p(sibling)])])])])]`,
		},
		{
			name:  "mixed nested ordered and unordered lists",
			input: "- outer\n  3. ordered\n     - deep\n- sibling",
			want:  `[ul([li(outer 3. ordered[ul([li(deep)])])][li(sibling)])]`,
		},
		{
			name:  "nested blockquotes",
			input: "> outer\n> > inner\n> back",
			want:  "[q([p(outer)]\n[q([p(inner back)])])]",
		},
		{
			name:  "nested lists inside blockquotes",
			input: "> - outer\n>   - inner",
			want:  `[q([ul([li(outer[ul([li(inner)])])])])]`,
		},
		{
			name:  "nested blockquotes inside lists",
			input: "- outer\n  > quote\n  > > nested quote",
			want:  "[ul([li(outer[q([p(quote)]\n[q([p(nested quote)])])])])]",
		},
		{
			name:  "task markers become disabled MacroMark checkboxes",
			input: "- [ ] pending\n- [x] complete\n- [X] uppercase",
			want:  `[ul([li([checkbox(false)]pending)][li([checkbox(true)]complete)][li([checkbox(true)]uppercase)])]`,
		},
		{
			name:  "nested task marker becomes a disabled MacroMark checkbox",
			input: "- parent\n  - [x] child",
			want:  `[ul([li(parent[ul([li([checkbox(true)]child)])])])]`,
		},
		{
			name:  "task marker requires item separator",
			input: "- [x]literal",
			want:  `[ul([li(\[x\]literal)])]`,
		},
		{
			name:  "escaped task marker remains literal",
			input: "- \\[x] literal",
			want:  `[ul([li(\[x\] literal)])]`,
		},
		{
			name:  "empty task item keeps checkbox state",
			input: "- [x]\n- [ ]",
			want:  `[ul([li([checkbox(true)])][li([checkbox(false)])])]`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			if got := macro.Markdown_to_macromark_source(test_case.input); got != test_case.want {
				t.Fatalf("Markdown_to_macromark_source(%q) = %q, want %q", test_case.input, got, test_case.want)
			}
		})
	}

	nested_list_html := macro.Markdown(nil, map[string]string{"data": "- outer\n  - inner"})["data"].(string)
	if !strings.Contains(nested_list_html, `<ul><li style="margin-left: 0px;" class="opennamu_list_1">outer</li><li style="margin-left: 20px;" class="opennamu_list_2">inner</li></ul>`) {
		t.Fatalf("nested list HTML structure is incorrect: %q", nested_list_html)
	}

	three_level_list_html := macro.Markdown(nil, map[string]string{"data": "- a\n  - b\n    - c"})["data"].(string)
	if !strings.Contains(three_level_list_html, `<ul><li style="margin-left: 0px;" class="opennamu_list_1">a</li><li style="margin-left: 20px;" class="opennamu_list_2">b</li><li style="margin-left: 40px;" class="opennamu_list_3">c</li></ul>`) {
		t.Fatalf("three-level Markdown list lost its nesting depth: %q", three_level_list_html)
	}

	nested_quote_html := macro.Markdown(nil, map[string]string{"data": "> outer\n> > inner"})["data"].(string)
	if !strings.Contains(nested_quote_html, `<hr class="mini_hr"><blockquote><div>outer<hr class="mini_hr"><blockquote><div>inner</div></blockquote><hr class="mini_hr"></div></blockquote><hr class="mini_hr">`) {
		t.Fatalf("nested blockquote HTML structure is incorrect: %q", nested_quote_html)
	}

	task_list_html := macro.Markdown(nil, map[string]string{"data": "- [ ] pending\n- [x] complete"})["data"].(string)
	if !strings.Contains(task_list_html, `<input disabled="" type="checkbox"> pending`) || !strings.Contains(task_list_html, `<input checked="" disabled="" type="checkbox"> complete`) {
		t.Fatalf("task list did not render checked and unchecked boxes: %q", task_list_html)
	}
}

func Test_macromark_render_escaped_delimiters_and_named_arguments(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "escaped delimiters in body",
			input: `[b(outer\, [i(inner\, text)])]`,
			want:  `<b>outer, <i>inner, text</i></b>`,
		},
		{
			name:  "escaped macro opener in text",
			input: `literal \[b\(not a macro\)\]`,
			want:  `literal [b(not a macro)]`,
		},
		{
			name:  "escaped brackets in body",
			input: `[b(literal \[b\])]`,
			want:  `<b>literal [b]</b>`,
		},
		{
			name:  "escaped literal backslash",
			input: `[b(literal\\backslash)]`,
			want:  `<b>literal\backslash</b>`,
		},
		{
			name:  "unknown escape is preserved",
			input: `[b(unknown\q)]`,
			want:  `<b>unknown\q</b>`,
		},
		{
			name:  "named image attributes",
			input: `[img(alt\, text,src=https://example.test/a_\(b\).png)]`,
			want:  `<img src="https://example.test/a_(b).png" alt="alt, text">`,
		},
		{
			name:  "legacy image positional arguments",
			input: `[img(https://example.test/image.png,legacy alt)]`,
			want:  `<img src="https://example.test/image.png" alt="legacy alt">`,
		},
		{
			name:  "legacy image alt containing equals sign",
			input: `[img(https://example.test/image.png,alt=foo)]`,
			want:  `<img src="https://example.test/image.png" alt="alt=foo">`,
		},
		{
			name:  "table cell retains comma content",
			input: `[table([tr([td(a,b)])])]`,
			want:  `<div class="table_safe" style=""><table class="" style=""><tr style=""><td colspan="1" rowspan="" style="text-align: left;">a,b</td></tr></table></div>`,
		},
		{
			name:  "table cell alignment attribute",
			input: `[table([tr([th(Name,align=center)][td(Age,align=right)])])]`,
			want:  `<div class="table_safe" style=""><table class="" style=""><tr style=""><th colspan="1" rowspan="" style="text-align: center;">Name</th><td colspan="1" rowspan="" style="text-align: right;">Age</td></tr></table></div>`,
		},
		{
			name:  "ordered list start attribute",
			input: `[ol([li(one)][li(two)],start=3)]`,
			want:  `<ul><li style="margin-left: 0px;" class="opennamu_list_none">3. one</li><li style="margin-left: 0px;" class="opennamu_list_none">4. two</li></ul>`,
		},
		{
			name:  "ordered list zero start attribute",
			input: `[ol([li(zero)],start=0)]`,
			want:  `<ul><li style="margin-left: 0px;" class="opennamu_list_none">0. zero</li></ul>`,
		},
		{
			name:  "title attribute is escaped in rendered link",
			input: `[ex(label,target=https://example.test,title=" onmouseover="alert(1))]`,
			want:  `<a class="opennamu_link_out" target="_blank" title="&quot; onmouseover=&quot;alert(1)" href="https://example.test">label</a>`,
		},
		{
			name:  "code block preserves code line breaks",
			input: "[code(fmt.Println\\(x\\, y\\)\n,lang=go,block=true)]",
			want:  `<button class="__ON_BUTTON__ opennamu_syntax_copy" type="button" data-syntax-id="opennamu_syntax_0">copy</button><pre id="syntax"><code class="go" id="opennamu_syntax_0">fmt.Println(x, y)&#10;</code></pre>`,
		},
		{
			name:  "code suppresses nested internal link macro",
			input: `[code([a(Target)])]`,
			want:  `<code>[a(Target)]</code>`,
		},
		{
			name:  "code suppresses nested formatting macro",
			input: `[code([b(label)])]`,
			want:  `<code>[b(label)]</code>`,
		},
		{
			name:  "nowiki remains literal",
			input: `[nowiki([a(Target)])]`,
			want:  `[a(Target)]`,
		},
		{
			name:  "code suppresses nested macros and preserves block attributes",
			input: `[code([ex(https://example.test/path)],lang=go,block=true)]`,
			want:  `<button class="__ON_BUTTON__ opennamu_syntax_copy" type="button" data-syntax-id="opennamu_syntax_0">copy</button><pre id="syntax"><code class="go" id="opennamu_syntax_0">[ex(https://example.test/path)]</code></pre>`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := macro.Macromark_new(nil, map[string]string{"data": test_case.input}, "html").Main()
			got, _ := result["data"].(string)
			if got != test_case.want {
				t.Fatalf("Macromark render = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_macromark_ref_macro_renders_numbered_footnotes(t *testing.T) {
	input := "First [ref(123)] and second [ref([b(note)])]."
	result := macro.Macromark_new(nil, map[string]string{"data": input}, "html").Main()
	rendered, _ := result["data"].(string)

	first_reference := strings.Index(rendered, `rfn_1" href="#`)
	second_reference := strings.Index(rendered, `rfn_2" href="#`)
	footnote_section := strings.Index(rendered, `<div class="opennamu_footnote">`)
	if first_reference < 0 || second_reference < 0 || first_reference >= second_reference {
		t.Fatalf("footnote references were not numbered in source order: %q", rendered)
	}
	if footnote_section < second_reference {
		t.Fatalf("footnote content was not appended after the document: %q", rendered)
	}
	if !strings.Contains(rendered, `<footnote_title id="open_namu_fn_`) || !strings.Contains(rendered, `>123</footnote_title>`) || !strings.Contains(rendered, `><b>note</b></footnote_title>`) {
		t.Fatalf("footnote text or nested MacroMark formatting was not rendered: %q", rendered)
	}

	repeated_result := macro.Macromark_new(nil, map[string]string{"data": "[ref(shared)] [ref(shared)]"}, "html").Main()
	repeated_rendered, _ := repeated_result["data"].(string)
	if strings.Count(repeated_rendered, "<footnote_title") != 1 || !strings.Contains(repeated_rendered, `rfn_1" href="#`) || !strings.Contains(repeated_rendered, `rfn_2" href="#`) {
		t.Fatalf("identical anonymous footnotes were not grouped like NamuMark: %q", repeated_rendered)
	}

	unsafe_result := macro.Macromark_new(nil, map[string]string{"data": `[ref(<script>alert(1)</script>)]`}, "html").Main()
	unsafe_rendered, _ := unsafe_result["data"].(string)
	if strings.Contains(unsafe_rendered, `<script>`) || !strings.Contains(unsafe_rendered, `&lt;script&gt;`) {
		t.Fatalf("footnote body did not preserve HTML escaping: %q", unsafe_rendered)
	}
}

func Test_macromark_named_internal_link_keeps_legacy_call_compatibility(t *testing.T) {
	db := audit_setup(t, "sqlite")
	if _, err := db.Exec(`insert into data (title, data, type) values ('Target, One', 'body', '')`); err != nil {
		t.Fatalf("seed document: %v", err)
	}
	if _, err := db.Exec(`insert into data (title, data, type) values ('Target', 'body', '')`); err != nil {
		t.Fatalf("seed document: %v", err)
	}

	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "named arguments",
			input: `[a(label\, one,target=Target\, One)]`,
			want:  `<a class=" " title="Target, One" href="/w/Target%2C%20One">label, one</a>`,
		},
		{
			name:  "legacy positional arguments",
			input: `[a(Target,, One,label,, one)]`,
			want:  `<a class=" " title="Target, One" href="/w/Target%2C%20One">label, one</a>`,
		},
		{
			name:  "legacy label with equals sign",
			input: `[a(Target,foo=bar)]`,
			want:  `<a class=" " title="Target" href="/w/Target">foo=bar</a>`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := macro.Macromark_new(db, map[string]string{"data": test_case.input}, "html").Main()
			got, _ := result["data"].(string)
			if got != test_case.want {
				t.Fatalf("Macromark render = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_macromark_markdown_source_conversion_round_trip(t *testing.T) {
	for _, test_case := range []struct {
		name            string
		source          string
		want_markdown   string
		want_normalized string
	}{
		{
			name:            "inline formatting and comma",
			source:          `[b(bold\, text)]`,
			want_markdown:   `**bold, text**`,
			want_normalized: `[p([b(bold\, text)])]`,
		},
		{
			name:            "external link with comma and parentheses",
			source:          `[ex(label,target=https://example.test/a\,b\(c\))]`,
			want_markdown:   `[label](<https://example.test/a,b(c)>)`,
			want_normalized: `[p([ex(label,target=https://example.test/a\,b\(c\))])]`,
		},
		{
			name:            "link title attribute",
			source:          `[ex(label,target=https://example.test/page,title=tooltip\, text)]`,
			want_markdown:   `[label](<https://example.test/page> "tooltip, text")`,
			want_normalized: `[p([ex(label,target=https://example.test/page,title=tooltip\, text)])]`,
		},
		{
			name:            "image title attribute",
			source:          `[img(alt,src=https://example.test/image.png,title=tooltip\, text)]`,
			want_markdown:   `![alt](<https://example.test/image.png> "tooltip, text")`,
			want_normalized: `[p([img(alt,src=https://example.test/image.png,title=tooltip\, text)])]`,
		},
		{
			name:            "table",
			source:          `[table([tr([th(Name)][th(Age)])][tr([td(Ada)][td(37)])])]`,
			want_markdown:   "| Name | Age |\n| --- | --- |\n| Ada | 37 |",
			want_normalized: `[table([tr([th(Name)][th(Age)])][tr([td(Ada)][td(37)])])]`,
		},
		{
			name:            "aligned table",
			source:          `[table([tr([th(Name,align=center)][th(Age,align=right)])][tr([td(Ada,align=center)][td(37,align=right)])])]`,
			want_markdown:   "| Name | Age |\n| :---: | ---: |\n| Ada | 37 |",
			want_normalized: `[table([tr([th(Name,align=center)][th(Age,align=right)])][tr([td(Ada,align=center)][td(37,align=right)])])]`,
		},
		{
			name:            "escaped table pipe",
			source:          `[table([tr([th(A|B)][th(Other)])][tr([td(1)][td(2)])])]`,
			want_markdown:   "| A\\|B | Other |\n| --- | --- |\n| 1 | 2 |",
			want_normalized: `[table([tr([th(A|B)][th(Other)])][tr([td(1)][td(2)])])]`,
		},
		{
			name:            "unordered list",
			source:          `[ul([li(first\, item)][li(second)])]`,
			want_markdown:   "- first, item\n- second",
			want_normalized: `[ul([li(first\, item)][li(second)])]`,
		},
		{
			name:            "nested unordered list",
			source:          `[ul([li(outer[ul([li(inner)][li(sibling)])])][li(next)])]`,
			want_markdown:   "- outer\n  - inner\n  - sibling\n- next",
			want_normalized: `[ul([li(outer[ul([li(inner)][li(sibling)])])][li(next)])]`,
		},
		{
			name:            "nested blockquote",
			source:          "[blockquote(outer[blockquote(inner)]\nback)]",
			want_markdown:   "> outer\n> > inner\n> back",
			want_normalized: "[q([p(outer)]\n[q([p(inner back)])])]",
		},
		{
			name:            "nested blockquote inside a list",
			source:          `[ul([li(outer[q(quote[q(inner)])])])]`,
			want_markdown:   "- outer\n  > quote\n  > > inner",
			want_normalized: "[ul([li(outer[q([p(quote)]\n[q([p(inner)])])])])]",
		},
		{
			name:            "ordered list start",
			source:          `[ol([li(first)][li(second)],start=3)]`,
			want_markdown:   "3. first\n4. second",
			want_normalized: `[ol([li(first)][li(second)],start=3)]`,
		},
		{
			name:            "blockquote",
			source:          "[blockquote(first\nsecond)]",
			want_markdown:   "> first\n> second",
			want_normalized: "[q([p(first second)])]",
		},
		{
			name:            "inline code contains a backtick",
			source:          "[code(a`b)]",
			want_markdown:   "``a`b``",
			want_normalized: "[p([code(a`b)])]",
		},
		{
			name:            "code block contains a fence",
			source:          "[code(a```b,block=true)]",
			want_markdown:   "````\na```b\n````",
			want_normalized: "[code(a```b\n,lang=text,block=true)]",
		},
		{
			name:            "inline math",
			source:          "[math(x^2)]",
			want_markdown:   "$x^2$",
			want_normalized: "[p([math(x^2)])]",
		},
		{
			name:            "display math",
			source:          "[math(x^2,display=true)]",
			want_markdown:   "$$\nx^2\n$$",
			want_normalized: "[math(x^2,display=true)]",
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			got_markdown := macro.Macromark_to_markdown_source(test_case.source)
			if got_markdown != test_case.want_markdown {
				t.Fatalf("Macromark_to_markdown_source(%q) = %q, want %q", test_case.source, got_markdown, test_case.want_markdown)
			}
			got_normalized := macro.Markdown_to_macromark_source(got_markdown)
			if got_normalized != test_case.want_normalized {
				t.Fatalf("round-trip MacroMark = %q, want %q", got_normalized, test_case.want_normalized)
			}
		})
	}
}

func Test_markdown_html_uses_generated_macromark_code_macro(t *testing.T) {
	result := macro.Markdown(nil, map[string]string{
		"data": "```go\nfmt.Println(x, y)\n```",
	})
	got, _ := result["data"].(string)
	if !strings.Contains(got, `<button class="__ON_BUTTON__ opennamu_syntax_copy" type="button" data-syntax-id="opennamu_syntax_0">copy</button><pre id="syntax"><code class="go" id="opennamu_syntax_0">fmt.Println(x, y)&#10;</code></pre>`) {
		t.Fatalf("Markdown code macro rendered incorrectly: %q", got)
	}
	if strings.Contains(got, "<br>") {
		t.Fatalf("Markdown code block contains presentation breaks: %q", got)
	}
}

func Test_markdown_compatibility_blocks_render_as_expected(t *testing.T) {
	db := audit_setup(t, "sqlite")
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "longer closing fence", input: "```\n**not bold**\n````", want: `<button class="__ON_BUTTON__ opennamu_syntax_copy" type="button" data-syntax-id="opennamu_syntax_0">복사</button><pre id="syntax"><code class="text" id="opennamu_syntax_0">**not bold**&#10;</code></pre>`},
		{name: "blockquote fenced code", input: "> ```\n> **not bold**\n> ````", want: `<hr class="mini_hr"><blockquote><div><button class="__ON_BUTTON__ opennamu_syntax_copy" type="button" data-syntax-id="opennamu_syntax_0">복사</button><pre id="syntax"><code class="text" id="opennamu_syntax_0">**not bold**&#10;</code></pre></div></blockquote><hr class="mini_hr">`},
		{name: "list fenced code", input: "- ```\n  **not bold**\n  ````", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1"><button class="__ON_BUTTON__ opennamu_syntax_copy" type="button" data-syntax-id="opennamu_syntax_0">복사</button><pre id="syntax"><code class="text" id="opennamu_syntax_0">**not bold**&#10;</code></pre></li></ul>`},
		{name: "indented code", input: "    **not bold**", want: `<button class="__ON_BUTTON__ opennamu_syntax_copy" type="button" data-syntax-id="opennamu_syntax_0">복사</button><pre id="syntax"><code class="text" id="opennamu_syntax_0">**not bold**&#10;</code></pre>`},
		{name: "multiline inline code", input: "before `code\n**not bold**` after", want: `<code>code **not bold**</code>`},
		{name: "escaped backticks remain literal", input: "\\`literal\\`", want: "`literal`"},
		{name: "even backslashes preserve code delimiters", input: "\\\\`code`", want: "\\<code>code</code>"},
		{name: "nested parentheses in external link", input: `[label](https://example.test/a_(b_(c)))`, want: `<a class="opennamu_link_out" target="_blank" title="https://example.test/a_(b_(c))" href="https://example.test/a_(b_(c))">label</a>`},
		{name: "nested parentheses in image source", input: `![alt](https://example.test/a_(b_(c)).png)`, want: `<img src="https://example.test/a_(b_(c)).png" alt="alt">`},
		{name: "nested parentheses in link title", input: `[label](https://example.test/a_(b_(c)) "a (title)")`, want: `<a class="opennamu_link_out" target="_blank" title="a (title)" href="https://example.test/a_(b_(c))">label</a>`},
		{name: "heading in list", input: "- # heading", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1"><details class="opennamu_heading_folding" open><summary><h1 id="heading"><a href="#toc" id="s-1">1.</a> heading </h1></summary><div class="opennamu_folding"></li></ul></div></details>`},
		{name: "heading in blockquote", input: "> # heading", want: `<hr class="mini_hr"><blockquote><div><details class="opennamu_heading_folding" open><summary><h1 id="heading"><a href="#toc" id="s-1">1.</a> heading </h1></summary><div class="opennamu_folding"></div></blockquote><hr class="mini_hr"></div></details>`},
		{name: "zero ordered-list start (CommonMark allows 0)", input: "0. zero", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">0. zero</li></ul>`},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := macro.Markdown(db, map[string]string{"data": test_case.input})
			got, _ := result["data"].(string)
			if !strings.Contains(got, test_case.want) {
				t.Fatalf("Markdown HTML = %q, want to contain %q", got, test_case.want)
			}
		})
	}
}

func Test_macromark_text_escape_does_not_change_plain_double_commas(t *testing.T) {
	result := macro.Macromark_new(nil, map[string]string{"data": `plain,,commas`}, "html").Main()
	got, _ := result["data"].(string)
	if !strings.Contains(got, `plain,,commas`) {
		t.Fatalf("plain text double comma changed: %q", got)
	}
}
