package test

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/blevesearch/bleve/v2"
)

const category_suggest_child_env = "OPENNAMU_CATEGORY_SUGGEST_CHILD"

func Category_suggest_seed(db *sql.DB, t *testing.T, title string, data string, categories ...string) {
	t.Helper()
	if _, err := db.Exec("insert into data (title, data) values (?, ?)", title, data); err != nil {
		t.Fatalf("seed document %q: %v", title, err)
	}
	for _, category := range categories {
		if _, err := db.Exec(
			"insert into back (link, title, type, data) values (?, ?, 'cat', '')",
			title,
			category,
		); err != nil {
			t.Fatalf("seed category %q for %q: %v", category, title, err)
		}
	}
}

func Test_Category_suggest_from_names_ranks_and_filters(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	Category_suggest_seed(db, t, "Target", "target document", "category:이미있음")
	Category_suggest_seed(db, t, "RelatedA", "related a", "category:공통", "category:역사")
	Category_suggest_seed(db, t, "RelatedB", "related b", "category:공통", "category:과학")
	Category_suggest_seed(db, t, "RelatedC", "related c", "category:공통")
	Category_suggest_seed(db, t, "Restricted", "restricted", "category:비밀")
	Category_suggest_seed(db, t, "user:Someone", "user page", "category:사용자")

	if _, err := db.Exec("insert into acl (title, data, type) values ('Restricted', 'owner', 'view')"); err != nil {
		t.Fatalf("seed restricted ACL: %v", err)
	}
	if _, err := db.Exec("insert into alist (name, acl) values ('user', 'view')"); err != nil {
		t.Fatalf("seed regular group: %v", err)
	}
	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', 'regular_ip', 'user')"); err != nil {
		t.Fatalf("seed regular user: %v", err)
	}

	admin := tool.Config{IP: "admin_ip"}
	related := []string{"RelatedA", "RelatedB", "RelatedC", "Restricted", "user:Someone", "Target", "RelatedA"}
	suggestions := route.Category_suggest_from_names(db, admin, "Target", related)

	want_names := []string{"category:공통", "category:과학", "category:비밀", "category:역사"}
	if len(suggestions) != len(want_names) {
		t.Fatalf("suggestions = %+v, want %d entries", suggestions, len(want_names))
	}
	for index, want := range want_names {
		if suggestions[index].Name != want {
			t.Fatalf("suggestions[%d].Name = %q, want %q (all: %+v)", index, suggestions[index].Name, want, suggestions)
		}
	}
	if suggestions[0].Count != 3 {
		t.Fatalf("top suggestion count = %d, want 3", suggestions[0].Count)
	}
	for _, suggestion := range suggestions {
		if suggestion.Name == "category:이미있음" || suggestion.Name == "category:사용자" {
			t.Fatalf("excluded category leaked into suggestions: %+v", suggestions)
		}
	}

	regular := tool.Config{IP: "regular_ip"}
	regular_suggestions := route.Category_suggest_from_names(db, regular, "Target", related)
	regular_names := []string{}
	for _, suggestion := range regular_suggestions {
		regular_names = append(regular_names, suggestion.Name)
	}
	if strings.Join(regular_names, ",") != "category:공통,category:과학,category:역사" {
		t.Fatalf("regular suggestions = %v, want only public categories", regular_suggestions)
	}
}

func Test_Category_suggestion_html_escapes_and_prefills(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	suggestions := []route.Category_suggestion{{
		Name:  "category:A&B",
		Label: "A&B",
		Count: 2,
	}}
	got := route.Category_suggestion_html(db, "Target", suggestions)
	if !strings.Contains(got, "opennamu_category_suggestion") {
		t.Fatalf("suggestion wrapper missing: %q", got)
	}
	if !strings.Contains(got, "A&amp;B") || strings.Contains(got, "A&B<") {
		t.Fatalf("suggestion label was not escaped: %q", got)
	}
	want_url := "/category/add/document/" + tool.Base64_encode("Target") + "/" + tool.Base64_encode("category:A&B")
	if !strings.Contains(got, want_url) {
		t.Fatalf("suggestion prefill URL missing: %q", got)
	}
}

func Test_View_category_manual_add_prefills_suggestion(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	Category_suggest_seed(db, t, "Target", "target document")
	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	got := route.View_category_manual_add(
		admin,
		"document",
		tool.Base64_encode("Target"),
		tool.Base64_encode("category:공통"),
	)
	if !strings.Contains(got, `name="category" value="category:공통"`) {
		t.Fatalf("category prefill missing from add form: %q", got)
	}
}

func Test_Api_category_suggest_requires_permissions(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	Category_suggest_seed(db, t, "Target", "target document")
	_, api_err := route.Api_category_suggest(tool.Config{IP: "anonymous_ip"}, "Target")
	if api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("anonymous error = %v, want require auth", api_err)
	}
}

