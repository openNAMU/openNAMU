package test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	if got := route.Get_openrouter_max_tokens(db); got != 1024 {
		t.Fatalf("default openrouter max tokens = %d", got)
	}
	if got := route.Get_openrouter_reasoning(db); got != "default" {
		t.Fatalf("default openrouter reasoning = %q", got)
	}
	if got := route.Get_openrouter_timeout(db); got != 120*time.Second {
		t.Fatalf("default openrouter timeout = %s", got)
	}
	if got := route.Get_openrouter_max_concurrency(db); got != 1 {
		t.Fatalf("default openrouter max concurrency = %d", got)
	}
	if value, ok := route.Normalize_openrouter_max_tokens("256"); !ok || value != 256 {
		t.Fatalf("max tokens normalize = %d %v", value, ok)
	}
	if _, ok := route.Normalize_openrouter_max_tokens("0"); ok {
		t.Fatalf("zero max tokens accepted")
	}
	if _, ok := route.Normalize_openrouter_max_tokens("131073"); ok {
		t.Fatalf("too large max tokens accepted")
	}
	if value, ok := route.Normalize_openrouter_reasoning(" OFF "); !ok || value != "off" {
		t.Fatalf("reasoning normalize = %q %v", value, ok)
	}
	if _, ok := route.Normalize_openrouter_reasoning("extreme"); ok {
		t.Fatalf("invalid reasoning accepted")
	}
	if value, ok := route.Normalize_openrouter_timeout("90"); !ok || value != 90 {
		t.Fatalf("timeout normalize = %d %v", value, ok)
	}
	if _, ok := route.Normalize_openrouter_timeout("0"); ok {
		t.Fatalf("zero timeout accepted")
	}
	if value, ok := route.Normalize_openrouter_max_concurrency("4"); !ok || value != 4 {
		t.Fatalf("concurrency normalize = %d %v", value, ok)
	}
	if _, ok := route.Normalize_openrouter_max_concurrency("17"); ok {
		t.Fatalf("too large concurrency accepted")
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
	if observed_body["max_tokens"] != float64(1024) {
		t.Fatalf("max_tokens = %v", observed_body["max_tokens"])
	}
	if _, exists := observed_body["reasoning_effort"]; exists {
		t.Fatalf("default reasoning sent reasoning_effort: %#v", observed_body)
	}
	if _, exists := observed_body["chat_template_kwargs"]; exists {
		t.Fatalf("default reasoning sent chat_template_kwargs: %#v", observed_body)
	}
	messages, _ := observed_body["messages"].([]any)
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", observed_body["messages"])
	}
	message, _ := messages[0].(map[string]any)
	if message["role"] != "user" || message["content"] != "hello" {
		t.Fatalf("message = %#v", message)
	}

	if _, err := route.Api_openrouter_at("https://openrouter.ai/api/v1", "openrouter/auto", "hello", " "); err == nil || !strings.Contains(err.Error(), "api key") {
		t.Fatalf("missing OpenRouter key error = %v", err)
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

func Test_Api_ai_stream_openrouter_local_options(t *testing.T) {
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
				{"message": map[string]string{"role": "assistant", "content": "local answer"}},
			},
		})
	}))
	defer server.Close()

	for _, item := range [][]any{
		{"ai_enable", "1"},
		{"ai_provider", "openrouter"},
		{"ai_model", "bonsai-local"},
		{"openrouter_url", server.URL + "/api/v1/"},
		{"openrouter_max_tokens", "256"},
		{"openrouter_reasoning", "off"},
		{"openrouter_timeout", "5"},
		{"openrouter_max_concurrency", "1"},
	} {
		if _, err := db.Exec("insert into other (name, data, coverage) values (?, ?, '')", item[0], item[1]); err != nil {
			t.Fatalf("seed %v: %v", item[0], err)
		}
	}

	answer, err := route.Api_ai_stream(db, "", "hello")
	if err != nil {
		t.Fatalf("Api_ai_stream error = %v", err)
	}
	if answer != "local answer" {
		t.Fatalf("answer = %q", answer)
	}
	if observed_auth != "" {
		t.Fatalf("blank key sent Authorization: %q", observed_auth)
	}
	if observed_body["model"] != "bonsai-local" || observed_body["max_tokens"] != float64(256) {
		t.Fatalf("request body = %#v", observed_body)
	}
	kwargs, _ := observed_body["chat_template_kwargs"].(map[string]any)
	if kwargs["enable_thinking"] != false {
		t.Fatalf("chat_template_kwargs = %#v", observed_body["chat_template_kwargs"])
	}
	if _, exists := observed_body["reasoning_effort"]; exists {
		t.Fatalf("off reasoning sent reasoning_effort: %#v", observed_body)
	}
}

func Test_Api_ai_stream_openrouter_reasoning_effort(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	var observed_body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&observed_body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": "reasoned"}},
			},
		})
	}))
	defer server.Close()

	for _, item := range [][]any{
		{"ai_enable", "1"},
		{"ai_provider", "openrouter"},
		{"ai_model", "bonsai-local"},
		{"openrouter_url", server.URL + "/v1"},
		{"openrouter_max_tokens", "128"},
		{"openrouter_reasoning", "low"},
	} {
		if _, err := db.Exec("insert into other (name, data, coverage) values (?, ?, '')", item[0], item[1]); err != nil {
			t.Fatalf("seed %v: %v", item[0], err)
		}
	}

	answer, err := route.Api_ai_stream(db, "", "hello")
	if err != nil || answer != "reasoned" {
		t.Fatalf("answer = %q err = %v", answer, err)
	}
	if observed_body["reasoning_effort"] != "low" {
		t.Fatalf("reasoning_effort = %v", observed_body["reasoning_effort"])
	}
	if _, exists := observed_body["chat_template_kwargs"]; exists {
		t.Fatalf("low reasoning sent chat_template_kwargs: %#v", observed_body)
	}
}

