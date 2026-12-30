package test

import (
	"regexp"
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
	"opennamu/route/tool/markup/macro"
	"opennamu/route/tool/markup/namumark"
	"opennamu/route/tool/markup/shared"
)

func Test_namumark_macromark_inline_baseline(t *testing.T) {
	for _, test_case := range []struct {
		name     string
		input    string
		settings map[string]any
		want     string
	}{
		{name: "bold", input: "'''bold'''", want: "<b>bold</b>"},
		{name: "italic", input: "''italic''", want: "<i>italic</i>"},
		{name: "underline", input: "__under__", want: "<u>under</u>"},
		{name: "triple superscript", input: "^^^high^^^", want: "<sup>high</sup>"},
		{name: "double superscript", input: "^^high^^", want: "<sup>high</sup>"},
		{name: "triple subscript", input: ",,,low,,,", want: "<sub>low</sub>"},
		{name: "double subscript", input: ",,low,,", want: "<sub>low</sub>"},
		{name: "dash strike", input: "--gone--", want: "<s>gone</s>"},
		{name: "tilde strike", input: "~~gone~~", want: "<s>gone</s>"},
		{name: "nested formatting", input: "'''bold __under__'''", want: "<b>bold <u>under</u></b>"},
		{name: "macro syntax remains literal", input: `'''[b(raw)]'''`, want: `<b>[b(raw)]</b>`},
		{name: "macro punctuation is preserved", input: `'''text (a,b) and <tag>'''`, want: `<b>text (a,b) and &lt;tag&gt;</b>`},
		{name: "escaped marker", input: `\_\_literal\_\_`, want: "__literal__"},
		{name: "bold delete setting", input: "'''bold'''", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_bold": "delete"}}, want: ""},
		{name: "bold change setting", input: "'''bold'''", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_bold": "change"}}, want: "bold"},
		{name: "strike delete setting", input: "~~gone~~", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_strike": "delete"}}, want: ""},
		{name: "strike change setting", input: "~~gone~~", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_strike": "change"}}, want: "gone"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := namumark.Render_namumark(nil, "InlineBaseline", test_case.input, "view", test_case.settings, 0, false)
			got, ok := result["data"].(string)
			if !ok {
				t.Fatalf("rendered data has unexpected type: %T", result["data"])
			}
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_dispatch_keeps_active_renderer_path(t *testing.T) {
	result := markup.Get_render_direct(nil, "InlineDispatch", "'''bold''' __under__", "namumark", "inline-test", "normal")
	want := `<div class="opennamu_render_complete"><b>bold</b> <u>under</u></div>`
	if got := result["data"]; got != want {
		t.Fatalf("Get_render_direct() = %q, want %q", got, want)
	}
}

func Test_namumark_macromark_horizontal_rule_baseline(t *testing.T) {
	for _, test_case := range []struct {
		name        string
		input       string
		render_type string
		want        string
	}{
		{name: "minimum hyphen count", input: "----", want: `<hr>`},
		{name: "maximum hyphen count", input: "---------", want: `<hr>`},
		{name: "too few hyphens stay literal", input: "---", want: `---`},
		{name: "too many hyphens stay literal", input: "----------", want: `----------`},
		{name: "surrounding text keeps current block boundary", input: "before\n----\nafter", want: `before<hr>after`},
		{name: "blank lines around rule are preserved", input: "before\n\n----\n\nafter", want: `before<br><hr><br>after`},
		{name: "adjacent rules stay adjacent", input: "----\n----", want: `<hr><hr>`},
		{name: "inline hyphens stay literal", input: "left ---- right", want: `left ---- right`},
		{name: "trimmed line is recognized", input: "  ----  ", want: `<hr>`},
		{name: "limited renderer preserves rule", input: "----", render_type: "thread", want: `<hr>`},
		{
			name:  "table followed by rule",
			input: "||a||b||\n----\nafter",
			want:  `<div class="table_safe" style=""><table class="" style=""><tr style=""><td colspan="1" rowspan="" style="text-align: left;">a</td><td colspan="1" rowspan="" style="text-align: left;">b</td></tr></table></div><hr>after`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			render_type := test_case.render_type
			if render_type == "" {
				render_type = "view"
			}
			result := namumark.Render_namumark(nil, "HorizontalRuleBaseline", test_case.input, render_type, nil, 0, false)
			got, ok := result["data"].(string)
			if !ok {
				t.Fatalf("rendered data has unexpected type: %T", result["data"])
			}
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_horizontal_rule_dispatch(t *testing.T) {
	for _, markup_name := range []string{"namumark", "namumark_beta"} {
		result := markup.Get_render_direct(nil, "HorizontalRuleDispatch", "----", markup_name, "inline-test", "normal")
		want := `<div class="opennamu_render_complete"><hr></div>`
		if got := result["data"]; got != want {
			t.Errorf("Get_render_direct(%q) = %q, want %q", markup_name, got, want)
		}
	}
}

func Test_namumark_macromark_horizontal_rule_macro_baseline(t *testing.T) {
	result := macro.Macromark_new(nil, map[string]string{"data": `[hr()]`}, "html").Main()
	if result.Data != `<hr>` {
		t.Fatalf("MacroMark hr output = %q, want %q", result.Data, `<hr>`)
	}
}

func Test_namumark_macromark_single_unordered_list_baseline(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "plain item", input: "* item", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1">item</li></ul>`},
		{name: "empty item retains legacy output", input: "*", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1"></li></ul>`},
		{name: "inline formatting", input: "* '''bold'''", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1"><b>bold</b></li></ul>`},
		{name: "html content is escaped", input: "* <tag>", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1">&lt;tag&gt;</li></ul>`},
		{name: "multiple items retain legacy output", input: "* first\n* second", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1">first</li><li style="margin-left: 0px;" class="opennamu_list_1">second</li></ul>`},
		{name: "indented item retains legacy output", input: "  * nested", want: `<ul><li style="margin-left: 20px;" class="opennamu_list_2">nested</li></ul>`},
		{name: "ordered items retain legacy output", input: "1. first\n1. second", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">1. first</li><li style="margin-left: 0px;" class="opennamu_list_none">2. second</li></ul>`},
		{name: "one ordered item remains literal", input: "1. one", want: `1. one`},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := namumark.Render_namumark(nil, "SingleListBaseline", test_case.input, "view", nil, 0, false)
			got, ok := result["data"].(string)
			if !ok {
				t.Fatalf("rendered data has unexpected type: %T", result["data"])
			}
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_list_variants_baseline(t *testing.T) {
	list_setting := map[string]any{"__opennamu_skin_set": map[string]string{"main_css_list_view_change": "on"}}
	for _, test_case := range []struct {
		name     string
		input    string
		settings map[string]any
		want     string
	}{
		{name: "blank line splits lists", input: "* first\n\n* second", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1">first</li></ul><ul><li style="margin-left: 0px;" class="opennamu_list_1">second</li></ul>`},
		{name: "mixed unordered nesting", input: "* parent\n  * child\n* sibling", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1">parent</li><li style="margin-left: 20px;" class="opennamu_list_2">child</li><li style="margin-left: 0px;" class="opennamu_list_1">sibling</li></ul>`},
		{name: "deep unordered class", input: "     * deep", want: `<ul><li style="margin-left: 80px;" class="opennamu_list_5">deep</li></ul>`},
		{name: "explicit numeric start", input: "1.#3 third\n1. fourth", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">3. third</li><li style="margin-left: 0px;" class="opennamu_list_none">4. fourth</li></ul>`},
		{name: "alphabetic numbering", input: "a. alpha one\na. alpha two", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">a. alpha one</li><li style="margin-left: 0px;" class="opennamu_list_none">b. alpha two</li></ul>`},
		{name: "uppercase alphabetic numbering", input: "A. alpha one\nA. alpha two", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">A. alpha one</li><li style="margin-left: 0px;" class="opennamu_list_none">B. alpha two</li></ul>`},
		{name: "lowercase roman numbering", input: "i. roman one\ni. roman two", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">i. roman one</li><li style="margin-left: 0px;" class="opennamu_list_none">ii. roman two</li></ul>`},
		{name: "uppercase roman numbering", input: "I. roman one\nI. roman two", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">I. roman one</li><li style="margin-left: 0px;" class="opennamu_list_none">II. roman two</li></ul>`},
		{name: "nested ordered numbering", input: "1. first\n  1. nested\n1. second", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">1. first</li><li style="margin-left: 20px;" class="opennamu_list_none">1. nested</li><li style="margin-left: 0px;" class="opennamu_list_none">2. second</li></ul>`},
		{name: "three level unordered keeps namumark indent margins", input: "* a\n  * b\n    * c", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1">a</li><li style="margin-left: 20px;" class="opennamu_list_2">b</li><li style="margin-left: 60px;" class="opennamu_list_4">c</li></ul>`},
		{name: "numbering skin setting", input: "1. first\n  1. nested\n1. second", settings: list_setting, want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">1. first</li><li style="margin-left: 20px;" class="opennamu_list_none">1-1. nested</li><li style="margin-left: 0px;" class="opennamu_list_none">2. second</li></ul>`},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := namumark.Render_namumark(nil, "ListVariantsBaseline", test_case.input, "view", test_case.settings, 0, false)
			got, ok := result["data"].(string)
			if !ok || got != test_case.want {
				t.Fatalf("rendered data = %#v, want %q", result["data"], test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_list_macro_baseline(t *testing.T) {
	for _, test_case := range []struct {
		input string
		want  string
	}{
		{input: `[ul([li(item)])]`, want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1">item</li></ul>`},
		{input: `[ul([li(first)][li(second)])]`, want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1">first</li><li style="margin-left: 0px;" class="opennamu_list_1">second</li></ul>`},
		{input: `[ul([li([b(bold)])])]`, want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1"><b>bold</b></li></ul>`},
	} {
		result := macro.Macromark_new(nil, map[string]string{"data": test_case.input}, "html").Main()
		if result.Data != test_case.want {
			t.Errorf("MacroMark render(%q) = %q, want %q", test_case.input, result.Data, test_case.want)
		}
	}
}

func Test_namumark_macromark_single_unordered_list_dispatch(t *testing.T) {
	for _, markup_name := range []string{"namumark", "namumark_beta"} {
		result := markup.Get_render_direct(nil, "SingleListDispatch", "* item", markup_name, "inline-test", "normal")
		want := `<div class="opennamu_render_complete"><ul><li style="margin-left: 0px;" class="opennamu_list_1">item</li></ul></div>`
		if got := result["data"]; got != want {
			t.Errorf("Get_render_direct(%q) = %q, want %q", markup_name, got, want)
		}
	}
}

func Test_namumark_macromark_same_depth_unordered_list_dispatch(t *testing.T) {
	for _, markup_name := range []string{"namumark", "namumark_beta"} {
		result := markup.Get_render_direct(nil, "MultiListDispatch", "* first\n* second", markup_name, "inline-test", "normal")
		want := `<div class="opennamu_render_complete"><ul><li style="margin-left: 0px;" class="opennamu_list_1">first</li><li style="margin-left: 0px;" class="opennamu_list_1">second</li></ul></div>`
		if got := result["data"]; got != want {
			t.Errorf("Get_render_direct(%q) = %q, want %q", markup_name, got, want)
		}
	}
}

func Test_namumark_macromark_list_alignment(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "flat unordered", input: "[ul([li(item)])]", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1">item</li></ul>`},
		{name: "multiple unordered items", input: "[ul([li(first)][li(second)])]", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_1">first</li><li style="margin-left: 0px;" class="opennamu_list_1">second</li></ul>`},
		{
			name:  "nested unordered is flattened with depth attributes",
			input: "[ul([li(outer[ul([li(inner)][li(sibling)])])][li(next)])]",
			want:  `<ul><li style="margin-left: 0px;" class="opennamu_list_1">outer</li><li style="margin-left: 20px;" class="opennamu_list_2">inner</li><li style="margin-left: 20px;" class="opennamu_list_2">sibling</li><li style="margin-left: 0px;" class="opennamu_list_1">next</li></ul>`,
		},
		{name: "ordered start attribute", input: "[ol([li(one)][li(two)],start=3)]", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">3. one</li><li style="margin-left: 0px;" class="opennamu_list_none">4. two</li></ul>`},
		{name: "ordered start at zero", input: "[ol([li(zero)],start=0)]", want: `<ul><li style="margin-left: 0px;" class="opennamu_list_none">0. zero</li></ul>`},
		{
			name:  "nested ordered restarts numbering",
			input: "[ol([li(first[ol([li(nested)])])][li(second)])]",
			want:  `<ul><li style="margin-left: 0px;" class="opennamu_list_none">1. first</li><li style="margin-left: 20px;" class="opennamu_list_none">1. nested</li><li style="margin-left: 0px;" class="opennamu_list_none">2. second</li></ul>`,
		},
		{
			name:  "ordered inside unordered keeps baked prefixes",
			input: "[ul([li(a[ol([li(one)][li(two)],start=3)])])]",
			want:  `<ul><li style="margin-left: 0px;" class="opennamu_list_1">a</li><li style="margin-left: 20px;" class="opennamu_list_none">3. one</li><li style="margin-left: 20px;" class="opennamu_list_none">4. two</li></ul>`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := macro.Macromark_new(nil, map[string]string{"data": test_case.input}, "html").Main()
			got := result.Data
			if got != test_case.want {
				t.Fatalf("MacroMark output = %#v, want %q", result.Data, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_quote_alignment(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "q macro single paragraph", input: "[q([p(quote)])]", want: `<hr class="mini_hr"><blockquote><div>quote</div></blockquote><hr class="mini_hr">`},
		{name: "blockquote macro", input: "[blockquote([p(quote)])]", want: `<hr class="mini_hr"><blockquote><div>quote</div></blockquote><hr class="mini_hr">`},
		{name: "paragraph breaks are preserved", input: "[q([p(first)]\n[p(second)])]", want: `<hr class="mini_hr"><blockquote><div>first<br>second</div></blockquote><hr class="mini_hr">`},
		{
			name:  "nested quote keeps namumark flow",
			input: "[q([p(outer)]\n[q([p(inner)])])]",
			want:  `<hr class="mini_hr"><blockquote><div>outer<hr class="mini_hr"><blockquote><div>inner</div></blockquote><hr class="mini_hr"></div></blockquote><hr class="mini_hr">`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := macro.Macromark_new(nil, map[string]string{"data": test_case.input}, "html").Main()
			got := result.Data
			if got != test_case.want {
				t.Fatalf("MacroMark output = %#v, want %q", result.Data, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_footnote_title_is_derived_from_body(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "plain body", input: "[ref(note)]", want: `<sup><a title="note" id="open_namu_fn_`},
		{name: "body quotes are escaped", input: "[ref(a'b)]", want: `<sup><a title="a&#x27;b" id="open_namu_fn_`},
		{name: "formatted body strips tags for the title", input: "[ref([b(bold)])]", want: `<sup><a title="bold" id="open_namu_fn_`},
		{name: "unsupported title attribute stays in the body", input: "[ref(note,title=custom)]", want: `<sup><a title="note,title=custom" id="open_namu_fn_`},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := macro.Macromark_new(nil, map[string]string{"data": test_case.input, "doc_name": "FootnoteTitle"}, "html").Main()
			got, ok := result.Data, true
			if !ok || !strings.Contains(got, test_case.want) {
				t.Fatalf("MacroMark footnote output = %#v, want to contain %q", result.Data, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_footnote_output_parity(t *testing.T) {
	normalize_prefix := regexp.MustCompile(`open_namu_fn_[0-9a-f]+`)
	for _, test_case := range []struct {
		name      string
		namumark  string
		macromark string
	}{
		{name: "single footnote", namumark: "X[* note] tail", macromark: "X[ref(note)] tail"},
		{name: "repeated footnotes", namumark: "a[* one] b[* two] c[* one]", macromark: "a[ref(one)] b[ref(two)] c[ref(one)]"},
		{name: "formatted body", namumark: "X[* '''bold'''] tail", macromark: "X[ref([b(bold)])] tail"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, ok := namumark.Render_namumark(nil, "FootnoteParity", test_case.namumark, "view", nil, 0, false)["data"].(string)
			if !ok {
				t.Fatalf("NamuMark rendered data has unexpected type")
			}
			macromark_data, ok := macro.Macromark_new(nil, map[string]string{"data": test_case.macromark, "doc_name": "FootnoteParity"}, "html").Main().Data, true
			if !ok {
				t.Fatalf("MacroMark rendered data has unexpected type")
			}
			namumark_normalized := normalize_prefix.ReplaceAllString(namumark_data, "open_namu_fn_X")
			macromark_normalized := normalize_prefix.ReplaceAllString(macromark_data, "open_namu_fn_X")
			if namumark_normalized != macromark_normalized {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_normalized, macromark_normalized)
			}
		})
	}
}

func Test_namumark_macromark_named_footnote_output_parity(t *testing.T) {
	normalize_prefix := regexp.MustCompile(`open_namu_fn_[0-9a-f]{12}`)
	for _, test_case := range []struct {
		name     string
		settings map[string]any
	}{
		{name: "default labels"},
		{name: "only number setting", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_footnote_number": "only_number"}}},
		{name: "real footnote numbers", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_view_real_footnote_num": "on"}}},
		{name: "number and real footnote numbers", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_footnote_number": "only_number", "main_css_view_real_footnote_num": "on"}}},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_input := "X[*이름 각주 내용] Y[*이름] Z[*딴것 내용]"
			macromark_input := "X[ref(각주 내용,name=이름)] Y[ref(,name=이름)] Z[ref(내용,name=딴것)]"
			namumark_data, ok := namumark.Render_namumark(nil, "NamedFootnoteParity", namumark_input, "view", test_case.settings, 0, false)["data"].(string)
			if !ok {
				t.Fatalf("NamuMark rendered data has unexpected type")
			}
			macromark_data, ok := macro.Macromark_new(nil, map[string]string{"data": macromark_input, "doc_name": "NamedFootnoteParity"}, "html", test_case.settings).Main().Data, true
			if !ok {
				t.Fatalf("MacroMark rendered data has unexpected type")
			}
			namumark_normalized := normalize_prefix.ReplaceAllString(namumark_data, "open_namu_fn_X")
			macromark_normalized := normalize_prefix.ReplaceAllString(macromark_data, "open_namu_fn_X")
			if namumark_normalized != macromark_normalized {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_normalized, macromark_normalized)
			}
		})
	}
}

func Test_namumark_macromark_routed_baseline(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "folded heading keeps namumark folding",
			input: "= # secret #\nbody",
			want:  `<br><details open class="opennamu_TOC" id="toc"><summary class="opennamu_TOC_title">목차</summary><br><span class="opennamu_TOC_list"><a href="#s-1">1. </a>secret</span></details><br><details class="opennamu_heading_folding"><summary><h1 id="secret"><a href="#toc" id="s-1">1.</a> secret <a href="/edit/RouteBase">✎</a></h1></summary><div class="opennamu_folding">body</div></details>`,
		},
		{
			name:  "table with colspan and bgcolor parameters",
			input: "||<-2> wide||\n||<bgcolor=#ff0000> red || b ||",
			want:  `<div class="table_safe" style=""><table class="" style=""><tr style=""><td colspan="2" rowspan="" style="text-align: right;">wide</td></tr><tr style=""><td colspan="1" rowspan="" style="background:#ff0000;text-align: center;">red</td><td colspan="1" rowspan="" style="text-align: center;">b</td></tr></table></div>`,
		},
		{
			name:  "table cell alignment spaces",
			input: "|| a || b ||\n||  c || d ||",
			want:  `<div class="table_safe" style=""><table class="" style=""><tr style=""><td colspan="1" rowspan="" style="text-align: center;">a</td><td colspan="1" rowspan="" style="text-align: center;">b</td></tr><tr style=""><td colspan="1" rowspan="" style="text-align: center;"> c</td><td colspan="1" rowspan="" style="text-align: center;">d</td></tr></table></div>`,
		},
		{
			name:  "mixed kind ordered list",
			input: "1. first\n  a. alpha\nI. roman",
			want:  `<ul><li style="margin-left: 0px;" class="opennamu_list_none">1. first</li><li style="margin-left: 20px;" class="opennamu_list_none">a. alpha</li><li style="margin-left: 0px;" class="opennamu_list_none">I. roman</li></ul>`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := namumark.Render_namumark(db, "RouteBase", test_case.input, "view", nil, 0, false)
			got, ok := result["data"].(string)
			if !ok {
				t.Fatalf("rendered data has unexpected type: %T", result["data"])
			}
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_footnote_marker_keeps_translator_path(t *testing.T) {
	result := namumark.Render_namumark(nil, "RouteBase", "a[* one] b[각주] c[* two]", "view", nil, 0, false)
	got, ok := result["data"].(string)
	if !ok {
		t.Fatalf("rendered data has unexpected type: %T", result["data"])
	}
	want := `a<sup><a title="one" id="open_namu_fn_5b21b8c2e206rfn_1" href="#open_namu_fn_5b21b8c2e206fn_1">(1)</a></sup> b<div class="opennamu_footnote"><a id="open_namu_fn_5b21b8c2e206fn_1" href="#open_namu_fn_5b21b8c2e206rfn_1">(1) </a> <footnote_title id="open_namu_fn_5b21b8c2e206fn_1_title">one</footnote_title></div> c<sup><a title="two" id="open_namu_fn_5b21b8c2e206rfn_3" href="#open_namu_fn_5b21b8c2e206fn_3">(3)</a></sup><div class="opennamu_footnote"><a id="open_namu_fn_5b21b8c2e206fn_3" href="#open_namu_fn_5b21b8c2e206rfn_3">(3) </a> <footnote_title id="open_namu_fn_5b21b8c2e206fn_3_title">two</footnote_title></div>`
	if got != want {
		t.Fatalf("rendered data = %q, want %q", got, want)
	}
}

func Test_namumark_macromark_anchor_joke_ruby_baseline(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "anchor", input: "[anchor(sec1)] text", want: `<span id="sec1"></span> text`},
		{
			name:  "joke keeps inline formatting",
			input: "[joke(hello '''bold''')] tail",
			want:  `<span class="opennamu_joke">hello <b>bold</b></span> tail`,
		},
		{name: "ruby", input: "[ruby(漢字,ruby=かんじ)] x", want: `<ruby>漢字<rp>(</rp><rt>かんじ</rt><rp>)</rp></ruby> x`},
		{
			name:  "ruby with color",
			input: "[ruby(漢字,ruby=かんじ,color=red)] x",
			want:  `<ruby>漢字<rp>(</rp><rt><span style="color:red;">かんじ</span></rt><rp>)</rp></ruby> x`,
		},
		{name: "empty anchor stays literal", input: "[anchor()] tail", want: `[anchor()] tail`},
		{name: "ruby without reading", input: "[ruby(only)] tail", want: `<ruby>only<rp>(</rp><rt></rt><rp>)</rp></ruby> tail`},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := namumark.Render_namumark(nil, "NewMacroBaseline", test_case.input, "view", nil, 0, false)
			got, ok := result["data"].(string)
			if !ok {
				t.Fatalf("rendered data has unexpected type: %T", result["data"])
			}
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_color_size_baseline(t *testing.T) {
	dark_setting := map[string]any{"__opennamu_skin_set": map[string]string{"main_css_darkmode": "1"}}
	for _, test_case := range []struct {
		name     string
		input    string
		settings map[string]any
		want     string
	}{
		{name: "hex text color", input: "{{{#ff0000 red text}}}", want: `<span style="color:#ff0000">red text</span>`},
		{name: "named text color", input: "{{{#red named}}}", want: `<span style="color:red">named</span>`},
		{name: "dark value in light mode", input: "{{{#red,#00ff00 two}}}", want: `<span style="color:red">two</span>`},
		{name: "dark value in dark mode", input: "{{{#red,#00ff00 two}}}", settings: dark_setting, want: `<span style="color:#00ff00">two</span>`},
		{name: "background color", input: "{{{@0000ff blue bg}}}", want: `<span style="background-color:#0000ff">blue bg</span>`},
		{name: "background dark value in light mode", input: "{{{@red,blue two bg}}}", want: `<span style="background-color:red">two bg</span>`},
		{name: "background dark value in dark mode", input: "{{{@red,blue two bg}}}", settings: dark_setting, want: `<span style="background-color:blue">two bg</span>`},
		{name: "larger text", input: "{{{+3 big}}}", want: `<span style="font-size:160%">big</span>`},
		{name: "smaller text", input: "{{{-2 small}}}", want: `<span style="font-size:80%">small</span>`},
		{name: "invalid size stays inline code", input: "{{{+9 over}}}", want: `<code>+9 over</code>`},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := namumark.Render_namumark(nil, "ColorSizeBaseline", test_case.input, "view", test_case.settings, 0, false)
			got, ok := result["data"].(string)
			if !ok {
				t.Fatalf("rendered data has unexpected type: %T", result["data"])
			}
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_new_macro_output_parity(t *testing.T) {
	for _, test_case := range []struct {
		name      string
		namumark  string
		macromark string
		settings  map[string]any
	}{
		{name: "anchor", namumark: "[anchor(sec1)] tail", macromark: "[anchor(sec1)] tail"},
		{name: "joke", namumark: "[joke(plain)] tail", macromark: "[joke(plain)] tail"},
		{name: "ruby", namumark: "[ruby(漢字,ruby=かんじ)] tail", macromark: "[ruby(漢字,ruby=かんじ)] tail"},
		{name: "ruby color", namumark: "[ruby(漢字,ruby=かんじ,color=red)] tail", macromark: "[ruby(漢字,ruby=かんじ,color=red)] tail"},
		{name: "text color", namumark: "{{{#ff0000 red}}}", macromark: "[color(red,color=#ff0000)]"},
		{name: "text color dark", namumark: "{{{#red,#00ff00 two}}}", macromark: "[color(two,color=red,dark=#00ff00)]"},
		{name: "background color dark", namumark: "{{{@red,blue two bg}}}", macromark: "[bgcolor(two bg,color=red,dark=blue)]"},
		{name: "text size", namumark: "{{{+3 big}}}", macromark: "[size(big,level=+3)]"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, ok := namumark.Render_namumark(nil, "NewMacroParity", test_case.namumark, "view", test_case.settings, 0, false)["data"].(string)
			if !ok {
				t.Fatalf("NamuMark rendered data has unexpected type")
			}
			macromark_data, ok := macro.Macromark_new(nil, map[string]string{"data": test_case.macromark, "doc_name": "NewMacroParity"}, "html", test_case.settings).Main().Data, true
			if !ok {
				t.Fatalf("MacroMark rendered data has unexpected type")
			}
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_media_baseline(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "youtube default size",
			input: "[youtube(abcd1234)]",
			want:  `<iframe title="YouTube" style="width:640px;height:360px;" src="https://www.youtube.com/embed/abcd1234" frameborder="0" allowfullscreen loading="lazy"></iframe>`,
		},
		{
			name:  "youtube custom size",
			input: "[youtube(abcd1234,width=800px,height=500px)]",
			want:  `<iframe title="YouTube" style="width:800px;height:500px;" src="https://www.youtube.com/embed/abcd1234" frameborder="0" allowfullscreen loading="lazy"></iframe>`,
		},
		{
			name:  "youtube short url with start and end",
			input: "[youtube(https://youtu.be/abcd1234,start=30,end=60)]",
			want:  `<iframe title="YouTube" style="width:640px;height:360px;" src="https://www.youtube.com/embed/abcd1234?start=30&amp;end=60" frameborder="0" allowfullscreen loading="lazy"></iframe>`,
		},
		{
			name:  "vimeo",
			input: "[vimeo(123456789)]",
			want:  `<iframe title="Vimeo" style="width:640px;height:360px;" src="https://player.vimeo.com/video/123456789" frameborder="0" allowfullscreen loading="lazy"></iframe>`,
		},
		{
			name:  "niconico",
			input: "[nicovideo(sm12345)]",
			want:  `<iframe title="Niconico" style="width:640px;height:360px;" src="https://embed.nicovideo.jp/watch/sm12345" frameborder="0" allowfullscreen loading="lazy"></iframe>`,
		},
		{
			name:  "twitter frame",
			input: "[twitter(https://twitter.com/user/status/123)]",
			want:  `<iframe title="Twitter" style="width:480px;height:480px;" src="https://platform.twitter.com/embed/Tweet.html?id=123" frameborder="0" allowfullscreen loading="lazy"></iframe>`,
		},
		{
			name:  "twitter x url with query",
			input: "[twitter(https://x.com/user/status/456?s=20)]",
			want:  `<iframe title="Twitter" style="width:480px;height:480px;" src="https://platform.twitter.com/embed/Tweet.html?id=456" frameborder="0" allowfullscreen loading="lazy"></iframe>`,
		},
		{
			name:  "twitter url with media suffix",
			input: "[twitter(https://twitter.com/user/status/789/photo/1)]",
			want:  `<iframe title="Twitter" style="width:480px;height:480px;" src="https://platform.twitter.com/embed/Tweet.html?id=789" frameborder="0" allowfullscreen loading="lazy"></iframe>`,
		},
		{
			name:  "x macro frame",
			input: "[x(https://x.com/user/status/321)]",
			want:  `<iframe title="Twitter" style="width:480px;height:480px;" src="https://platform.twitter.com/embed/Tweet.html?id=321" frameborder="0" allowfullscreen loading="lazy"></iframe>`,
		},
		{name: "twitter url without status stays literal", input: "[twitter(https://twitter.com/user)]", want: `[twitter(https://twitter.com/user)]`},
		{name: "twitter url with invalid id stays literal", input: "[twitter(https://twitter.com/user/status/abc)]", want: `[twitter(https://twitter.com/user/status/abc)]`},
		{name: "invalid youtube code stays literal", input: "[youtube(bad code!)]", want: `[youtube(bad code!)]`},
		{name: "unknown media name stays literal", input: "[unknownmedia(abc)]", want: `[unknownmedia(abc)]`},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := namumark.Render_namumark(nil, "MediaBaseline", test_case.input, "view", nil, 0, false)
			got, ok := result["data"].(string)
			if !ok {
				t.Fatalf("rendered data has unexpected type: %T", result["data"])
			}
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_media_output_parity(t *testing.T) {
	inputs := []string{
		"[youtube(abcd1234)]",
		"[youtube(abcd1234,width=800px,height=500px)]",
		"[youtube(https://youtu.be/abcd1234,start=30,end=60)]",
		"[youtube(https://www.youtube.com/watch?v=abcd1234&t=10s)]",
		"[youtube(https://www.youtube.com/embed/abcd1234?rel=0)]",
		"[vimeo(123456789)]",
		"[nicovideo(sm12345)]",
		"[navertv(12345)]",
		"[kakaotv(12345)]",
		"[instagram(reel123)]",
		"[tiktok(https://www.tiktok.com/@user/video/12345)]",
		"[facebook(https://www.facebook.com/user/posts/123)]",
		"[twitter(https://twitter.com/user/status/123)]",
		"[twitter(https://x.com/user/status/123)]",
		"[x(https://x.com/user/status/123)]",
		"[x(https://twitter.com/user/status/123?s=20)]",
		"[youtube(bad code!)]",
		"[facebook(javascript:alert(1))]",
		"[twitter(https://evil.example/user/status/123)]",
		"[youtube(abcd1234,width=javascript:alert(1))]",
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			namumark_data, ok := namumark.Render_namumark(nil, "MediaParity", input, "view", nil, 0, false)["data"].(string)
			if !ok {
				t.Fatalf("NamuMark rendered data has unexpected type")
			}
			macromark_data, ok := macro.Macromark_new(nil, map[string]string{"data": input, "doc_name": "MediaParity"}, "html").Main().Data, true
			if !ok {
				t.Fatalf("MacroMark rendered data has unexpected type")
			}
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_media_twitter_dark_theme(t *testing.T) {
	dark_setting := map[string]any{"__opennamu_skin_set": map[string]string{"main_css_darkmode": "1"}}
	input := "[twitter(https://twitter.com/user/status/123)]"
	for _, test_case := range []struct {
		name     string
		settings map[string]any
		want     string
	}{
		{name: "light theme", want: "https://platform.twitter.com/embed/Tweet.html?id=123\""},
		{name: "dark theme", settings: dark_setting, want: "https://platform.twitter.com/embed/Tweet.html?id=123&amp;theme=dark\""},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(nil, "MediaDark", input, "view", test_case.settings, 0, false)["data"].(string)
			macromark_data := macro.Macromark_new(nil, map[string]string{"data": input, "doc_name": "MediaDark"}, "html", test_case.settings).Main().Data
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
			if !strings.Contains(macromark_data, test_case.want) {
				t.Fatalf("MacroMark twitter source = %q, want to contain %q", macromark_data, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_media_x_macro_matches_twitter(t *testing.T) {
	dark_setting := map[string]any{"__opennamu_skin_set": map[string]string{"main_css_darkmode": "1"}}
	for _, test_case := range []struct {
		name          string
		x_input       string
		twitter_input string
		settings      map[string]any
	}{
		{
			name:          "x.com light",
			x_input:       "[x(https://x.com/user/status/123)]",
			twitter_input: "[twitter(https://x.com/user/status/123)]",
		},
		{
			name:          "twitter.com query dark",
			x_input:       "[x(https://twitter.com/user/status/456?s=20)]",
			twitter_input: "[twitter(https://twitter.com/user/status/456?s=20)]",
			settings:      dark_setting,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			x_data, ok := namumark.Render_namumark(nil, "XMacro", test_case.x_input, "view", test_case.settings, 0, false)["data"].(string)
			if !ok {
				t.Fatal("x macro output has unexpected type")
			}
			twitter_data, ok := namumark.Render_namumark(nil, "XMacro", test_case.twitter_input, "view", test_case.settings, 0, false)["data"].(string)
			if !ok {
				t.Fatal("twitter macro output has unexpected type")
			}
			if x_data != twitter_data {
				t.Fatalf("x macro output differs from twitter macro:\nx: %q\ntwitter: %q", x_data, twitter_data)
			}
			macromark_x := macro.Macromark_new(nil, map[string]string{"data": test_case.x_input, "doc_name": "XMacro"}, "html", test_case.settings).Main().Data
			if macromark_x != x_data {
				t.Fatalf("MacroMark x output differs:\nx: %q\nmacro: %q", x_data, macromark_x)
			}
		})
	}
}

func Test_namumark_macromark_media_collect_only(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, input := range []string{"[youtube(abcd1234)]", "[youtube(abcd1234)] [[Target]]", "[vimeo(123)] and [twitter(https://twitter.com/u/status/1)]", "[x(https://x.com/u/status/1)]"} {
		result := namumark.Render_namumark(db, "MediaCollect", input, "backlink", nil, 0, true)
		got, ok := result["data"].(string)
		if !ok || got != "" {
			t.Fatalf("collect-only data = %#v, want empty string", result["data"])
		}
	}
}

func Test_namumark_macromark_helper_macro_parity(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values (?, ?)", "Target", "body"); err != nil {
		t.Fatalf("seed document: %v", err)
	}
	if _, err := db.Exec("insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, '', 'last_edit', ?)", "Target", "2024-01-02 03:04:05"); err != nil {
		t.Fatalf("seed last_edit: %v", err)
	}
	if _, err := db.Exec("insert into other (name, data) values ('count_all_title', '42')"); err != nil {
		t.Fatalf("seed count_all_title: %v", err)
	}

	params := map[string]any{"ip": "1.2.3.4"}
	for _, test_case := range []struct {
		name        string
		namumark    string
		macromark   string
		render_type string
	}{
		{name: "br", namumark: "a[br]b", macromark: "a[br()]b"},
		{name: "clearfix", namumark: "a[clearfix]b", macromark: "a[clearfix()]b"},
		{name: "pagecount bare", namumark: "[pagecount]", macromark: "[pagecount()]"},
		{name: "pagecount with argument", namumark: "[pagecount(x)]", macromark: "[pagecount(x)]"},
		{name: "toc bare", namumark: "= head =\n[toc]", macromark: "[h1(head)]\n[toc()]"},
		{name: "toc korean alias", namumark: "= head =\n[목차]", macromark: "[h1(head)]\n[toc()]"},
		{name: "toc english alias", namumark: "= head =\n[tableofcontents]", macromark: "[h1(head)]\n[toc()]"},
		{name: "limited render toc", namumark: "= head =\n[toc]", macromark: "[h1(head)]\n[toc()]", render_type: "thread"},
		{name: "age", namumark: "[age(2020-01-01)]", macromark: "[age(2020-01-01)]"},
		{name: "dday", namumark: "[dday(2020-01-01)]", macromark: "[dday(2020-01-01)]"},
		{name: "dmonth", namumark: "[dmonth(2020-01-01)]", macromark: "[dmonth(2020-01-01)]"},
		{name: "dyear", namumark: "[dyear(2020-01-01)]", macromark: "[dyear(2020-01-01)]"},
		{name: "invalid date", namumark: "[age(nope)]", macromark: "[age(nope)]"},
		{name: "timeif", namumark: "[timeif(2020-01-01,before=B,after=A)]", macromark: "[timeif(2020-01-01,before=B,after=A)]"},
		{name: "username literal", namumark: "[username(ip)]", macromark: "[username(ip)]"},
		{name: "username without render", namumark: "[username(ip,render=0)]", macromark: "[username(ip,render=0)]"},
		{name: "ruby documented form", namumark: "[ruby(글자,ruby=루비,color=red)]", macromark: "[ruby(글자,ruby=루비,color=red)]"},
		{name: "ruby positional shorthand", namumark: "[ruby(한자,후리가나)]", macromark: "[ruby(한자,후리가나)]"},
		{name: "username from parameter", namumark: "[username(,load_name=1)]", macromark: "[username(,load_name=1)]"},
		{name: "lastedit date only", namumark: "[lastedit(Target)]", macromark: "[lastedit(Target)]"},
		{name: "lastedit full", namumark: "[lastedit(Target,view=full)]", macromark: "[lastedit(Target,view=full)]"},
		{name: "lastedit missing document", namumark: "[lastedit(Missing)]", macromark: "[lastedit(Missing)]"},
		{name: "category count", namumark: "[category_count(Test)]", macromark: "[category_count(Test)]"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			render_type := test_case.render_type
			if render_type == "" {
				render_type = "view"
			}
			namumark_result := namumark.Render_namumark(db, "HelperDoc", test_case.namumark, render_type, params, 0, false)
			namumark_data, ok := namumark_result["data"].(string)
			if !ok {
				t.Fatalf("NamuMark rendered data has unexpected type: %T", namumark_result["data"])
			}
			macromark_result := macro.Macromark_new(db, map[string]string{"data": test_case.macromark, "doc_name": "HelperDoc", "render_type": render_type}, "html", params).Main()
			macromark_data := macromark_result.Data
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_helper_macro_values(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into other (name, data) values ('count_all_title', '42')"); err != nil {
		t.Fatalf("seed count_all_title: %v", err)
	}
	for _, test_case := range []struct {
		input string
		want  string
	}{
		{input: "[pagecount()]", want: "42"},
		{input: "[pagecount(x)]", want: "0"},
		{input: "[clearfix()] x", want: `<div style="clear: both;"></div> x`},
		{input: "[username(ip,load_name=1)]", want: `<span class="opennamu_render_ip">1.2.3.4</span>`},
	} {
		result := macro.Macromark_new(db, map[string]string{"data": test_case.input, "doc_name": "HelperValue"}, "html", map[string]any{"ip": "1.2.3.4"}).Main()
		got := result.Data
		if got != test_case.want {
			t.Fatalf("MacroMark render(%q) = %#v, want %q", test_case.input, result.Data, test_case.want)
		}
	}
}

func Test_namumark_macromark_block_output_parity(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name        string
		render_type string
		namumark    string
		macromark   string
	}{
		{name: "flat unordered list", namumark: "* one\n* two", macromark: "[ul([li(one)][li(two)])]"},
		{name: "nested unordered list", namumark: "* outer\n  * inner", macromark: "[ul([li(outer[ul([li(inner)])])])]"},
		{name: "ordered list with start", namumark: "1.#3 three\n1. four", macromark: "[ol([li(three)][li(four)],start=3)]"},
		{name: "quote", namumark: "> quoted", macromark: "[q([p(quoted)])]"},
		{name: "text rule flow", namumark: "before\n----\nafter", macromark: "[p(before)]\n[hr()]\n[p(after)]"},
		{name: "text list flow", namumark: "text\n* item", macromark: "[p(text)]\n[ul([li(item)])]"},
		{name: "text quote flow", namumark: "text\n> quote", macromark: "[p(text)]\n[q([p(quote)])]"},
		{name: "table", namumark: "||a||b||\n||1||2||", macromark: "[table([tr([td(a)][td(b)])][tr([td(1)][td(2)])])]"},
		{name: "syntax code block", namumark: "{{{#!syntax go\nfmt.Println(1)}}}", macromark: "[code(fmt.Println(1),lang=go,block=true)]"},
		{name: "syntax default language", namumark: "{{{#!syntax\ncode}}}", macromark: "[code(code,block=true)]"},
		{name: "syntax assembly alias", namumark: "{{{#!syntax asm\nmov}}}", macromark: "[code(mov,lang=asm,block=true)]"},
		{name: "syntax invalid language", namumark: "{{{#!syntax 1;!@\ncode}}}", macromark: "[code(code,lang=1;!@,block=true)]"},
		{name: "heading with auto toc", namumark: "= heading =\ntext", macromark: "[h1(heading)]\n[p(text)]"},
		{name: "limited heading flow", render_type: "thread", namumark: "text\n= heading =", macromark: "[p(text)]\n[h1(heading)]"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			render_type := test_case.render_type
			if render_type == "" {
				render_type = "view"
			}
			namumark_result := namumark.Render_namumark(db, "OutputParity", test_case.namumark, render_type, nil, 0, false)
			namumark_data, ok := namumark_result["data"].(string)
			if !ok {
				t.Fatalf("NamuMark rendered data has unexpected type: %T", namumark_result["data"])
			}
			macromark_result := macro.Macromark_new(db, map[string]string{"data": test_case.macromark, "doc_name": "OutputParity", "render_type": render_type}, "html").Main()
			macromark_data := macromark_result.Data
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_math_baseline(t *testing.T) {
	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "MacroMark math syntax",
			input: `[math(x^2)]`,
			want:  `<code class="opennamu_math" data-math="x^2">x^2</code>`,
		},
		{
			name:  "HTML math syntax",
			input: `<math>x^2</math>`,
			want:  `<code class="opennamu_math" data-math="x^2">x^2</code>`,
		},
		{
			name:  "math content is HTML escaped",
			input: `[math(a'"&<>)]`,
			want:  `<code class="opennamu_math" data-math="a&#x27;&quot;&amp;&lt;&gt;">a&#x27;&quot;&amp;&lt;&gt;</code>`,
		},
		{
			name:  "empty HTML math remains literal",
			input: `<math></math>`,
			want:  `&lt;math&gt;&lt;/math&gt;`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			result := namumark.Render_namumark(nil, "MathBaseline", test_case.input, "view", nil, 0, false)
			got, ok := result["data"].(string)
			if !ok {
				t.Fatalf("rendered data has unexpected type: %T", result["data"])
			}
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_collect_only_keeps_math_output_empty(t *testing.T) {
	result := namumark.Render_namumark(nil, "MathBaseline", `[math(x^2)]`, "backlink", nil, 0, true)
	got, ok := result["data"].(string)
	if !ok || got != "" {
		t.Fatalf("collect-only data = %#v, want empty string", result["data"])
	}
}

func Test_namumark_macromark_code_block_keeps_inline_markers_literal(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	result := namumark.Render_namumark(db, "CodeBaseline", "{{{#!syntax text\n'''bold'''\n----\n}}}", "view", nil, 0, false)
	got, ok := result["data"].(string)
	if !ok {
		t.Fatalf("rendered data has unexpected type: %T", result["data"])
	}
	if !strings.Contains(got, "&#x27;&#x27;&#x27;bold&#x27;&#x27;&#x27;") || strings.Contains(got, "<b>bold</b>") {
		t.Fatalf("inline marker was interpreted inside a syntax block: %q", got)
	}
	if !strings.Contains(got, "----") || strings.Contains(got, "<hr>") {
		t.Fatalf("horizontal rule marker was interpreted inside a syntax block: %q", got)
	}
}

func Test_namumark_macromark_skin_formatting_settings(t *testing.T) {
	for _, test_case := range []struct {
		name      string
		settings  map[string]any
		namumark  string
		macromark string
		want      string
	}{
		{
			name:      "default keeps tags",
			namumark:  "x '''bold''' y",
			macromark: "x [b(bold)] y",
			want:      "x <b>bold</b> y",
		},
		{
			name:      "bold delete",
			settings:  map[string]any{"__opennamu_skin_set": map[string]string{"main_css_bold": "delete"}},
			namumark:  "x '''bold''' y",
			macromark: "x [b(bold)] y",
			want:      "x  y",
		},
		{
			name:      "bold change",
			settings:  map[string]any{"__opennamu_skin_set": map[string]string{"main_css_bold": "change"}},
			namumark:  "x '''bold''' y",
			macromark: "x [b(bold)] y",
			want:      "x bold y",
		},
		{
			name:      "strike delete",
			settings:  map[string]any{"__opennamu_skin_set": map[string]string{"main_css_strike": "delete"}},
			namumark:  "x ~~gone~~ y",
			macromark: "x [s(gone)] y",
			want:      "x  y",
		},
		{
			name:      "strike change",
			settings:  map[string]any{"__opennamu_skin_set": map[string]string{"main_css_strike": "change"}},
			namumark:  "x ~~gone~~ y",
			macromark: "x [s(gone)] y",
			want:      "x gone y",
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(nil, "SkinDoc", test_case.namumark, "view", test_case.settings, 0, false)["data"].(string)
			macromark_data := macro.Macromark_new(nil, map[string]string{"data": test_case.macromark, "doc_name": "SkinDoc"}, "html", test_case.settings).Main().Data
			if namumark_data != test_case.want {
				t.Fatalf("NamuMark output = %q, want %q", namumark_data, test_case.want)
			}
			if macromark_data != test_case.want {
				t.Fatalf("MacroMark output = %q, want %q", macromark_data, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_html_block_parity(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name  string
		input string
	}{
		{name: "allowed tags", input: "{{{#!html <b>bold</b> <span style=\"color:red\">x</span>}}}"},
		{name: "script stripped", input: "{{{#!html <script>alert(1)</script>safe}}}"},
		{name: "javascript url neutralised", input: "{{{#!html <a href=\"javascript:alert(1)\">bad</a>ok}}}"},
		{name: "iframe dropped", input: "{{{#!html <iframe src=\"https://evil.example\"></iframe>text}}}"},
		{name: "event handler dropped", input: "{{{#!html <img src=\"https://example.com/a.png\" onerror=\"alert(1)\">}}}"},
		{name: "multiline", input: "{{{#!html <b>line1\nline2</b>}}}"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(db, "HtmlDoc", test_case.input, "view", nil, 0, false)["data"].(string)
			sanitized := shared.Namumark_sanitize_html(strings.Trim(strings.TrimSuffix(strings.TrimPrefix(test_case.input, "{{{#!html "), "}}}"), "\n"), shared.Namumark_html_allowed_tags(db))
			macromark_data := macro.Macromark_new(db, map[string]string{"data": "[html(" + sanitized + ")]", "doc_name": "HtmlDoc"}, "html").Main().Data
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
			if strings.Contains(strings.ToLower(macromark_data), "<script") || strings.Contains(strings.ToLower(macromark_data), "javascript:") {
				t.Fatalf("unsafe markup survived: %q", macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_file_parity(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, title := range []string{"file:pic.png", "file:clip.mp4", "file:sound.mp3"} {
		if _, err := db.Exec("insert into data (title, data) values (?, 'x')", title); err != nil {
			t.Fatalf("seed %s: %v", title, err)
		}
	}

	for _, test_case := range []struct {
		name      string
		namumark  string
		macromark string
		settings  map[string]any
	}{
		{name: "image", namumark: "[[file:pic.png]]", macromark: "[file(file:pic.png)]"},
		{name: "image with width", namumark: "[[file:pic.png|width=200]]", macromark: "[file(file:pic.png,label=width=200)]"},
		{name: "image with theme", namumark: "[[file:pic.png|theme=dark]]", macromark: "[file(file:pic.png,label=theme=dark)]"},
		{name: "missing file", namumark: "[[file:gone.png]]", macromark: "[file(file:gone.png)]"},
		{name: "video", namumark: "[[file:clip.mp4]]", macromark: "[file(file:clip.mp4)]"},
		{name: "audio", namumark: "[[file:sound.mp3]]", macromark: "[file(file:sound.mp3)]"},
		{name: "external image", namumark: "[[out:https://example.com/a.png]]", macromark: "[file(out:https://example.com/a.png)]"},
		{name: "external non url", namumark: "[[out:not-a-url]]", macromark: "[file(out:not-a-url)]"},
		{
			name:      "video off setting",
			namumark:  "[[file:clip.mp4]]",
			macromark: "[file(file:clip.mp4)]",
			settings:  map[string]any{"__opennamu_skin_set": map[string]string{"main_css_video_set": "off"}},
		},
		{
			name:      "video click setting",
			namumark:  "[[file:clip.mp4]]",
			macromark: "[file(file:clip.mp4)]",
			settings:  map[string]any{"__opennamu_skin_set": map[string]string{"main_css_video_set": "click"}},
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(db, "FileDoc", test_case.namumark, "view", test_case.settings, 0, false)["data"].(string)
			macromark_data := macro.Macromark_new(db, map[string]string{"data": test_case.macromark, "doc_name": "FileDoc"}, "html", test_case.settings).Main().Data
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_file_media_macros(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('file:clip.mp4', 'x')"); err != nil {
		t.Fatalf("seed video: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data) values ('file:sound.mp3', 'x')"); err != nil {
		t.Fatalf("seed audio: %v", err)
	}

	for _, test_case := range []struct {
		name      string
		namumark  string
		macromark string
	}{
		{name: "video macro", namumark: "[video(file:clip.mp4)]", macromark: "[video(file:clip.mp4)]"},
		{name: "audio macro", namumark: "[audio(file:sound.mp3)]", macromark: "[audio(file:sound.mp3)]"},
		{name: "video rejects audio file", namumark: "[video(file:sound.mp3)]", macromark: "[video(file:sound.mp3)]"},
		{name: "audio rejects video file", namumark: "[audio(file:clip.mp4)]", macromark: "[audio(file:clip.mp4)]"},
		{name: "video rejects text file", namumark: "[video(file:notes.txt)]", macromark: "[video(file:notes.txt)]"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(db, "MediaDoc", test_case.namumark, "view", nil, 0, false)["data"].(string)
			macromark_data := macro.Macromark_new(db, map[string]string{"data": test_case.macromark, "doc_name": "MediaDoc"}, "html").Main().Data
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_external_image_allowlist(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into html_filter (kind, html, plus, plus_t) values ('external_image', 'allowed.example', '', '')"); err != nil {
		t.Fatalf("seed html_filter: %v", err)
	}

	for _, test_case := range []struct {
		name      string
		namumark  string
		macromark string
		want_img  bool
	}{
		{name: "allowed host", namumark: "[[out:https://allowed.example/a.png]]", macromark: "[file(out:https://allowed.example/a.png)]", want_img: true},
		{name: "blocked host", namumark: "[[out:https://blocked.example/a.png]]", macromark: "[file(out:https://blocked.example/a.png)]", want_img: false},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(db, "FilterDoc", test_case.namumark, "view", nil, 0, false)["data"].(string)
			macromark_data := macro.Macromark_new(db, map[string]string{"data": test_case.macromark, "doc_name": "FilterDoc"}, "html").Main().Data
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
			if strings.Contains(macromark_data, "<img") != test_case.want_img {
				t.Fatalf("img presence = %v, want %v (output %q)", strings.Contains(macromark_data, "<img"), test_case.want_img, macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_link_parity(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, title := range []string{"Target", "Target, One", "한글 문서"} {
		if _, err := db.Exec("insert into data (title, data) values (?, 'x')", title); err != nil {
			t.Fatalf("seed %s: %v", title, err)
		}
	}
	if _, err := db.Exec("insert into html_filter (kind, html, plus, plus_t) values ('outer_link', 'Example', 'example.com', '')"); err != nil {
		t.Fatalf("seed outer_link: %v", err)
	}
	if _, err := db.Exec("insert into html_filter (kind, html, plus, plus_t) values ('inter_wiki', 'wikipedia', 'https://en.wikipedia.org/wiki/', '')"); err != nil {
		t.Fatalf("seed inter_wiki: %v", err)
	}

	for _, test_case := range []struct {
		name      string
		namumark  string
		macromark string
	}{
		{name: "existing internal", namumark: "[[Target]]", macromark: "[a(Target)]"},
		{name: "internal with label", namumark: "[[Target|label]]", macromark: "[a(Target,label=label)]"},
		{name: "missing internal", namumark: "[[Missing]]", macromark: "[a(Missing)]"},
		{name: "comma in target", namumark: "[[Target, One]]", macromark: "[a(Target\\, One)]"},
		{name: "korean target", namumark: "[[한글 문서]]", macromark: "[a(한글 문서)]"},
		{name: "anchor only", namumark: "[[#section|here]]", macromark: "[a(#section,label=here)]"},
		{name: "external with label", namumark: "[[https://Example.COM/path|ext]]", macromark: "[ex(https://Example.COM/path,label=ext)]"},
		{name: "external configured host", namumark: "[[https://example.com/page|site]]", macromark: "[ex(https://example.com/page,label=site)]"},
		{name: "interwiki", namumark: "[[inter:wikipedia:Go|go]]", macromark: "[inter(inter:wikipedia:Go,label=go)]"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(db, "Self", test_case.namumark, "view", nil, 0, false)["data"].(string)
			macromark_data := macro.Macromark_new(db, map[string]string{"data": test_case.macromark, "doc_name": "Self"}, "html").Main().Data
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_link_same_document_class(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('Self', 'x')"); err != nil {
		t.Fatalf("seed self: %v", err)
	}

	namumark_data, _ := namumark.Render_namumark(db, "Self", "[[Self]]", "view", nil, 0, false)["data"].(string)
	macromark_data := macro.Macromark_new(db, map[string]string{"data": "[a(Self)]", "doc_name": "Self"}, "html").Main().Data
	if namumark_data != macromark_data {
		t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
	}
	if !strings.Contains(macromark_data, "opennamu_same_link") {
		t.Fatalf("same-document class missing: %q", macromark_data)
	}
}

func Test_namumark_macromark_link_escaping(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	result := macro.Macromark_new(db, map[string]string{"data": `[a(Target,label=<b>"x")]`, "doc_name": "Doc"}, "html").Main().Data
	if strings.Contains(result, "<b>") {
		t.Fatalf("label markup was not escaped: %q", result)
	}
	if !strings.Contains(result, "&lt;b&gt;") {
		t.Fatalf("label escaping missing: %q", result)
	}

	blocked := macro.Macromark_new(db, map[string]string{"data": `[ex(javascript:alert(1),label=x)]`, "doc_name": "Doc"}, "html").Main().Data
	if strings.Contains(blocked, "javascript:") {
		t.Fatalf("unsafe scheme reached the output: %q", blocked)
	}
}

func Test_namumark_macromark_folding_baseline(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('Target', 'x')"); err != nil {
		t.Fatalf("seed Target: %v", err)
	}

	for _, test_case := range []struct {
		name        string
		input       string
		render_type string
		want        string
	}{
		{
			name:  "title and body",
			input: "{{{#!folding title\nbody}}}",
			want:  `<details><summary>title</summary><div class="opennamu_folding">body</div></details>`,
		},
		{
			name:  "empty title falls back to test",
			input: "{{{#!folding\nbody}}}",
			want:  `<details><summary>test</summary><div class="opennamu_folding">body</div></details>`,
		},
		{
			name:  "multiline body keeps line breaks",
			input: "{{{#!folding 제목\nline1\nline2}}}",
			want:  `<details><summary>제목</summary><div class="opennamu_folding">line1<br>line2</div></details>`,
		},
		{
			name:  "link inside body",
			input: "{{{#!folding t\n[[Target]] link}}}",
			want:  `<details><summary>t</summary><div class="opennamu_folding"><a class=" " title="Target" href="/w/Target">Target</a> link</div></details>`,
		},
		{
			name:  "nested folding",
			input: "{{{#!folding outer\n{{{#!folding inner\nnested}}}}}}",
			want:  `<details><summary>outer</summary><div class="opennamu_folding"><details><summary>inner</summary><div class="opennamu_folding">nested</div></details></div></details>`,
		},
		{
			name:  "surrounding lines",
			input: "before\n{{{#!folding t\nbody}}}\nafter",
			want:  `before<br><details><summary>t</summary><div class="opennamu_folding">body</div></details><br>after`,
		},
		{
			name:  "title is escaped",
			input: "{{{#!folding <b>t</b>\nbody}}}",
			want:  `<details><summary>&lt;b&gt;t&lt;/b&gt;</summary><div class="opennamu_folding">body</div></details>`,
		},
		{
			name:        "limited render keeps the literal block",
			input:       "{{{#!folding title\nbody}}}",
			render_type: "thread",
			want:        "{{{#!folding title\nbody}}}",
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			render_type := test_case.render_type
			if render_type == "" {
				render_type = "view"
			}
			result := namumark.Render_namumark(db, "FoldDoc", test_case.input, render_type, nil, 0, false)
			got, ok := result["data"].(string)
			if !ok {
				t.Fatalf("rendered data has unexpected type: %T", result["data"])
			}
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_folding_collect_only(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	result := markup.Get_render_direct(db, "FoldDoc", "{{{#!folding t\n[[Target]]}}}", "namumark", "n", "backlink")
	got := result["data"]
	if !strings.Contains(got, "opennamu_render_complete") {
		t.Fatalf("backlink render data = %#v, want the render wrapper", got)
	}

	var count int
	if err := db.QueryRow("select count(*) from back where link = 'FoldDoc' and title = 'Target' and type = ''").Scan(&count); err != nil {
		t.Fatalf("query rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("link inside folding was not collected, rows = %d", count)
	}
}

func Test_namumark_macromark_folding_macro(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name      string
		macromark string
		want      string
	}{
		{
			name:      "title attribute",
			macromark: "[folding(body,title=제목)]",
			want:      `<details><summary>제목</summary><div class="opennamu_folding">body</div></details>`,
		},
		{
			name:      "missing title falls back to test",
			macromark: "[folding(body)]",
			want:      `<details><summary>test</summary><div class="opennamu_folding">body</div></details>`,
		},
		{
			name:      "title is escaped",
			macromark: `[folding(body,title=<b>"x")]`,
			want:      `<details><summary>&lt;b&gt;&quot;x&quot;</summary><div class="opennamu_folding">body</div></details>`,
		},
		{
			name:      "empty body",
			macromark: "[folding(,title=t)]",
			want:      `<details><summary>t</summary><div class="opennamu_folding"></div></details>`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			got := macro.Macromark_new(db, map[string]string{"data": test_case.macromark, "doc_name": "FoldMacro"}, "html").Main().Data
			if got != test_case.want {
				t.Fatalf("MacroMark output = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_folding_parity(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('Target', 'x')"); err != nil {
		t.Fatalf("seed Target: %v", err)
	}

	for _, test_case := range []struct {
		name      string
		namumark  string
		macromark string
	}{
		{
			name:      "plain body",
			namumark:  "{{{#!folding 제목\n본문}}}",
			macromark: "[folding(본문,title=제목)]",
		},
		{
			name:      "formatted body",
			namumark:  "{{{#!folding t\n'''bold''' body}}}",
			macromark: "[folding([b(bold)] body,title=t)]",
		},
		{
			name:      "link body",
			namumark:  "{{{#!folding t\n[[Target]]}}}",
			macromark: "[folding([a(Target)],title=t)]",
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(db, "FoldParity", test_case.namumark, "view", nil, 0, false)["data"].(string)
			macromark_data := macro.Macromark_new(db, map[string]string{"data": test_case.macromark, "doc_name": "FoldParity"}, "html").Main().Data
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_wiki_baseline(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('Target', 'x')"); err != nil {
		t.Fatalf("seed Target: %v", err)
	}

	for _, test_case := range []struct {
		name        string
		input       string
		render_type string
		settings    map[string]any
		want        string
	}{
		{
			name:  "no style",
			input: "{{{#!wiki\nbody}}}",
			want:  `<div style="">body</div>`,
		},
		{
			name:  "inline style",
			input: "{{{#!wiki style=\"color:red\"\nbody}}}",
			want:  `<div style="color:red">body</div>`,
		},
		{
			name:  "multiple declarations and lines",
			input: "{{{#!wiki style=\"background:blue;color:white\"\nline1\nline2}}}",
			want:  `<div style="background:blue;color:white">line1<br>line2</div>`,
		},
		{
			name:  "link inside",
			input: "{{{#!wiki\n[[Target]] link}}}",
			want:  `<div style=""><a class=" " title="Target" href="/w/Target">Target</a> link</div>`,
		},
		{
			name:  "nested wiki",
			input: "{{{#!wiki\na\n{{{#!wiki style=\"color:red\"\nb}}}\nc}}}",
			want:  `<div style="">a<br><div style="color:red">b</div><br>c</div>`,
		},
		{
			name:  "unsafe style is dropped",
			input: "{{{#!wiki style=\"color:javascript:alert(1)\"\nbad}}}",
			want:  `<div style="">bad</div>`,
		},
		{
			name:  "surrounding lines",
			input: "before\n{{{#!wiki\nbody}}}\nafter",
			want:  `before<br><div style="">body</div><br>after`,
		},
		{
			name:     "dark-style applies in dark mode",
			input:    "{{{#!wiki dark-style=\"color:#fff\"\ndark}}}",
			settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_darkmode": "1"}},
			want:     `<div style="color:#fff">dark</div>`,
		},
		{
			name:        "limited render keeps the literal block",
			input:       "{{{#!wiki\nbody}}}",
			render_type: "thread",
			want:        "{{{#!wiki\nbody}}}",
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			render_type := test_case.render_type
			if render_type == "" {
				render_type = "view"
			}
			result := namumark.Render_namumark(db, "WikiDoc", test_case.input, render_type, test_case.settings, 0, false)
			got, ok := result["data"].(string)
			if !ok {
				t.Fatalf("rendered data has unexpected type: %T", result["data"])
			}
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_wiki_collect_only(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	markup.Get_render_direct(db, "WikiDoc", "{{{#!wiki\n[[Target]]}}}", "namumark", "n", "backlink")
	var count int
	if err := db.QueryRow("select count(*) from back where link = 'WikiDoc' and title = 'Target' and type = ''").Scan(&count); err != nil {
		t.Fatalf("query rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("link inside wiki block was not collected, rows = %d", count)
	}
}

func Test_namumark_macromark_wiki_macro(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name      string
		macromark string
		want      string
	}{
		{
			name:      "style attribute",
			macromark: `[div(body,style=color:red)]`,
			want:      `<div style="color:red">body</div>`,
		},
		{
			name:      "missing style keeps empty attribute",
			macromark: `[div(body)]`,
			want:      `<div style="">body</div>`,
		},
		{
			name:      "unsafe style is filtered",
			macromark: `[div(body,style=background:url(https://evil.example/x))]`,
			want:      `<div style="">body</div>`,
		},
		{
			name:      "javascript style is filtered",
			macromark: `[div(body,style=color:javascript:alert(1))]`,
			want:      `<div style="">body</div>`,
		},
		{
			name:      "position tag is filtered",
			macromark: `[div(body,style=position:fixed)]`,
			want:      `<div style="">body</div>`,
		},
		{
			name:      "style quotes are stripped",
			macromark: `[div(body,style=color:"red")]`,
			want:      `<div style="color:red">body</div>`,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			got := macro.Macromark_new(db, map[string]string{"data": test_case.macromark, "doc_name": "WikiMacro"}, "html").Main().Data
			if got != test_case.want {
				t.Fatalf("MacroMark output = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_wiki_parity(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('Target', 'x')"); err != nil {
		t.Fatalf("seed Target: %v", err)
	}

	for _, test_case := range []struct {
		name      string
		namumark  string
		macromark string
	}{
		{
			name:      "plain body",
			namumark:  "{{{#!wiki\n본문}}}",
			macromark: "[div(본문)]",
		},
		{
			name:      "styled body",
			namumark:  "{{{#!wiki style=\"color:red\"\n본문}}}",
			macromark: "[div(본문,style=color:red)]",
		},
		{
			name:      "formatted and linked body",
			namumark:  "{{{#!wiki\n'''bold''' [[Target]]}}}",
			macromark: "[div([b(bold)] [a(Target)])]",
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(db, "WikiParity", test_case.namumark, "view", nil, 0, false)["data"].(string)
			macromark_data := macro.Macromark_new(db, map[string]string{"data": test_case.macromark, "doc_name": "WikiParity"}, "html").Main().Data
			if namumark_data != macromark_data {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", namumark_data, macromark_data)
			}
		})
	}
}

func Test_namumark_macromark_redirect_and_include_links(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('Target', 'x')"); err != nil {
		t.Fatalf("seed Target: %v", err)
	}
	if _, err := db.Exec("insert into html_filter (kind, html, plus, plus_t) values ('inter_wiki', 'wikipedia', 'https://en.wikipedia.org/wiki/', '')"); err != nil {
		t.Fatalf("seed interwiki: %v", err)
	}

	for _, test_case := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "internal redirect", input: "#redirect Target", want: `<a href="/w_from/Target">(GO)</a>`},
		{name: "external redirect", input: "#redirect https://example.com/x", want: `<a href="https://example.com/x">(GO)</a>`},
		{name: "interwiki redirect", input: "#redirect inter:wikipedia:Go", want: `<a href="https://en.wikipedia.org/wiki/Go">(GO)</a>`},
		{name: "missing include", input: "[include(MissingDoc)]", want: `<a class="opennamu_not_exist_link" href="/w/MissingDoc">(MissingDoc)</a>`},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			got, _ := namumark.Render_namumark(db, "Doc", test_case.input, "view", nil, 0, false)["data"].(string)
			if got != test_case.want {
				t.Fatalf("rendered data = %q, want %q", got, test_case.want)
			}
		})
	}
}

func Test_namumark_macromark_heading_close_uses_macro(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	got, _ := namumark.Render_namumark(db, "Doc", "= head =\ntext", "view", nil, 0, false)["data"].(string)
	want := `<br><details open class="opennamu_TOC" id="toc"><summary class="opennamu_TOC_title">목차</summary><br><span class="opennamu_TOC_list"><a href="#s-1">1. </a>head</span></details><br><details class="opennamu_heading_folding" open><summary><h1 id="head"><a href="#toc" id="s-1">1.</a> head <a href="/edit/Doc">✎</a></h1></summary><div class="opennamu_folding">text</div></details>`
	if got != want {
		t.Fatalf("rendered data = %q, want %q", got, want)
	}
}

func Test_namumark_macromark_footnote_modes_parity(t *testing.T) {
	normalize_prefix := regexp.MustCompile(`open_namu_fn_[0-9a-f]{12}`)
	for _, test_case := range []struct {
		name     string
		mode     string
		settings map[string]any
	}{
		{name: "default"},
		{name: "normal", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_footnote_set": "normal"}}},
		{name: "spread", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_footnote_set": "spread"}}},
		{name: "popup", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_footnote_set": "popup"}}},
		{name: "popover", settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_footnote_set": "popover"}}},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(nil, "FnMode", "x[* note] y", "view", test_case.settings, 0, false)["data"].(string)
			macromark_data := macro.Macromark_new(nil, map[string]string{"data": "x[ref(note)] y", "doc_name": "FnMode"}, "html", test_case.settings).Main().Data
			got := normalize_prefix.ReplaceAllString(namumark_data, "PREFIX")
			want := normalize_prefix.ReplaceAllString(macromark_data, "PREFIX")
			if got != want {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", got, want)
			}
		})
	}
}

func Test_namumark_macromark_footnote_mode_markup(t *testing.T) {
	for _, test_case := range []struct {
		name     string
		settings map[string]any
		contains []string
		excludes []string
	}{
		{
			name:     "default keeps anchor link",
			contains: []string{`href="#`, `<div class="opennamu_footnote">`},
			excludes: []string{"javascript:void(0)", "opennamu_popup_footnote"},
		},
		{
			name:     "spread",
			settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_footnote_set": "spread"}},
			contains: []string{`href="javascript:void(0);"`, `class="opennamu_spead_footnote"`, `style="display: none;"`},
			excludes: []string{"opennamu_popup_footnote", "onclick="},
		},
		{
			name:     "popup shares spread markup",
			settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_footnote_set": "popup"}},
			contains: []string{`class="opennamu_spead_footnote"`},
			excludes: []string{"opennamu_popup_footnote"},
		},
		{
			name:     "popover",
			settings: map[string]any{"__opennamu_skin_set": map[string]string{"main_css_footnote_set": "popover"}},
			contains: []string{"opennamu_do_footnote_popover(", "opennamu_popup_footnote", "_over", "undefined, 'open'"},
			excludes: []string{"opennamu_spead_footnote"},
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			got := macro.Macromark_new(nil, map[string]string{"data": "[ref(note)]", "doc_name": "FnModeMarkup"}, "html", test_case.settings).Main().Data
			for _, want := range test_case.contains {
				if !strings.Contains(got, want) {
					t.Fatalf("output %q missing %q", got, want)
				}
			}
			for _, exclude := range test_case.excludes {
				if strings.Contains(got, exclude) {
					t.Fatalf("output %q unexpectedly contains %q", got, exclude)
				}
			}
		})
	}
}

func Test_namumark_macromark_footnote_block_marker_parity(t *testing.T) {
	normalize_prefix := regexp.MustCompile(`open_namu_fn_[0-9a-f]{12}`)
	for _, test_case := range []struct {
		name      string
		namumark  string
		macromark string
	}{
		{name: "marker then trailing note", namumark: "a[* one] b[각주] c[* two]", macromark: "a[ref(one)] b[fnblock()] c[ref(two)]"},
		{name: "marker at end", namumark: "a[* one] b[각주]", macromark: "a[ref(one)] b[fnblock()]"},
		{name: "marker first", namumark: "[각주] a[* one]", macromark: "[fnblock()] a[ref(one)]"},
		{name: "two markers", namumark: "[각주] a[* one] b[각주] c[* two]", macromark: "[fnblock()] a[ref(one)] b[fnblock()] c[ref(two)]"},
		{name: "named footnote before marker", namumark: "a[*이름 one] b[*이름] c[각주]", macromark: "a[ref(one,name=이름)] b[ref(,name=이름)] c[fnblock()]"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			namumark_data, _ := namumark.Render_namumark(nil, "FnBlock", test_case.namumark, "view", nil, 0, false)["data"].(string)
			macromark_data := macro.Macromark_new(nil, map[string]string{"data": test_case.macromark, "doc_name": "FnBlock"}, "html").Main().Data
			got := normalize_prefix.ReplaceAllString(namumark_data, "PREFIX")
			want := normalize_prefix.ReplaceAllString(macromark_data, "PREFIX")
			if got != want {
				t.Fatalf("renderer outputs differ:\nNamumark: %q\nMacromark: %q", got, want)
			}
		})
	}
}

func Test_namumark_macromark_footnote_block_marker_ids(t *testing.T) {
	got := macro.Macromark_new(nil, map[string]string{"data": "a[ref(one)] b[fnblock()] c[ref(two)]", "doc_name": "FnBlockId"}, "html").Main().Data
	if strings.Contains(got, "OpenNamuFootnoteBlockMarker") {
		t.Fatalf("marker token leaked into output: %q", got)
	}
	if strings.Count(got, `<div class="opennamu_footnote">`) != 2 {
		t.Fatalf("expected two footnote blocks: %q", got)
	}
	if !strings.Contains(got, `rfn_3" href="#`) || strings.Contains(got, `rfn_2" href="#`) {
		t.Fatalf("marker did not consume a footnote number: %q", got)
	}
}

func Test_namumark_macromark_macro_alias_names(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('Target', 'x')"); err != nil {
		t.Fatalf("seed Target: %v", err)
	}
	if _, err := db.Exec("insert into html_filter (kind, html, plus, plus_t) values ('inter_wiki', 'wikipedia', 'https://en.wikipedia.org/wiki/', '')"); err != nil {
		t.Fatalf("seed interwiki: %v", err)
	}

	for _, test_case := range []struct {
		name       string
		short_form string
		long_form  string
	}{
		{name: "interwiki alias", short_form: "[inter(inter:wikipedia:Go,label=g)]", long_form: "[iw(inter:wikipedia:Go,label=g)]"},
		{name: "folding alias", short_form: "[folding(body,title=t)]", long_form: "[fold(body,title=t)]"},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			short_output := macro.Macromark_new(db, map[string]string{"data": test_case.short_form, "doc_name": "AliasDoc"}, "html").Main().Data
			long_output := macro.Macromark_new(db, map[string]string{"data": test_case.long_form, "doc_name": "AliasDoc"}, "html").Main().Data
			normalize_prefix := regexp.MustCompile(`open_namu_fn_[0-9a-f]{12}`)
			if normalize_prefix.ReplaceAllString(short_output, "PREFIX") != normalize_prefix.ReplaceAllString(long_output, "PREFIX") {
				t.Fatalf("alias outputs differ:\nshort: %q\nlong:  %q", short_output, long_output)
			}
		})
	}
}

func Test_namumark_macromark_macro_aliases_round_trip(t *testing.T) {
	if got := macro.Macromark_to_markdown_source("[iw(inter:wikipedia:Go,label=g)]"); got != "[iw(inter:wikipedia:Go,label=g)]" {
		t.Fatalf("alias round-trip = %q, want the call preserved", got)
	}
}

func Test_namumark_renderer_accepts_all_documents(t *testing.T) {

	for _, input := range []string{
		"'''bold'''", "[[Target]]", "* item", "||a||b||",
		"= heading =\ntext", "[include(Doc)]", "[[분류:Cat]]",
		"<script>alert(1)</script>", "text <b>raw</b>",
		"{{{#!html <b>x</b>}}}", "#redirect Doc", "#넘겨주기 Doc",
	} {
		rendered := markup.Get_render_direct(nil, "GateDoc", input, "namumark", "gate", "view")
		if _, ok := rendered["data"]; !ok {
			t.Fatalf("input %q did not render", input)
		}
	}
}

func Test_namumark_source_mode_never_exposes_raw_script(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, input := range []string{
		"<script>window.__source_mode_xss__ = true;</script>",
		"{{{#!html\n<script>window.__source_mode_xss__ = true;</script>\n}}}",
	} {
		rendered := markup.Get_render_direct(db, "SourceXss", input, "namumark_beta", "test", "view")["data"]
		if strings.Contains(rendered, "<script") {
			t.Fatalf("raw script leaked for %q: %q", input, rendered)
		}
		if !strings.Contains(rendered, "source_mode_xss") {
			t.Fatalf("script text was dropped for %q: %q", input, rendered)
		}
	}
}

func Test_namumark_source_mode_escapes_raw_html_text(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	for _, input := range []string{
		"<script>alert(1)</script>",
		"a<b>c</b>d",
		"<img src=x onerror=alert(1)>",
		"[[Target|<script>x</script>]]",
		"'''bold <x>'''",
		"* item <script>x</script>",
	} {
		rendered := markup.Get_render_direct(db, "Raw_"+tool.Sha224(input)[:8], input, "namumark_beta", "r", "normal")["data"]
		if strings.Contains(rendered, "<script") || strings.Contains(rendered, "<img") || strings.Contains(rendered, "<b>c</b>") {
			t.Fatalf("raw markup leaked for %q: %q", input, rendered)
		}
		if !strings.Contains(rendered, "&lt;") {
			t.Fatalf("expected escaped markup for %q: %q", input, rendered)
		}
	}
}
