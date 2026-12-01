package test

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blevesearch/bleve/v2"
	"opennamu/route"
	"opennamu/route/tool"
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
	out := route.Api_category_suggest(tool.Config{IP: "anonymous_ip"}, "Target")
	if out["response"] != "require auth" {
		t.Fatalf("anonymous response = %v, want require auth", out["response"])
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

	out := route.Api_category_suggest(tool.Config{IP: "admin_ip"}, "Target")
	if out["response"] != "ok" {
		t.Fatalf("suggestion response = %v, want ok (%+v)", out["response"], out)
	}
	suggestions, ok := out["data"].([]route.Category_suggestion)
	if !ok {
		t.Fatalf("suggestion data type = %T, want []route.Category_suggestion", out["data"])
	}
	if len(suggestions) == 0 || suggestions[0].Name != "category:공통" {
		t.Fatalf("suggestions = %+v, want category:공통 first", suggestions)
	}
}
