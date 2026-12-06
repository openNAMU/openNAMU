package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
)

// Test_namumark_list_literal checks that a list item may open a multi-line
// literal block (folding, code) that continues on the following lines.
func Test_namumark_list_literal(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()

		return markup_render_for_test(t, db, "ListFoldDoc", source)
	}

	cases := []struct {
		name     string
		source   string
		want     []string
		not_want []string
	}{
		{
			name:     "folding inside a list item",
			source:   "* {{{#!folding 접기\n내용\n}}}",
			want:     []string{"<li", "<details><summary>접기</summary>", `<div class="opennamu_folding">내용</div>`, "</details></li>"},
			not_want: []string{"{{{#!folding", "}}}"},
		},
		{
			name:     "code block inside a list item",
			source:   "* {{{\n코드\n}}}",
			want:     []string{"<li", "<code>코드</code>"},
			not_want: []string{"{{{", "}}}"},
		},
		{
			name:     "text before and after the block",
			source:   "* 앞 {{{#!folding A\nB\n}}} 뒤",
			want:     []string{"앞 <details><summary>A</summary>", "B", "</details> 뒤"},
			not_want: []string{"{{{#!folding"},
		},
		{
			name:     "indented list item",
			source:   "  * {{{#!folding A\nB\n}}}",
			want:     []string{"opennamu_list_2", "<details><summary>A</summary>"},
			not_want: []string{"{{{#!folding"},
		},
		{
			name:     "single line literal keeps the old behaviour",
			source:   "* {{{코드}}} 뒤",
			want:     []string{"<code>코드</code> 뒤"},
			not_want: []string{"{{{코드}}}"},
		},
		{
			name:     "unclosed literal keeps its text",
			source:   "* {{{#!folding A",
			want:     []string{"<li"},
			not_want: nil,
		},
	}

	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			rendered := render(test_case.source)
			for _, want := range test_case.want {
				if !strings.Contains(rendered, want) {
					t.Fatalf("missing %q:\n%s", want, rendered)
				}
			}
			for _, not_want := range test_case.not_want {
				if strings.Contains(rendered, not_want) {
					t.Fatalf("contains %q:\n%s", not_want, rendered)
				}
			}
		})
	}
}

// Test_namumark_list_folding_nested checks that a list inside a folding block
// that is itself inside a list item keeps its own nested rendering.
func Test_namumark_list_folding_nested(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	rendered := markup_render_for_test(t, db, "NestedFoldDoc", "* {{{#!folding A\n * B\n}}}\n다음 문단")
	if !strings.Contains(rendered, `<div class="opennamu_folding"><ul><li`) {
		t.Fatalf("nested list is not inside the folding:\n%s", rendered)
	}
	if !strings.Contains(rendered, "</li></ul></div></details></li></ul>") {
		t.Fatalf("nesting structure is broken:\n%s", rendered)
	}
	if strings.Count(rendered, "<ul>") != 2 || strings.Count(rendered, "</ul>") != 2 {
		t.Fatalf("list count is wrong:\n%s", rendered)
	}
}
