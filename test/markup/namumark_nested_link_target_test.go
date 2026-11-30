package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
	backlink_parser "opennamu/route/tool/markup/backlink"
)

// Test_namumark_link_target_closes_at_first_bracket locks the seed behaviour
// reported in #2539: a nested [[ inside the target closes the link at the first
// ]], while nested links in the label keep their depth-matched closing.
func Test_namumark_link_target_closes_at_first_bracket(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	test_cases := []struct {
		name    string
		input   string
		want    []string
		notWant []string
	}{
		{
			name:    "issue 2539 input",
			input:   `[[안녕[[하세요]]히히]]`,
			want:    []string{`title="안녕[[하세요"`, `>안녕[[하세요</a>히히]]`},
			notWant: []string{`title="안녕[[하세요]]히히"`},
		},
		{
			name:  "nested target without a label",
			input: `[[A[[B]]C]]`,
			want:  []string{`title="A[[B"`, `>A[[B</a>C]]`},
		},
		{
			name:  "unclosed outer link still closes at the first bracket",
			input: `[[안녕[[하세요]]`,
			want:  []string{`title="안녕[[하세요"`, `>안녕[[하세요</a>`},
		},
		{
			name:  "nested label keeps depth matching",
			input: `[[A|[[B]]]]`,
			want:  []string{`title="A"`, `>B</a>`},
		},
		{
			name:  "nested file label keeps depth matching",
			input: `[[A|[[파일:x]]]]`,
			want:  []string{`title="A"`, `>(파일:x)</a>`},
		},
		{
			name:  "escaped pipe does not start a label",
			input: `[[A\|B]]`,
			want:  []string{`title="A|B"`},
		},
	}

	for _, test_case := range test_cases {
		t.Run(test_case.name, func(t *testing.T) {
			rendered := markup.Get_render_direct(db, "Doc", test_case.input, "namumark", "r", "normal")["data"]
			for _, want := range test_case.want {
				if !strings.Contains(rendered, want) {
					t.Errorf("rendered %q does not contain %q", rendered, want)
				}
			}
			for _, not_want := range test_case.notWant {
				if strings.Contains(rendered, not_want) {
					t.Errorf("rendered %q unexpectedly contains %q", rendered, not_want)
				}
			}
		})
	}
}

// Test_Collect_namumark_nested_target_matches_renderer keeps the backlink
// index on the same link target as the renderer after the #2539 change.
func Test_Collect_namumark_nested_target_matches_renderer(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	entries, link_count, _ := backlink_parser.Collect_namumark(db, "Doc", `[[안녕[[하세요]]히히]]`)
	if link_count != 1 {
		t.Fatalf("link_count = %d, want 1", link_count)
	}
	if len(entries) == 0 || entries[0].Target != "안녕[[하세요" {
		t.Fatalf("entries = %+v, want target 안녕[[하세요", entries)
	}
	if entries[len(entries)-1].Type != "no" {
		t.Fatalf("entries = %+v, want a missing-document entry", entries)
	}
}
