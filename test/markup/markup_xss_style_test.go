package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Test_markup_style_injection_is_filtered locks the style filtering that keeps
// documents from injecting CSS declarations (external fetches, fixed overlays)
// through table/cell/wiki style attributes or the #!html sanitizer.
func Test_markup_style_injection_is_filtered(t *testing.T) {
	db := Setup_namumark_db(t)
	defer tool.DB_close(db)

	render := func(markup_name string, source string) string {
		t.Helper()
		return markup.Get_render_direct_with_requester(db, "StyleDoc", source, markup_name, "test", "view", map[string]any{}, "1.2.3.4")["data"]
	}

	cases := []struct {
		name    string
		markup  string
		source  string
		want    []string
		notWant []string
	}{
		{
			name:    "table style url is dropped",
			markup:  "macromark",
			source:  "[table([tr([td(x)])],style=background:url(https://evil.test/p))]",
			notWant: []string{"url(", "evil.test"},
		},
		{
			name:    "cell style url is dropped",
			markup:  "macromark",
			source:  "[table([tr([td(x,style=background:url(https://evil.test/p))])])]",
			notWant: []string{"url(", "evil.test"},
		},
		{
			name:    "wrapper position is dropped",
			markup:  "macromark",
			source:  "[table([tr([td(x)])],wrapper_style=position:fixed)]",
			notWant: []string{"position:", "fixed"},
		},
		{
			name:    "css image-set is dropped",
			markup:  "macromark",
			source:  "[table([tr([td(x)])],style=background-image:image-set(https://evil.test/a))]",
			notWant: []string{"image-set", "evil.test"},
		},
		{
			name:    "wiki style image-set is dropped",
			markup:  "namumark",
			source:  "{{{#!wiki style=\"background-image:image-set(https://evil.test/x)\"\nx}}}",
			notWant: []string{"image-set", "evil.test"},
		},
		{
			name:    "html style image-set is dropped",
			markup:  "namumark",
			source:  "{{{#!html <div style=\"background-image:image-set(https://evil.test/x)\">x</div>}}}",
			notWant: []string{"image-set", "evil.test"},
		},
		{
			name:    "tablebgcolor declaration injection is dropped",
			markup:  "namumark",
			source:  "||<tablebgcolor=red;position:fixed> a ||",
			notWant: []string{"position:", "fixed"},
		},
		{
			name:   "tablebgcolor light channel still applies",
			markup: "namumark",
			source: "||<tablebgcolor=#f00,#000> a ||",
			want:   []string{"background:#f00;"},
		},
		{
			name:   "documented wiki styles survive",
			markup: "namumark",
			source: "{{{#!wiki style=\"image-rendering: pixelated; background-image: linear-gradient(to right,#f00,#0f0)\"\nx}}}",
			want:   []string{"image-rendering: pixelated", "linear-gradient"},
		},
		{
			name:   "html styles survive when safe",
			markup: "namumark",
			source: "{{{#!html <div style=\"background:red;color:blue\">x</div>}}}",
			want:   []string{"background:red", "color:blue"},
		},
		{
			name:    "html script tag is dropped",
			markup:  "namumark",
			source:  "{{{#!html <img src=x onerror=alert(1)>}}}",
			notWant: []string{"<script", "<img", "onerror"},
		},
		{
			name:    "html javascript href is emptied",
			markup:  "namumark",
			source:  "{{{#!html <a href=\"javascript:alert(1)\">x</a>}}}",
			want:    []string{`href=""`},
			notWant: []string{"javascript:alert"},
		},
		{
			name:    "html iframe is limited to embed hosts",
			markup:  "namumark",
			source:  "{{{#!html <iframe src=\"https://evil.test/x\"></iframe>}}}",
			notWant: []string{"<iframe", "evil.test"},
		},
		{
			name:    "markdown raw html is escaped",
			markup:  "markdown",
			source:  "<img src=x onerror=alert(1)>",
			notWant: []string{"<img"},
		},
		{
			name:    "macro class attribute cannot break out",
			markup:  "macromark",
			source:  "[div(x, class=\"a\\\" onmouseover=\\\"alert(1)\")]",
			notWant: []string{` onmouseover="alert`},
		},
	}

	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			html := render(test_case.markup, test_case.source)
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
