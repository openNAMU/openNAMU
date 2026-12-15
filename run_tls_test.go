package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/acme/autocert"
	"golang.org/x/net/idna"
	"opennamu/route/tool"
)

func Test_Start_servers_invalid_mode(t *testing.T) {
	t.Setenv("NAMU_TLS_MODE", "atuo")

	err := Start_servers(http.NewServeMux(), "0.0.0.0", nil)
	if err == nil {
		t.Fatalf("Start_servers(%q) should return an error for invalid mode, got nil", "atuo")
	}

	msg := err.Error()
	for _, sub := range []string{"invalid TLS mode", "atuo", "off, file, auto"} {
		if !strings.Contains(msg, sub) {
			t.Fatalf("error message %q must contain %q", msg, sub)
		}
	}

	if !tool.Is_valid_tls_mode(tool.TLS_mode()) {

	}
}

func Test_Autocert_host_whitelist_exact(t *testing.T) {
	policy := autocert.HostWhitelist("example.com", "www.example.com")

	assertMatch := func(host string, wantAllowed bool) {
		norm, err := idna.Lookup.ToASCII(host)
		if err != nil {
			t.Fatalf("ToASCII(%q) error: %v", host, err)
		}
		got := policy(context.Background(), norm) == nil
		if got != wantAllowed {
			t.Fatalf("normalized %q: match=%v, want=%v (autocert.HostWhitelist)", host, got, wantAllowed)
		}
	}

	assertMatch("example.com", true)
	assertMatch("www.example.com", true)
	assertMatch("Example.COM", true)
	assertMatch("EXAMPLE.COM", true)

	assertMatch("api.example.com", false)
	assertMatch("x.example.com", false)
	assertMatch("example.com.evil.com", false)
}

func Test_Start_servers_valid_gate(t *testing.T) {
	for _, m := range []string{"off", "file", "auto"} {
		t.Setenv("NAMU_TLS_MODE", m)
		if !tool.Is_valid_tls_mode(tool.TLS_mode()) {
			t.Fatalf("mode %q should be valid (TLS_mode=%q)", m, tool.TLS_mode())
		}
	}

	t.Setenv("NAMU_TLS_MODE", "atuo")
	if tool.Is_valid_tls_mode(tool.TLS_mode()) {
		t.Fatalf("mode should be treated as invalid; Start_servers must not open a listener for it")
	}
}

func Test_Autocert_HTTPHandler_redirect(t *testing.T) {
	manager := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist("example.com")}
	handler := manager.HTTPHandler(nil)

	req := httptest.NewRequest(http.MethodGet, "http://example.com/test?a=1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("HTTPHandler redirect status = %d, want 302; Location=%q", rec.Code, rec.Header().Get("Location"))
	}
	loc := rec.Header().Get("Location")
	if loc != "https://example.com/test?a=1" {
		t.Fatalf("redirect Location = %q, want https://example.com/test?a=1", loc)
	}

	ch := httptest.NewRequest(http.MethodGet, "http://example.com/.well-known/acme-challenge/abc", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, ch)
	if rec2.Code == http.StatusOK {
		t.Fatalf("ACME challenge path should not succeed in-unit (no live issuer); got %d", rec2.Code)
	}
}