// Test_Api_category_suggest_end_to_end installs a temporary Bleve index into
// the package-level search state, so it runs in a child process.
func Test_Api_category_suggest_end_to_end(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^Test_Api_category_suggest_child$")
	command.Env = append(os.Environ(), category_suggest_child_env+"=1")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("category suggestion child failed: %v\n%s", err, output)
	}
}

func Test_Api_category_suggest_child(t *testing.T) {
	if os.Getenv(category_suggest_child_env) != "1" {
		t.Skip("category suggestion subprocess helper")
	}

	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	Category_suggest_seed(db, t, "Target", "categorysuggestionmarker target")
	Category_suggest_seed(db, t, "RelatedA", "categorysuggestionmarker alpha", "category:공통")
	Category_suggest_seed(db, t, "RelatedB", "categorysuggestionmarker beta", "category:공통", "category:과학")

	index, err := bleve.New(filepath.Join(t.TempDir(), "index"), tool.Search_index_mapping())
	if err != nil {
		t.Fatalf("create search index: %v", err)
	}
	defer index.Close()

	for _, document := range []struct {
		title string
		body  string
	}{
		{"Target", "categorysuggestionmarker target"},
		{"RelatedA", "categorysuggestionmarker alpha"},
		{"RelatedB", "categorysuggestionmarker beta"},
	} {
		if err := index.Index(document.title, tool.Search_index_document(document.title, document.body)); err != nil {
			t.Fatalf("index %q: %v", document.title, err)
		}
	}
	tool.Search_index_set_ready(index)

	config := tool.Config{IP: "admin_ip"}

	out, suggestion_err := route.Api_category_suggest(config, "Target")
	if suggestion_err != nil {
		t.Fatalf("suggestion error = %v, want ok", suggestion_err)
	}
	suggestions := out.Data
	if len(suggestions) == 0 || suggestions[0].Name != "category:공통" {
		t.Fatalf("suggestions = %+v, want category:공통 first", suggestions)
	}

	// Suggested categories can be turned off while the related-document
	// section stays enabled.
	Category_suggest_set_setting(t, db, "related_document_enabled", "1")
	Category_suggest_set_setting(t, db, "category_suggestion_enabled", "0")
	out, suggestion_err = route.Api_category_suggest(config, "Target")
	if suggestion_err != nil || len(out.Data) != 0 {
		t.Fatalf("disabled suggestion = %+v, err %v; want empty ok", out.Data, suggestion_err)
	}
	if view := route.View_w_category_suggestion_data(db, config, "Target"); view != "" {
		t.Fatalf("disabled suggestion rendered %q", view)
	}

	// The related-document section can be off while suggestions stay enabled.
	Category_suggest_set_setting(t, db, "related_document_enabled", "0")
	Category_suggest_set_setting(t, db, "category_suggestion_enabled", "1")
	out, suggestion_err = route.Api_category_suggest(config, "Target")
	if suggestion_err != nil || len(out.Data) == 0 {
		t.Fatalf("decoupled suggestion = %+v, err %v; want suggestions", out.Data, suggestion_err)
	}
	if view := route.View_w_category_suggestion_data(db, config, "Target"); !strings.Contains(view, "opennamu_category_suggestion_area") {
		t.Fatalf("decoupled suggestion view = %q", view)
	}

	// Both disabled.
	Category_suggest_set_setting(t, db, "category_suggestion_enabled", "0")
	out, suggestion_err = route.Api_category_suggest(config, "Target")
	if suggestion_err != nil || len(out.Data) != 0 {
		t.Fatalf("both disabled suggestion = %+v, err %v; want empty", out.Data, suggestion_err)
	}
}

func Category_suggest_set_setting(t *testing.T, db *sql.DB, name string, value string) {
	t.Helper()
	if _, err := db.Exec("delete from other where name = ?", name); err != nil {
		t.Fatalf("clear setting %q: %v", name, err)
	}
	if value == "" {
		return
	}
	if _, err := db.Exec("insert into other (name, data, coverage) values (?, ?, '')", name, value); err != nil {
		t.Fatalf("seed setting %q: %v", name, err)
	}
}

func Test_Api_setting_main_post_category_suggestion_setting(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	if !route.Category_suggestion_enabled(db) {
		t.Fatal("category suggestions should default to enabled")
	}

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	if api_err := route.Api_setting_main_post(config, map[string]string{"category_suggestion_enabled": "2"}); api_err == nil {
		t.Fatal("invalid category_suggestion_enabled value was accepted")
	}

	if api_err := route.Api_setting_main_post(config, map[string]string{"category_suggestion_enabled": "0"}); api_err != nil {
		t.Fatalf("valid category_suggestion_enabled value was rejected: %v", api_err)
	}
	if route.Category_suggestion_enabled(db) {
		t.Fatal("category_suggestion_enabled=0 was not saved")
	}
}
