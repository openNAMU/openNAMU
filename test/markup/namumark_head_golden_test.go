package test

import (
	"encoding/json"
	"os"
	"sort"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// namumark_head_golden_corpus is the document set captured from the renderer
// before the MacroMark migration. The golden file records the exact HTML that
// the NamuMark renderer produced for each document.
var namumark_head_golden_corpus = map[string]string{
	"plain": "hello", "bold": "'''b'''", "italic": "//i//", "underline": "__u__", "strike": "--s--",
	"sup_sub": "a^^s^^ b,,u,,", "color": "{{{#red c}}}", "size": "{{{+2 b}}}",
	"link": "[[Doc]]", "link_missing": "[[Missing]]", "link_label": "[[Doc|label]]", "link_anchor": "[[Doc#s]]",
	"link_ext": "[[https://e.com|e]]", "file": "[[file:t.png]]", "category": "[[분류:Cat]]",
	"redirect": "#redirect Doc",
	"list":     "* a\n* b", "list_nested": "* a\n** b", "list_ol": "1. a\n2. b", "list_blank": "text\n\n* a",
	"table": "||a||b||", "table_blank": "text\n\n||a||b||",
	"h1": "= h =\ntext", "h_multi": "= a =\n= b =", "h_folded": "= # f # =\nb",
	"quote": "> q", "hr": "a\n----\nb", "hr_blank_before": "a\n\n----\nb", "hr_blank_after": "a\n----\n\nb",
	"hr_blank_both": "a\n\n----\n\nb",
	"code":          "{{{c}}}", "code_block": "{{{\na\nb\n}}}", "syntax": "{{{#!syntax go\nx\n}}}",
	"html": "{{{#!html <b>x</b>}}}", "wiki": "{{{#!wiki '''b'''}}}", "folding": "{{{#!folding [o]\nb\n}}}",
	"math": "$x$", "math_d": "$$x$$", "footnote": "a[* n]", "footnote_marker": "a[* n] b[각주]",
	"include": "[include(Doc)]", "cat_blank": "text\n\n[[분류:Cat]]", "cat_inline": "text [[분류:Cat]]",
	"cat_after_list": "* a\n[[분류:Cat]]", "cat_after_heading": "= h =\n[[분류:Cat]]",
	"mixed": "= h =\n'''b''' [[Doc]]\n* i[* n]\n||t||u||\n----\n> q\n[[분류:Cat]]",
	"raw":   "a<b>c</b>", "script": "<script>x</script>", "newlines": "\n\ntext\n\n",
}

// namumark_head_golden_gaps lists document/render combinations where the
// MacroMark renderer still differs from the recorded NamuMark output. Every
// entry is a known difference that must shrink, never grow.
var namumark_head_golden_gaps = map[string]bool{}

func Test_namumark_head_golden_output(t *testing.T) {
	golden_data, err := os.ReadFile("testdata/namumark_head_golden.json")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	golden := map[string]map[string]string{}
	if err := json.Unmarshal(golden_data, &golden); err != nil {
		t.Fatalf("parse golden: %v", err)
	}

	db := Setup_namumark_db(t)
	defer tool.DB_close(db)
	for _, name := range []string{"Doc", "Target", "Cat"} {
		if _, err := db.Exec(tool.DB_change("insert into data (title, data) values (?, ?)"), name, "seed"); err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
	}

	keys := make([]string, 0, len(namumark_head_golden_corpus))
	for key := range namumark_head_golden_corpus {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	unexpected := 0
	for _, key := range keys {
		for _, render_type := range []string{"normal", "view"} {
			expected, ok := golden[key][render_type]
			if !ok {
				continue
			}
			rendered := markup.Get_render_direct(db, key, namumark_head_golden_corpus[key], "namumark", "r", render_type)["data"]
			if rendered == expected {
				continue
			}
			if namumark_head_golden_gaps[key+"|"+render_type] {
				continue
			}
			unexpected++
			t.Errorf("%s [%s] differs from golden\n  got:  %q\n  want: %q", key, render_type, rendered, expected)
		}
	}
}
