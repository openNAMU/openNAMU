package test

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_Ollama_category_json_request(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			t.Fatalf("path = %q, want /api/generate", r.URL.Path)
		}
		request_data := map[string]any{}
		if err := json.NewDecoder(r.Body).Decode(&request_data); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if request_data["format"] != "json" || request_data["stream"] != false {
			t.Fatalf("unexpected request flags: %+v", request_data)
		}
		options, _ := request_data["options"].(map[string]any)
		if options["temperature"] != float64(0) || options["num_predict"] != float64(256) {
			t.Fatalf("unexpected options: %+v", options)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"response": `{"categories":["역사"]}`,
		})
	}))
	defer server.Close()

	got, err := route.Ollama_category_json_request(server.URL, "test-model", "classify", time.Second)
	if err != nil {
		t.Fatalf("Ollama_category_json_request() error = %v", err)
	}
	if got != `{"categories":["역사"]}` {
		t.Fatalf("response = %q", got)
	}
}

func Test_Api_category_suggest_ai_validates_output(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	Category_suggest_seed(db, t, "Target", "target document", "category:이미있음")
	Category_suggest_seed(db, t, "RelatedA", "related a", "category:역사")
	Category_suggest_seed(db, t, "RelatedB", "related b", "category:과학")
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_enable', '1', '')"); err != nil {
		t.Fatalf("enable ai: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"response": `{"categories":["역사","없는분류","이미있음","과학"]}`,
		})
	}))
	defer server.Close()

	out := route.Api_category_suggest_ai_at(tool.Config{IP: "admin_ip"}, "Target", server.URL)
	if out["response"] != "ok" {
		t.Fatalf("response = %v, want ok (%+v)", out["response"], out)
	}
	suggestions, ok := out["data"].([]route.Category_suggestion)
	if !ok {
		t.Fatalf("data type = %T, want []route.Category_suggestion", out["data"])
	}
	names := []string{}
	for _, suggestion := range suggestions {
		names = append(names, suggestion.Name)
	}
	if strings.Join(names, ",") != "category:역사,category:과학" {
		t.Fatalf("validated suggestions = %v, want only allowed categories", names)
	}
}

func Test_Api_category_suggest_ai_requires_ollama_provider(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	Category_suggest_seed(db, t, "Target", "target document")
	Category_suggest_seed(db, t, "RelatedA", "related a", "category:역사")
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_enable', '1', '')"); err != nil {
		t.Fatalf("enable ai: %v", err)
	}
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_provider', 'openai', '')"); err != nil {
		t.Fatalf("seed ai provider: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("provider check must happen before the Ollama request")
	}))
	defer server.Close()

	out := route.Api_category_suggest_ai_at(tool.Config{IP: "admin_ip"}, "Target", server.URL)
	if out["data"] != "provider" {
		t.Fatalf("data = %v, want provider", out["data"])
	}
}

func Test_Api_category_suggest_ai_requires_permissions(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	Category_suggest_seed(db, t, "Target", "target document")
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_enable', '1', '')"); err != nil {
		t.Fatalf("enable ai: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("permission check must happen before the Ollama request")
	}))
	defer server.Close()

	out := route.Api_category_suggest_ai_at(tool.Config{IP: "anonymous_ip"}, "Target", server.URL)
	if out["response"] != "require auth" {
		t.Fatalf("response = %v, want require auth", out["response"])
	}
}

func Setup_ai_category_auto_db(t *testing.T) *sql.DB {
	t.Helper()

	db := Setup_rebuild_db(t)
	if _, err := db.Exec("insert into back (link, title, type, data) select title, 'category:더미', 'cat', '' from data"); err != nil {
		t.Fatalf("seed dummy categories: %v", err)
	}
	Category_suggest_seed(db, t, "Target", "조선의 제4대 국왕이며 한글을 창제했다.")
	Category_suggest_seed(db, t, "RelatedA", "조선 역사 문서", "category:역사")
	Category_suggest_seed(db, t, "RelatedB", "세종대왕 인물 문서", "category:인물")
	Category_suggest_seed(db, t, "RelatedC", "과학 기술 문서", "category:과학")
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_enable', '1', '')"); err != nil {
		t.Fatalf("enable ai: %v", err)
	}
	return db
}

