package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_multiline_inline_wiki locks the seed behaviour where a #!wiki group that
// starts in the middle of a line and closes on a following line renders as a
// block, including when the line looks like an ordered list item.
func Test_multiline_inline_wiki(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "InlineWiki", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	cases := []struct {
		source  string
		want    string
		notWant []string
	}{
		{
			source:  "A. {{{#!wiki style=\"y\"\nB}}}Z",
			want:    `A. <div style="y">B</div>Z`,
			notWant: []string{"{{{#!wiki"},
		},
		{
			source:  "A. {{{#!folding t\nB}}}Z",
			want:    `<details><summary>t</summary>`,
			notWant: []string{"{{{#!folding"},
		},
		{
			source:  ">A. {{{#!wiki style=\"y\"\nB}}}Z",
			want:    `<div style="y">B</div>`,
			notWant: []string{"{{{#!wiki"},
		},
		{
			source:  "|| {{{#!wiki style=\"y\"\nB}}} ||",
			want:    `<div style="y">B</div>`,
			notWant: []string{"{{{#!wiki"},
		},
		// 목록 표식처럼 보이는 줄에서 시작해도 아래 줄로 이어진다.
		{
			source:  "A. {{{#!wiki style=\"y\"\nB}}}Z",
			want:    "A. ",
			notWant: []string{"}}}"},
		},
	}

	for _, test_case := range cases {
		rendered := render(test_case.source)
		if !strings.Contains(rendered, test_case.want) {
			t.Fatalf("%q rendered as %q, want %q", test_case.source, rendered, test_case.want)
		}
		for _, needle := range test_case.notWant {
			if strings.Contains(rendered, needle) {
				t.Fatalf("%q leaked %q: %s", test_case.source, needle, rendered)
			}
		}
	}
}

// Test_single_ordered_item_keeps_following_lines locks that a lone ordered item
// stays text without dropping the continuation lines of an open middle group.
func Test_single_ordered_item_keeps_following_lines(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "OrderedText", source, "namumark", "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	for _, source := range []string{
		"1. 하나",
		"1. 하나\n2. 둘",
		"A. 하나\nB. 둘",
	} {
		rendered := render(source)
		for _, want := range strings.Split(source, "\n") {
			body := strings.TrimSpace(strings.SplitN(want, ". ", 2)[1])
			if !strings.Contains(rendered, body) {
				t.Fatalf("%q lost %q: %s", source, body, rendered)
			}
		}
	}
}
