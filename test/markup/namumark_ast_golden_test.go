package test

import (
	"encoding/json"
	"os"
	"sort"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// namumark_ast_golden_gaps lists corpus cases where the AST path still differs
// from the recorded NamuMark output. Every entry is a known difference that
// must shrink, never grow.
var namumark_ast_golden_gaps = map[string]bool{}

// Test_namumark_ast_golden_output locks the AST renderer to the same golden
// output as the default renderer so parity work cannot regress.
func Test_namumark_ast_golden_output(t *testing.T) {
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

	t.Setenv("NAMU_AST", "1")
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
			if namumark_ast_golden_gaps[key+"|"+render_type] {
				continue
			}
			unexpected++
			t.Errorf("%s [%s] differs from golden\n  got:  %q\n  want: %q", key, render_type, rendered, expected)
		}
	}
	if unexpected > 0 {
		t.Logf("%d AST golden mismatches are not listed in namumark_ast_golden_gaps", unexpected)
	}
}