func Test_Ai_category_auto_batch_adds_validated_categories(t *testing.T) {
	db := Setup_ai_category_auto_db(t)
	defer tool.DB_close(db)
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_category_auto', '1', '')"); err != nil {
		t.Fatalf("enable auto classification: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"response": `{"categories":["역사","인물","과학"]}`,
		})
	}))
	defer server.Close()

	processed, err := route.Ai_category_auto_batch_at(db, server.URL)
	if err != nil {
		t.Fatalf("batch error = %v", err)
	}
	if processed != 1 {
		t.Fatalf("processed = %d, want 1", processed)
	}

	rows, err := db.Query("select title from back where link = 'Target' and type = 'cat_manual' order by title")
	if err != nil {
		t.Fatalf("query target categories: %v", err)
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		name := ""
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan target category: %v", err)
		}
		names = append(names, name)
	}
	if strings.Join(names, ",") != "category:역사,category:인물" {
		t.Fatalf("auto categories = %v, want first two validated candidates", names)
	}

	history_actor := ""
	if err := db.QueryRow("select ip from history where title = 'Target' order by date desc limit 1").Scan(&history_actor); err != nil {
		t.Fatalf("query history actor: %v", err)
	}
	if history_actor != "tool:ai_category" {
		t.Fatalf("history actor = %q, want tool:ai_category", history_actor)
	}

	processed, err = route.Ai_category_auto_batch_at(db, server.URL)
	if err != nil {
		t.Fatalf("second batch error = %v", err)
	}
	if processed != 0 {
		t.Fatalf("second batch processed = %d, want 0", processed)
	}
}

func Test_Ai_category_auto_marks_empty_result_as_checked(t *testing.T) {
	db := Setup_ai_category_auto_db(t)
	defer tool.DB_close(db)
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_category_auto', '1', '')"); err != nil {
		t.Fatalf("enable auto classification: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"response": `{"categories":[]}`})
	}))
	defer server.Close()

	processed, err := route.Ai_category_auto_batch_at(db, server.URL)
	if err != nil {
		t.Fatalf("batch error = %v", err)
	}
	if processed != 1 {
		t.Fatalf("processed = %d, want 1", processed)
	}
	if !route.Ai_category_auto_checked(db, "Target", "") {
		t.Fatal("empty result was not marked as checked")
	}

	processed, err = route.Ai_category_auto_batch_at(db, server.URL)
	if err != nil {
		t.Fatalf("second batch error = %v", err)
	}
	if processed != 0 {
		t.Fatalf("second batch processed = %d, want 0", processed)
	}
}

func Test_Ai_category_auto_disabled_does_not_call_ollama(t *testing.T) {
	db := Setup_ai_category_auto_db(t)
	defer tool.DB_close(db)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("disabled auto classification must not call Ollama")
	}))
	defer server.Close()

	processed, err := route.Ai_category_auto_batch_at(db, server.URL)
	if err != nil {
		t.Fatalf("batch error = %v", err)
	}
	if processed != 0 {
		t.Fatalf("processed = %d, want 0", processed)
	}
}

func Test_Api_category_suggest_ai_disabled_by_ai_setting(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	Category_suggest_seed(db, t, "Target", "target document")
	Category_suggest_seed(db, t, "RelatedA", "related a", "category:역사")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("disabled AI must not call Ollama")
	}))
	defer server.Close()

	out := route.Api_category_suggest_ai_at(tool.Config{IP: "admin_ip"}, "Target", server.URL)
	if out["data"] != "ai disabled" {
		t.Fatalf("data = %v, want ai disabled", out["data"])
	}
}

func Test_Ai_category_auto_disabled_by_ai_setting(t *testing.T) {
	db := Setup_ai_category_auto_db(t)
	defer tool.DB_close(db)
	if _, err := db.Exec("insert into other (name, data, coverage) values ('ai_category_auto', '1', '')"); err != nil {
		t.Fatalf("enable auto classification: %v", err)
	}
	if _, err := db.Exec("delete from other where name = 'ai_enable'"); err != nil {
		t.Fatalf("disable ai: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("disabled AI must not call Ollama")
	}))
	defer server.Close()

	processed, err := route.Ai_category_auto_batch_at(db, server.URL)
	if err != nil {
		t.Fatalf("batch error = %v", err)
	}
	if processed != 0 {
		t.Fatalf("processed = %d, want 0", processed)
	}
}
