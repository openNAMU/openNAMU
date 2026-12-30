package test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_ollama_url_setting_helpers(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	if got := route.Get_ollama_url(db); got != "http://127.0.0.1:11434" {
		t.Fatalf("default ollama url = %q", got)
	}
	if got := route.Get_openrouter_url(db); got != "https://openrouter.ai/api/v1" {
		t.Fatalf("default openrouter url = %q", got)
	}

	if _, err := db.Exec("insert into other (name, data, coverage) values ('ollama_url', ?, '')", "  http://192.168.0.10:11434/  "); err != nil {
		t.Fatalf("seed ollama url: %v", err)
	}
	if got := route.Get_ollama_url(db); got != "http://192.168.0.10:11434" {
		t.Fatalf("configured ollama url = %q", got)
	}
	if _, err := db.Exec("update other set data = 'not a url' where name = 'ollama_url'"); err != nil {
		t.Fatalf("set invalid ollama url: %v", err)
	}
	if got := route.Get_ollama_url(db); got != "http://127.0.0.1:11434" {
		t.Fatalf("invalid ollama url did not fall back to default: %q", got)
	}
	if _, err := db.Exec("insert into other (name, data, coverage) values ('openrouter_url', ?, '')", " https://api.example.com/v1/ "); err != nil {
		t.Fatalf("seed openrouter url: %v", err)
	}
	if got := route.Get_openrouter_url(db); got != "https://api.example.com/v1" {
		t.Fatalf("configured openrouter url = %q", got)
	}
	if _, err := db.Exec("update other set data = 'ftp://api.example.com' where name = 'openrouter_url'"); err != nil {
		t.Fatalf("set invalid openrouter url: %v", err)
	}
	if got := route.Get_openrouter_url(db); got != "https://openrouter.ai/api/v1" {
		t.Fatalf("invalid openrouter url did not fall back to default: %q", got)
	}

	for _, test_case := range []struct {
		input string
		want  string
		ok    bool
	}{
		{"", "", true},
		{"  http://127.0.0.1:11434/  ", "http://127.0.0.1:11434", true},
		{"https://ollama.example.com/base/", "https://ollama.example.com/base", true},
		{"http://[::1]:11434/", "http://[::1]:11434", true},
		{"ftp://ollama.example.com", "", false},
		{"http://", "", false},
		{"http://user:pass@ollama.example.com", "", false},
		{"http://ollama.example.com?x=1", "", false},
		{"http://ollama.example.com#frag", "", false},
		{"ollama.example.com:11434", "", false},
	} {
		got, ok := route.Normalize_ollama_url(test_case.input)
		if got != test_case.want || ok != test_case.ok {
			t.Fatalf("Normalize_ollama_url(%q) = %q, %v; want %q, %v", test_case.input, got, ok, test_case.want, test_case.ok)
		}
	}
}

func Test_Api_ai_stream_uses_external_ollama_url(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	observed := map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&observed); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("{\"response\":\"hello \",\"done\":false}\n{\"response\":\"world\",\"done\":true}\n"))
	}))
	defer server.Close()

	for _, item := range [][]any{
		{"ai_enable", "1"},
		{"ai_provider", "ollama"},
		{"ai_model", "test-model"},
		{"ollama_url", " " + server.URL + "/ "},
	} {
		if _, err := db.Exec("insert into other (name, data, coverage) values (?, ?, '')", item[0], item[1]); err != nil {
			t.Fatalf("seed %v: %v", item[0], err)
		}
	}

	answer, err := route.Api_ai_stream(db, "", "test prompt")
	if err != nil {
		t.Fatalf("Api_ai_stream error = %v", err)
	}
	if answer != "hello world" {
		t.Fatalf("answer = %q, want hello world", answer)
	}
	if observed["model"] != "test-model" || observed["prompt"] != "test prompt" || observed["stream"] != true {
		t.Fatalf("ollama request = %#v", observed)
	}
}

