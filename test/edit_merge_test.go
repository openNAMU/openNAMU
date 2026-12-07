package test

import (
	"strings"
	"testing"

	"opennamu/route/tool"
)

func Test_Edit_merge_lines(t *testing.T) {
	cases := []struct {
		name    string
		base    string
		current string
		mine    string
		want    string
		want_ok bool
	}{
		{
			name:    "separated changes",
			base:    "a\nb\nc\nd",
			current: "a\nB\nc\nd",
			mine:    "a\nb\nc\nD",
			want:    "a\nB\nc\nD",
			want_ok: true,
		},
		{
			name:    "same line conflict",
			base:    "a\nb\nc",
			current: "a\nB1\nc",
			mine:    "a\nB2\nc",
			want_ok: false,
		},
		{
			name:    "touching changes conflict",
			base:    "a\nb\nc",
			current: "a\nB\nc",
			mine:    "a\nb\nC",
			want_ok: false,
		},
		{
			name:    "identical changes merge once",
			base:    "a\nb\nc",
			current: "a\nB\nc",
			mine:    "a\nB\nc",
			want:    "a\nB\nc",
			want_ok: true,
		},
		{
			name:    "insert at different points",
			base:    "a\nb",
			current: "a\nX\nb",
			mine:    "a\nb\nY",
			want:    "a\nX\nb\nY",
			want_ok: true,
		},
		{
			name:    "insert at same point conflict",
			base:    "a\nb",
			current: "a\nX\nb",
			mine:    "a\nY\nb",
			want_ok: false,
		},
		{
			name:    "delete and edit elsewhere",
			base:    "a\nb\nc\nd",
			current: "a\nc\nd",
			mine:    "a\nb\nc\nD",
			want:    "a\nc\nD",
			want_ok: true,
		},
		{
			name:    "empty base conflict",
			base:    "",
			current: "x",
			mine:    "y",
			want_ok: false,
		},
		{
			name:    "trailing newline preserved",
			base:    "a\nb\n",
			current: "a\nB\n",
			mine:    "a\nb\nc\n",
			want_ok: false,
		},
		{
			name:    "current equals base returns mine",
			base:    "a\nb",
			current: "a\nb",
			mine:    "a\nB",
			want:    "a\nB",
			want_ok: true,
		},
		{
			name:    "mine equals base returns current",
			base:    "a\nb",
			current: "a\nB",
			mine:    "a\nb",
			want:    "a\nB",
			want_ok: true,
		},
		{
			name:    "crlf normalized",
			base:    "a\r\nb\r\nc",
			current: "a\r\nB\r\nc",
			mine:    "a\r\nb\r\nC",
			want_ok: false, // adjacent changes
		},
	}

	for _, test_case := range cases {
		t.Run(test_case.name, func(t *testing.T) {
			got, ok := tool.Edit_merge_lines(test_case.base, test_case.current, test_case.mine)
			if ok != test_case.want_ok {
				t.Fatalf("ok = %v, want %v (got %q)", ok, test_case.want_ok, got)
			}
			if ok && !strings.EqualFold(got, test_case.want) && got != test_case.want {
				t.Fatalf("merged = %q, want %q", got, test_case.want)
			}
		})
	}
}
