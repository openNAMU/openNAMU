package test

import (
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Fuzz_renderers_no_panic checks that every renderer survives arbitrary input
// without panicking (a panic in a renderer becomes a 500 for readers).
func Fuzz_renderers_no_panic(f *testing.F) {
	seeds := []string{
		"", "{{{", "}}}", "{{{|", "[[", "]]", "[[a|b]]", "#redirect x",
		"||a||b||", "== a ==", "{{{#!folding x\nbody\n}}}", "* item\n** nested",
		"[include(x)]", "[math(x)]", "[* a]", "[[file:x.png]]", "```go\ncode\n```",
		"#!html <b>x</b>", "[br]", "[age(2000-01-01)]", "[vote(a)]",
		"<script>alert(1)</script>", "&lt;", "\x00", "\xff\xfe",
		"||||||||||", "[[" + string(make([]byte, 0)) + "]]",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {
		db := Setup_raw_test_db(t)
		defer tool.DB_close(db)

		for _, name := range []string{"namumark", "macromark", "markdown", "monimark"} {
			func() {
				defer func() {
					if recovered := recover(); recovered != nil {
						t.Fatalf("%s renderer panicked: %v\ninput: %q", name, recovered, input)
					}
				}()
				markup.Get_render_direct_with_requester(db, "FuzzDoc", input, name, "test", "view", map[string]any{}, "1.2.3.4")
			}()
		}
	})
}
