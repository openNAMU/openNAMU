package test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opennamu/route/tool"
)

func Test_TLS_setting_priority(t *testing.T) {
	t.Setenv("NAMU_TLS_FOO", "")
	if got := tool.TLS_setting("foo", "def"); got != "def" {
		t.Fatalf("empty env should use default, got %q", got)
	}

	t.Setenv("NAMU_TLS_FOO", "from-env")
	if got := tool.TLS_setting("foo", "def"); got != "from-env" {
		t.Fatalf("env value not used, got %q", got)
	}
}

func Test_TLS_mode_normalization(t *testing.T) {
	cases := map[string]string{
		"":      "off",
		"AUTO":  "auto",
		" Off ": "off",
	}

	for input, want := range cases {
		t.Setenv("NAMU_TLS_MODE", input)
		if got := tool.TLS_mode(); got != want {
			t.Fatalf("TLS_mode(%q) = %q, want %q", input, got, want)
		}
	}
}

func Test_IsValid_tls_mode(t *testing.T) {
	valids, invalids := []string{"off", "file", "auto"}, []string{"weird", "HTTP"}
	for _, v := range valids {
		if !tool.Is_valid_tls_mode(v) {
			t.Fatalf("IsValid_tls_mode(%q) = false, want true", v)
		}
	}
	for _, v := range invalids {
		if tool.Is_valid_tls_mode(v) {
			t.Fatalf("IsValid_tls_mode(%q) = true, want false", v)
		}
	}
}

func Test_TLS_bind_addr(t *testing.T) {
	cases := []struct {
		mode   string
		cli    []string
		expect string
	}{
		{"off", nil, "0.0.0.0:3000"},
		{"file", nil, "0.0.0.0:443"},
		{"off", []string{"8080"}, "0.0.0.0:8080"},
		{"file", []string{"8443"}, "0.0.0.0:8443"},
		{"off", []string{"--localhost"}, "0.0.0.0:3000"},
	}

	for _, c := range cases {
		if got := tool.TLS_bind_addr(c.mode, "0.0.0.0", c.cli); got != c.expect {
			t.Fatalf("TLS_bind_addr(%q,%v) = %q, want %q", c.mode, c.cli, got, c.expect)
		}
	}
}

func Test_TLS_has_positional_override(t *testing.T) {
	cases := map[string]bool{
		"--localhost": false,
		"dev":         false,
		"":            true,
		"8080":        true,
	}

	for arg, want := range cases {
		if got := tool.TLS_has_positional_override(arg); got != want {
			t.Fatalf("TLS_has_positional_override(%q) = %v, want %v", arg, got, want)
		}
	}
}

func Test_Split_tls_domain(t *testing.T) {
	got := tool.Split_tls_domain("a.com, b.com ,,c.com")
	want := []string{"a.com", "b.com", "c.com"}
	if len(got) != len(want) {
		t.Fatalf("Split_tls_domain len = %d, want %d (got %v)", len(got), len(want), got)
	}

	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("Split_tls_domain[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	if got := tool.Split_tls_domain(""); len(got) != 0 {
		t.Fatalf("empty domain list should be empty, got %v", got)
	}

	got = tool.Split_tls_domain("example.com,www.example.com")
	want = []string{"example.com", "www.example.com"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("Split_tls_domain subdomain entries not preserved: %v", got)
	}
}

func Test_TLS_mode_env_priority_and_default(t *testing.T) {

	t.Setenv("NAMU_TLS_MODE", "")
	if got := tool.TLS_mode(); got != "off" {
		t.Fatalf("unset/empty NAMU_TLS_MODE should fall back to set.json/default (off), got %q", got)
	}

	for _, v := range []string{"file", "auto", "OFF"} {
		t.Setenv("NAMU_TLS_MODE", v)
		if got := tool.TLS_mode(); strings.ToLower(got) != strings.ToLower(v) {
			t.Fatalf("explicit NAMU_TLS_MODE=%q should win, got %q (default)", v, got)
		}
	}

	if !tool.Is_valid_tls_mode("") || !tool.Is_valid_tls_mode("off") || !tool.Is_valid_tls_mode("file") || !tool.Is_valid_tls_mode("auto") {
		t.Fatalf("empty/off/file/auto must be valid modes")
	}
	if tool.Is_valid_tls_mode("atuo") {
		t.Fatalf("'atuo' must be invalid so Start_servers returns an error instead of opening a listener")
	}
}

func Test_TLS_setting_fallback_semantics(t *testing.T) {
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd: %v", err)
	}
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("MkdirAll data dir: %v", err)
	}
	setPath := filepath.Join(dataDir, "set.json")

	if err := os.Chdir(dir); err != nil {
		t.Fatalf("os.Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWd) })

	writeSet := func(content string) {
		if content == "" {
			_ = os.Remove(setPath)
		} else {
			_ = os.WriteFile(setPath, []byte(content), 0o644)
		}
	}

	run := func(setContent, envValue string) string {
		writeSet(setContent)
		if envValue != "<unset>" {
			os.Setenv("NAMU_TLS_MODE", envValue)
		} else {
			os.Unsetenv("NAMU_TLS_MODE")
		}
		return tool.TLS_setting("mode", "off")
	}

	cases := []struct {
		name string
		set  string
		env  string
		want string
	}{
		{"set.json no key + env unset -> off", `{}`, "<unset>", "off"},
		{"set.json no key + env empty -> off (empty falls back to set.json/default)", ``, "", "off"},
		{"set.json mode=auto + env unset -> auto", `{"mode":"auto"}`, "<unset>", "auto"},
		{"set.json mode=auto + env empty -> auto (empty falls back to set.json)", `{"mode":"auto"}`, "", "auto"},
		{"set.json mode=auto + env off -> off (non-empty env beats both set.json and default)", `{"mode":"auto"}`, "off", "off"},
		{"set.json mode=off + env unset -> off", `{"mode":"off"}`, "<unset>", "off"},
	}

	for _, c := range cases {
		if got := run(c.set, c.env); got != c.want {
			t.Fatalf("case %q: TLS_setting(mode) = %q, want %q (set=%q env=%q)", c.name, got, c.want, c.set, c.env)
		}
	}

	if got := run("", "<unset>"); got != "off" {
		t.Fatalf("non-present mode should be default off, got %q", got)
	}
	if got := run(`{"mode":"auto"}`, "file"); got != "file" {
		t.Fatalf("explicit env file must beat set.json auto, got %q", got)
	}
}