func Test_Api_ai_stream_openrouter_serializes_single_slot(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	var active atomic.Int32
	var max_active atomic.Int32
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := active.Add(1)
		for {
			prev := max_active.Load()
			if current <= prev || max_active.CompareAndSwap(prev, current) {
				break
			}
		}
		entered <- struct{}{}
		<-release
		active.Add(-1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": "ok"}},
			},
		})
	}))
	defer server.Close()

	for _, item := range [][]any{
		{"ai_enable", "1"},
		{"ai_provider", "openrouter"},
		{"ai_model", "bonsai-local"},
		{"openrouter_url", server.URL + "/v1"},
		{"openrouter_max_tokens", "64"},
		{"openrouter_reasoning", "off"},
		{"openrouter_timeout", "5"},
		{"openrouter_max_concurrency", "1"},
	} {
		if _, err := db.Exec("insert into other (name, data, coverage) values (?, ?, '')", item[0], item[1]); err != nil {
			t.Fatalf("seed %v: %v", item[0], err)
		}
	}

	results := make(chan error, 2)
	var wait sync.WaitGroup
	call := func() {
		defer wait.Done()
		answer, err := route.Api_ai_stream(db, "", "hello")
		if err == nil && answer != "ok" {
			err = fmt.Errorf("unexpected answer %q", answer)
		}
		results <- err
	}
	wait.Add(1)
	go call()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first request did not reach server")
	}
	wait.Add(1)
	go call()
	time.Sleep(150 * time.Millisecond)
	if got := max_active.Load(); got != 1 {
		t.Fatalf("max active = %d, want 1 while first request blocked", got)
	}
	select {
	case <-entered:
		t.Fatal("second request entered server while single slot busy")
	default:
	}
	close(release)
	wait.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatalf("concurrent request error: %v", err)
		}
	}
	if got := max_active.Load(); got != 1 {
		t.Fatalf("max active = %d, want 1", got)
	}
}

func Test_Api_ai_stream_openrouter_timeout(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer server.Close()
	defer close(release)

	for _, item := range [][]any{
		{"ai_enable", "1"},
		{"ai_provider", "openrouter"},
		{"ai_model", "bonsai-local"},
		{"openrouter_url", server.URL + "/v1"},
		{"openrouter_timeout", "1"},
		{"openrouter_reasoning", "off"},
	} {
		if _, err := db.Exec("insert into other (name, data, coverage) values (?, ?, '')", item[0], item[1]); err != nil {
			t.Fatalf("seed %v: %v", item[0], err)
		}
	}

	start := time.Now()
	if _, err := route.Api_ai_stream(db, "", "hello"); err == nil {
		t.Fatal("timeout request succeeded")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("timeout took too long: %s", time.Since(start))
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
		"recaptcha_ver":              "v2",
		"ai_provider":                "openrouter",
		"ollama_url":                 " http://127.0.0.1:11435/ ",
		"openrouter_url":             " https://api.example.com/v1/ ",
		"openrouter_max_tokens":      "256",
		"openrouter_reasoning":       "off",
		"openrouter_timeout":         "90",
		"openrouter_max_concurrency": "1",
		"openrouter_api_key":         "openrouter-secret",
		"smtp_server":                "",
		"smtp_auth":                  "auth",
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
	if got := route.Get_openrouter_max_tokens(db); got != 256 {
		t.Fatalf("saved openrouter_max_tokens = %d", got)
	}
	if got := route.Get_openrouter_reasoning(db); got != "off" {
		t.Fatalf("saved openrouter_reasoning = %q", got)
	}
	if got := route.Get_openrouter_timeout(db); got != 90*time.Second {
		t.Fatalf("saved openrouter_timeout = %s", got)
	}
	if got := route.Get_openrouter_max_concurrency(db); got != 1 {
		t.Fatalf("saved openrouter_max_concurrency = %d", got)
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
	if got := route.Get_openrouter_max_tokens(db); got != 256 || route.Get_openrouter_reasoning(db) != "off" || route.Get_openrouter_timeout(db) != 90*time.Second || route.Get_openrouter_max_concurrency(db) != 1 {
		t.Fatalf("missing new fields were reset: tokens=%d reasoning=%q timeout=%s concurrency=%d",
			route.Get_openrouter_max_tokens(db), route.Get_openrouter_reasoning(db), route.Get_openrouter_timeout(db), route.Get_openrouter_max_concurrency(db))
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

	for _, field := range []struct {
		name  string
		value string
	}{
		{"openrouter_max_tokens", "0"},
		{"openrouter_reasoning", "invalid"},
		{"openrouter_timeout", "0"},
		{"openrouter_max_concurrency", "17"},
	} {
		form := map[string]string{
			"recaptcha_ver": "v2",
			"ai_provider":   "openrouter",
			"smtp_auth":     "auth",
			field.name:      field.value,
		}
		if api_err := route.Api_setting_external_post(config, form); api_err == nil || api_err.Code != "invalid data" {
			t.Fatalf("invalid %s error = %v", field.name, api_err)
		}
	}

	page := route.View_setting_external(config)
	for _, needle := range []string{
		`name="ollama_url"`,
		`name="openrouter_url"`,
		`name="openrouter_max_tokens"`,
		`name="openrouter_reasoning"`,
		`name="openrouter_timeout"`,
		`name="openrouter_max_concurrency"`,
		`name="openrouter_api_key"`,
		`OpenAI 호환`,
	} {
		if !strings.Contains(page, needle) {
			t.Fatalf("external settings page missing %q", needle)
		}
	}
}
