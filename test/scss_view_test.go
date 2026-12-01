package test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"opennamu/route"
	"opennamu/route/tool"
)

func setup_scss_views(t *testing.T) {
	t.Helper()

	old_dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	work_dir := t.TempDir()
	if err := os.Chdir(work_dir); err != nil {
		t.Fatalf("change working directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(old_dir); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})
}

func write_scss_view(t *testing.T, view_path string, content string) string {
	t.Helper()

	file_path := filepath.Join("views", filepath.FromSlash(view_path))
	if err := os.MkdirAll(filepath.Dir(file_path), 0755); err != nil {
		t.Fatalf("create view directory: %v", err)
	}
	if err := os.WriteFile(file_path, []byte(content), 0644); err != nil {
		t.Fatalf("write view file: %v", err)
	}
	return file_path
}

func Test_Scss_compile_and_import_cache(t *testing.T) {
	setup_scss_views(t)

	write_scss_view(t, "scss_compile_test/css/_vars.scss", "$accent: #3498db;\n")
	write_scss_view(t, "scss_compile_test/css/main.scss", `@use "sass:math";
@use "vars";

@mixin card($color) {
  border: 1px solid $color;
}

.btn {
  color: vars.$accent;
  padding: math.div(10px, 2);
  &:hover { color: darken(vars.$accent, 10%); }
  @include card(vars.$accent);
}
`)

	css, err := tool.Scss_compile_view("scss_compile_test/css/main.scss")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !strings.Contains(string(css), "#3498db") || !strings.Contains(string(css), "5px") || !strings.Contains(string(css), "border: 1px solid") {
		t.Fatalf("compiled CSS = %q, want the variable colour, computed padding, and mixin output", css)
	}

	cached, ok := tool.Scss_cached_css("scss_compile_test/css/main.scss")
	if !ok || string(cached) != string(css) {
		t.Fatalf("cached CSS = %q (ok=%v), want the first compile", cached, ok)
	}

	// Changing an imported partial must invalidate the cache even when the entry
	// stylesheet itself is untouched.
	partial_path := write_scss_view(t, "scss_compile_test/css/_vars.scss", "$accent: #123456;\n")
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(partial_path, future, future); err != nil {
		t.Fatalf("touch partial: %v", err)
	}

	updated, ok := tool.Scss_cached_css("scss_compile_test/css/main.scss")
	if !ok {
		t.Fatal("cache did not return updated CSS")
	}
	if !strings.Contains(string(updated), "#123456") {
		t.Fatalf("updated CSS = %q, want the changed partial colour", updated)
	}
	if strings.Contains(string(updated), "#3498db") {
		t.Fatalf("updated CSS = %q, still contains the old colour", updated)
	}
}

func Test_Scss_sandbox_rejects_escapes(t *testing.T) {
	setup_scss_views(t)

	write_scss_view(t, "outside.scss", "$outside: red;\n")

	test_cases := []struct {
		name    string
		source  string
		prepare func(t *testing.T)
	}{
		{
			name:   "parent directory import",
			source: `@use "../../outside"; .a { color: red; }`,
		},
		{
			name:   "absolute import",
			source: `@use "/etc/passwd"; .a { color: red; }`,
		},
		{
			name:   "remote import",
			source: `@use "https://example.com/style"; .a { color: red; }`,
		},
		{
			name:   "symlink escape",
			source: `@use "symlink"; .a { color: red; }`,
			prepare: func(t *testing.T) {
				link_path := filepath.Join("views", "scss_escape_test", "css", "symlink.scss")
				if err := os.Symlink("../../outside.scss", link_path); err != nil {
					t.Skipf("symlink is not available: %v", err)
				}
			},
		},
	}

	for index, test_case := range test_cases {
		t.Run(test_case.name, func(t *testing.T) {
			view_path := "scss_escape_test/css/main" + string(rune('a'+index)) + ".scss"
			write_scss_view(t, view_path, test_case.source)
			if test_case.prepare != nil {
				test_case.prepare(t)
			}
			if _, err := tool.Scss_compile_view(view_path); err == nil {
				t.Fatalf("compile %q succeeded, want an import sandbox error", test_case.source)
			}
		})
	}
}

func Test_Scss_precompile_and_css_precedence(t *testing.T) {
	setup_scss_views(t)

	write_scss_view(t, "scss_precompile_test/css/_partial.scss", "$unused: red;\n")
	write_scss_view(t, "scss_precompile_test/css/main.scss", ".main { color: red; }\n")
	write_scss_view(t, "scss_precompile_test/css/with_css.scss", ".scss { color: blue; }\n")
	write_scss_view(t, "scss_precompile_test/css/with_css.css", "/* plain css */\n")

	compiled, compile_errors := tool.Scss_precompile_views()
	if len(compile_errors) != 0 {
		t.Fatalf("precompile errors = %v", compile_errors)
	}
	if compiled != 1 {
		t.Fatalf("precompiled = %d, want only main.scss", compiled)
	}
	if css, ok := tool.Scss_cached_css("scss_precompile_test/css/main.scss"); !ok || !strings.Contains(string(css), ".main") {
		t.Fatalf("precompiled CSS = %q (ok=%v)", css, ok)
	}

	fallback, ok := tool.Scss_css_fallback("scss_precompile_test/css/main.css")
	if !ok || fallback != "scss_precompile_test/css/main.scss" {
		t.Fatalf("fallback = (%q, %v), want main.scss", fallback, ok)
	}
}

func Test_View_view_file_serves_scss(t *testing.T) {
	setup_scss_views(t)

	write_scss_view(t, "scss_view_test/css/main.scss", ".compiled { color: red; }\n")
	write_scss_view(t, "scss_view_test/css/plain.scss", ".ignored { color: blue; }\n")
	write_scss_view(t, "scss_view_test/css/plain.css", "/* plain css */\n")

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/views/*name", route.View_view_file)

	request := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}

	response := request("/views/scss_view_test/css/main.css")
	if response.Code != http.StatusOK {
		t.Fatalf("main.css status = %d, want 200", response.Code)
	}
	if content_type := response.Header().Get("Content-Type"); content_type != "text/css; charset=utf-8" {
		t.Fatalf("main.css Content-Type = %q", content_type)
	}
	if !strings.Contains(response.Body.String(), ".compiled") {
		t.Fatalf("main.css body = %q, want compiled CSS", response.Body.String())
	}

	response = request("/views/scss_view_test/css/main.css.cache_v4")
	if cache_control := response.Header().Get("Cache-Control"); cache_control != "public, max-age=31536000, immutable" {
		t.Fatalf("cache header = %q", cache_control)
	}
	if !strings.Contains(response.Body.String(), ".compiled") {
		t.Fatalf("cache_v4 body = %q, want compiled CSS", response.Body.String())
	}

	response = request("/views/scss_view_test/css/main.scss")
	if response.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatalf("main.scss Content-Type = %q, want CSS", response.Header().Get("Content-Type"))
	}
	if !strings.Contains(response.Body.String(), ".compiled") || strings.Contains(response.Body.String(), "@use") {
		t.Fatalf("main.scss body = %q, want compiled CSS only", response.Body.String())
	}

	response = request("/views/scss_view_test/css/plain.css")
	if response.Body.String() != "/* plain css */\n" {
		t.Fatalf("plain.css body = %q, want the existing CSS file", response.Body.String())
	}

	response = request("/views/scss_view_test/css/missing.css")
	if response.Code != http.StatusOK || response.Body.String() != "" {
		t.Fatalf("missing.css = (%d, %q), want empty 200", response.Code, response.Body.String())
	}
}

func Test_Scss_error_retry_after_source_change(t *testing.T) {
	setup_scss_views(t)

	view_path := "scss_error_test/css/main.scss"
	write_scss_view(t, view_path, `@use "does-not-exist"; .a { color: red; }`)
	if _, ok := tool.Scss_cached_css(view_path); ok {
		t.Fatal("broken SCSS unexpectedly compiled")
	}

	// A fixed source must be retried immediately, not after the error TTL.
	file_path := write_scss_view(t, view_path, `.a { color: red; }`)
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(file_path, future, future); err != nil {
		t.Fatalf("touch fixed source: %v", err)
	}
	css, ok := tool.Scss_cached_css(view_path)
	if !ok || !strings.Contains(string(css), ".a") {
		t.Fatalf("fixed SCSS = %q (ok=%v), want compiled CSS", css, ok)
	}
}