func Test_Api_category_suggest_ai_uses_external_ollama_url(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	Category_suggest_seed(db, t, "Target", "target document")
	Category_suggest_seed(db, t, "RelatedA", "related a", "category:역사")
	for _, item := range [][]any{
		{"ai_enable", "1"},
		{"ollama_url", ""},
	} {
		if _, err := db.Exec("insert into other (name, data, coverage) values (?, ?, '')", item[0], item[1]); err != nil {
			t.Fatalf("seed %v: %v", item[0], err)
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"response": `{"categories":["역사"]}`})
	}))
	defer server.Close()
	if _, err := db.Exec("update other set data = ? where name = 'ollama_url'", server.URL+"/"); err != nil {
		t.Fatalf("set ollama url: %v", err)
	}

	out, api_err := route.Api_category_suggest_ai(tool.Config{IP: "admin_ip"}, "Target")
	if api_err != nil {
		t.Fatalf("Api_category_suggest_ai error = %v", api_err)
	}
	if len(out.Data) != 1 || out.Data[0].Name != "category:역사" {
		t.Fatalf("suggestions = %+v", out.Data)
	}
}

func Test_Ai_category_auto_batch_uses_external_ollama_url(t *testing.T) {
	db := Setup_ai_category_auto_db(t)
	defer tool.DB_close(db)
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_category_auto', '1', '')"); err != nil {
		t.Fatalf("enable auto classification: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"response": `{"categories":["역사"]}`})
	}))
	defer server.Close()
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ollama_url', ?, '')", server.URL+"/"); err != nil {
		t.Fatalf("set ollama url: %v", err)
	}

	processed, err := route.Ai_category_auto_batch(db)
	if err != nil {
		t.Fatalf("Ai_category_auto_batch error = %v", err)
	}
	if processed != 1 {
		t.Fatalf("processed = %d, want 1", processed)
	}
}

func Test_Api_openrouter_at(t *testing.T) {
	var observed_auth string
	var observed_body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat/completions" {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "bad method", http.StatusMethodNotAllowed)
			return
		}
		observed_auth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&observed_body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": "openrouter answer"}},
			},
		})
	}))
	defer server.Close()

	answer, err := route.Api_openrouter_at(server.URL+"/api/v1", "openrouter/auto", "hello", "test-key")
	if err != nil {
		t.Fatalf("Api_openrouter_at error = %v", err)
	}
	if answer != "openrouter answer" {
		t.Fatalf("answer = %q", answer)
	}
	if observed_auth != "Bearer test-key" {
		t.Fatalf("Authorization = %q", observed_auth)
	}
	if observed_body["model"] != "openrouter/auto" {
		t.Fatalf("model = %v", observed_body["model"])
	}
	messages, _ := observed_body["messages"].([]any)
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", observed_body["messages"])
	}
	message, _ := messages[0].(map[string]any)
	if message["role"] != "user" || message["content"] != "hello" {
		t.Fatalf("message = %#v", message)
	}

	if _, err := route.Api_openrouter_at(server.URL, "openrouter/auto", "hello", " "); err == nil || !strings.Contains(err.Error(), "api key") {
		t.Fatalf("missing key error = %v", err)
	}

	error_server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": "bad model"}})
	}))
	defer error_server.Close()
	if _, err := route.Api_openrouter_at(error_server.URL, "bad", "hello", "key"); err == nil || !strings.Contains(err.Error(), "bad model") {
		t.Fatalf("api error = %v", err)
	}

	if got := route.Ai_default_model("openrouter"); got != "openrouter/auto" {
		t.Fatalf("default openrouter model = %q", got)
	}
}

func Test_Api_ai_stream_openrouter_requires_key(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_enable', '1', '')"); err != nil {
		t.Fatalf("enable ai: %v", err)
	}
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_provider', 'openrouter', '')"); err != nil {
		t.Fatalf("set provider: %v", err)
	}
	if _, err := route.Api_ai_stream(db, "", "hello"); err == nil || !strings.Contains(err.Error(), "api key") {
		t.Fatalf("openrouter missing key error = %v", err)
	}
}

func Test_Api_ai_stream_openrouter_uses_configured_url(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	var observed_body map[string]any
	var observed_auth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat/completions" {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		observed_auth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&observed_body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": "configured openrouter answer"}},
			},
		})
	}))
	defer server.Close()

	for _, item := range [][]any{
		{"ai_enable", "1"},
		{"ai_provider", "openrouter"},
		{"ai_model", "test/openrouter-model"},
		{"openrouter_url", server.URL + "/api/v1/"},
		{"openrouter_api_key", "configured-key"},
	} {
		if _, err := db.Exec("insert into other (name, data, coverage) values (?, ?, '')", item[0], item[1]); err != nil {
			t.Fatalf("seed %v: %v", item[0], err)
		}
	}

	answer, err := route.Api_ai_stream(db, "", "hello")
	if err != nil {
		t.Fatalf("Api_ai_stream error = %v", err)
	}
	if answer != "configured openrouter answer" {
		t.Fatalf("answer = %q", answer)
	}
	if observed_auth != "Bearer configured-key" {
		t.Fatalf("Authorization = %q", observed_auth)
	}
	if observed_body["model"] != "test/openrouter-model" {
		t.Fatalf("model = %v", observed_body["model"])
	}
}

