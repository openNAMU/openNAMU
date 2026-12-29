package test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_base_path_handler_routes_prefix(t *testing.T) {
	seen := struct {
		called   bool
		method   string
		path     string
		query    string
		raw_path string
	}{}
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seen.called = true
		seen.method = request.Method
		seen.path = request.URL.Path
		seen.query = request.URL.RawQuery
		seen.raw_path = request.URL.RawPath
		writer.WriteHeader(http.StatusNoContent)
	})

	handler, err := route.Base_path_handler(next, "/wiki/")
	if err != nil {
		t.Fatalf("create base path handler: %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/wiki/w/Doc?x=1", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("prefixed request status = %d", recorder.Code)
	}
	if !seen.called || seen.path != "/w/Doc" || seen.query != "x=1" || seen.method != http.MethodGet || seen.raw_path != "" {
		t.Fatalf("prefixed request saw %+v", seen)
	}

	seen.called = false
	request = httptest.NewRequest(http.MethodGet, "/wiki", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusPermanentRedirect || recorder.Header().Get("Location") != "/wiki/" {
		t.Fatalf("base path root redirect = %d %q", recorder.Code, recorder.Header().Get("Location"))
	}
	if seen.called {
		t.Fatalf("base path root redirect reached next handler")
	}

	seen.called = false
	request = httptest.NewRequest(http.MethodGet, "/wiki/?x=1", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent || !seen.called || seen.path != "/" || seen.query != "x=1" {
		t.Fatalf("base path slash request = %d %+v", recorder.Code, seen)
	}

	seen.called = false
	request = httptest.NewRequest(http.MethodGet, "/wiki/w/"+url.PathEscape("포털"), nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent || !seen.called || seen.path != "/w/포털" || seen.raw_path != "" {
		t.Fatalf("encoded prefixed request = %d %+v", recorder.Code, seen)
	}

	for _, path := range []string{"/w/Doc", "/wikiX/w/Doc", "/wiki2"} {
		seen.called = false
		request = httptest.NewRequest(http.MethodGet, path, nil)
		recorder = httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusNotFound || seen.called {
			t.Fatalf("outside prefix %q = status %d called=%v", path, recorder.Code, seen.called)
		}
	}

	if _, err := route.Base_path_handler(next, "wiki"); err == nil {
		t.Fatalf("invalid base path accepted")
	}

	empty_handler, err := route.Base_path_handler(next, "")
	if err != nil {
		t.Fatalf("empty base path handler: %v", err)
	}
	seen.called = false
	request = httptest.NewRequest(http.MethodPost, "/w/Doc", strings.NewReader("x=1"))
	recorder = httptest.NewRecorder()
	empty_handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent || !seen.called || seen.path != "/w/Doc" || seen.method != http.MethodPost {
		t.Fatalf("empty base path request = %d %+v", recorder.Code, seen)
	}
	body, _ := io.ReadAll(request.Body)
	if string(body) != "x=1" {
		t.Fatalf("empty base path body changed: %q", body)
	}

	if got := tool.Get_base_path(); got != "" {
		t.Fatalf("handler test changed global base path to %q", got)
	}
}
