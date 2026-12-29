package test

import (
	"testing"

	"opennamu/route/tool"
)

func Test_normalize_base_path(t *testing.T) {
	cases := []struct {
		input string
		want  string
		ok    bool
	}{
		{input: "", want: "", ok: true},
		{input: "/", want: "", ok: true},
		{input: "/wiki", want: "/wiki", ok: true},
		{input: "/wiki/", want: "/wiki", ok: true},
		{input: "/wiki/v2/", want: "/wiki/v2", ok: true},
		{input: "wiki", ok: false},
		{input: "//wiki", ok: false},
		{input: "/wiki//v2", ok: false},
		{input: "/wiki/../v2", ok: false},
		{input: "/./wiki", ok: false},
		{input: "/wiki?x=1", ok: false},
		{input: "/wiki#x", ok: false},
		{input: "/wiki x", ok: false},
		{input: "/wiki\\x", ok: false},
		{input: "/wiki\x00", ok: false},
		{input: "/wiki%20x", ok: false},
		{input: "/wiki\"x", ok: false},
		{input: "/wiki<x>", ok: false},
		{input: "/위키", ok: false},
	}
	for _, test_case := range cases {
		got, err := tool.Normalize_base_path(test_case.input)
		if test_case.ok && (err != nil || got != test_case.want) {
			t.Fatalf("Normalize_base_path(%q) = %q, %v; want %q", test_case.input, got, err, test_case.want)
		}
		if !test_case.ok && err == nil {
			t.Fatalf("Normalize_base_path(%q) = %q, nil; want error", test_case.input, got)
		}
	}
}

func Test_base_path_helpers(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})

	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}
	if got := tool.Get_base_path(); got != "/wiki" {
		t.Fatalf("base path = %q", got)
	}
	if got := tool.Base_cookie_path(); got != "/wiki" {
		t.Fatalf("cookie path = %q", got)
	}
	if err := tool.Set_base_path("invalid"); err == nil {
		t.Fatalf("invalid base path accepted")
	}
	if got := tool.Get_base_path(); got != "/wiki" {
		t.Fatalf("invalid set changed base path to %q", got)
	}

	cases := []struct {
		input string
		want  string
	}{
		{input: "/w/Doc", want: "/wiki/w/Doc"},
		{input: "/", want: "/wiki/"},
		{input: "/?a=1#b", want: "/wiki/?a=1#b"},
		{input: "/wiki/w/Doc", want: "/wiki/w/Doc"},
		{input: "/wiki?x=1", want: "/wiki?x=1"},
		{input: "/wiki2/Doc", want: "/wiki/wiki2/Doc"},
		{input: "//example.com/x", want: "//example.com/x"},
		{input: "https://example.com/x", want: "https://example.com/x"},
		{input: "mailto:user@example.com", want: "mailto:user@example.com"},
		{input: "#anchor", want: "#anchor"},
		{input: "", want: ""},
	}
	for _, test_case := range cases {
		if got := tool.Url_with_base_path(test_case.input); got != test_case.want {
			t.Fatalf("Url_with_base_path(%q) = %q, want %q", test_case.input, got, test_case.want)
		}
	}

	if err := tool.Set_base_path(""); err != nil {
		t.Fatalf("clear base path: %v", err)
	}
	if got := tool.Url_with_base_path("/w/Doc"); got != "/w/Doc" {
		t.Fatalf("empty base path url = %q", got)
	}
	if got := tool.Base_cookie_path(); got != "/" {
		t.Fatalf("empty base cookie path = %q", got)
	}
}