func Test_external_settings_ollama_url_and_openrouter(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	for _, item := range [][]any{
		{"recaptcha_ver", "v2"},
		{"recaptcha", "test-public"},
		{"sec_re", "test-secret"},
		{"altcha_sec_re", "test-altcha"},
	} {
		if _, err := db.Exec("insert into other (name, data, coverage) values (?, ?, '')", item[0], item[1]); err != nil {
			t.Fatalf("seed %v: %v", item[0], err)
		}
	}
	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	form := map[string]string{
		"recaptcha_ver":      "v2",
		"ai_provider":        "openrouter",
		"ollama_url":         " http://127.0.0.1:11435/ ",
		"openrouter_url":     " https://api.example.com/v1/ ",
		"openrouter_api_key": "openrouter-secret",
		"smtp_server":        "",
		"smtp_auth":          "auth",
	}
	if api_err := route.Api_setting_external_post(config, form); api_err != nil {
		t.Fatalf("save external settings error = %v", api_err)
	}
	if got := tool.Get_setting_value_exact(db, "ai_provider", "", ""); got != "openrouter" {
		t.Fatalf("saved ai_provider = %q", got)
	}
	if got := route.Get_ollama_url(db); got != "http://127.0.0.1:11435" {
		t.Fatalf("saved ollama_url = %q", got)
	}
	if got := tool.Get_setting_value_exact(db, "openrouter_api_key", "", ""); got != "openrouter-secret" {
		t.Fatalf("saved openrouter_api_key = %q", got)
	}
	if got := route.Get_openrouter_url(db); got != "https://api.example.com/v1" {
		t.Fatalf("saved openrouter_url = %q", got)
	}

	update_form := map[string]string{
		"recaptcha_ver":      "v2",
		"ai_provider":        "openrouter",
		"ollama_url":         "http://127.0.0.1:11436",
		"openrouter_api_key": "",
		"smtp_auth":          "auth",
	}
	if api_err := route.Api_setting_external_post(config, update_form); api_err != nil {
		t.Fatalf("update external settings error = %v", api_err)
	}
	if got := tool.Get_setting_value_exact(db, "openrouter_api_key", "", ""); got != "openrouter-secret" {
		t.Fatalf("blank key erased saved key: %q", got)
	}

	invalid_form := map[string]string{
		"recaptcha_ver": "v2",
		"ai_provider":   "openrouter",
		"ollama_url":    "ftp://bad.example.com",
		"smtp_auth":     "auth",
	}
	if api_err := route.Api_setting_external_post(config, invalid_form); api_err == nil || api_err.Code != "invalid data" {
		t.Fatalf("invalid ollama_url error = %v", api_err)
	}
	if got := route.Get_ollama_url(db); got != "http://127.0.0.1:11436" {
		t.Fatalf("invalid ollama_url changed saved value: %q", got)
	}
	if got := route.Get_openrouter_url(db); got != "https://api.example.com/v1" {
		t.Fatalf("invalid ollama_url changed saved openrouter_url: %q", got)
	}

	invalid_openrouter_form := map[string]string{
		"recaptcha_ver":  "v2",
		"ai_provider":    "openrouter",
		"openrouter_url": "ftp://bad.example.com",
		"smtp_auth":      "auth",
	}
	if api_err := route.Api_setting_external_post(config, invalid_openrouter_form); api_err == nil || api_err.Code != "invalid data" {
		t.Fatalf("invalid openrouter_url error = %v", api_err)
	}
	if got := route.Get_openrouter_url(db); got != "https://api.example.com/v1" {
		t.Fatalf("invalid openrouter_url changed saved value: %q", got)
	}

	page := route.View_setting_external(config)
	for _, needle := range []string{
		`name="ollama_url"`,
		`name="openrouter_url"`,
		`name="openrouter_api_key"`,
		`>OpenRouter</option>`,
	} {
		if !strings.Contains(page, needle) {
			t.Fatalf("external settings page missing %q", needle)
		}
	}
}
