package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blevesearch/bleve/v2"
	"opennamu/route"
	"opennamu/route/tool"
)

const search_related_child_env = "OPENNAMU_SEARCH_RELATED_CHILD"

// Test_Search_related_composes_related_document_pipeline runs the search-page
// related-document check in a child process because it installs a temporary
// Bleve index into the package-level search index state.
func Test_Search_related_composes_related_document_pipeline(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^Test_Search_related_child$")
	command.Env = append(os.Environ(), search_related_child_env+"=1")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("search-related child failed: %v\n%s", err, output)
	}
}

func Test_Search_related_child(t *testing.T) {
	if os.Getenv(search_related_child_env) != "1" {
		t.Skip("search-related subprocess helper")
	}

	db := Setup_search_acl_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec(`insert into other (name, data, coverage) values ('name', 'TestWiki', '')`)
	exec(`insert into other (name, data, coverage) values ('language', 'ko-KR', '')`)
	exec(`insert into other (name, data, coverage) values ('http_select', 'http', '')`)

	// 후보는 모두 같은 marker를 가져 점수가 동일하다. 필터 결과 RelatedDoc 하나만 남아야 한다.
	exec(`insert into data (title, data) values ('SourceDoc', 'searchrelatedmarker alpha')`)
	exec(`insert into data (title, data) values ('RelatedDoc', 'searchrelatedmarker beta')`)
	exec(`insert into data (title, data) values ('user:Someone', 'searchrelatedmarker gamma')`)
	exec(`insert into data (title, data) values ('RestrictedRelated', 'searchrelatedmarker delta')`)
	exec(`insert into data (title, data) values ('RedirectRelated', 'searchrelatedmarker epsilon')`)
	exec(`insert into data (title, data) values ('SecretSource', 'searchrelatedmarker zeta')`)
	exec(`insert into acl (title, data, type) values ('RestrictedRelated', 'owner', 'view')`)
	exec(`insert into acl (title, data, type) values ('SecretSource', 'owner', 'view')`)
	exec(`insert into back (title, link, type, data) values ('RelatedDoc', 'RedirectRelated', 'redirect', '')`)

	if err := os.MkdirAll(filepath.Join("..", "tmp"), 0o755); err != nil {
		t.Fatalf("create project tmp directory: %v", err)
	}
	index_directory, err := os.MkdirTemp(filepath.Join("..", "tmp"), "search_related_")
	if err != nil {
		t.Fatalf("create temporary index directory: %v", err)
	}
	defer os.RemoveAll(index_directory)

	index, err := bleve.New(filepath.Join(index_directory, "index"), tool.Search_index_mapping())
	if err != nil {
		t.Fatalf("create search index: %v", err)
	}
	defer index.Close()

	for _, document := range []struct {
		title string
		body  string
	}{
		{"SourceDoc", "searchrelatedmarker alpha"},
		{"RelatedDoc", "searchrelatedmarker beta"},
		{"user:Someone", "searchrelatedmarker gamma"},
		{"RestrictedRelated", "searchrelatedmarker delta"},
		{"RedirectRelated", "searchrelatedmarker epsilon"},
		{"SecretSource", "searchrelatedmarker zeta"},
	} {
		if err := index.Index(document.title, tool.Search_document{
			Title_search: tool.Do_remove_spaces(document.title),
			Data:         document.body,
		}); err != nil {
			t.Fatalf("index %q: %v", document.title, err)
		}
	}

	tool.Search_index_set_ready(index)
	if !tool.Search_index_ready() {
		t.Fatal("search index is not ready")
	}

	anon := tool.Config{IP: "1.2.3.4", Session: &emptySession{}}

	related_names := func(doc_name string) []string {
		t.Helper()
		result := route.Api_func_search_related(anon, doc_name)
		if response, _ := result["response"].(string); response != "ok" {
			t.Fatalf("Api_func_search_related(%q) response = %v, want ok", doc_name, result["response"])
		}
		names, ok := result["data"].([]string)
		if !ok {
			t.Fatalf("Api_func_search_related(%q) data type = %T, want []string", doc_name, result["data"])
		}
		return names
	}

	// 자기 자신, 네임스페이스, redirect source, 열람 불가 후보가 모두 제외된다.
	got := related_names("SourceDoc")
	if len(got) != 1 || got[0] != "RelatedDoc" {
		t.Fatalf("related documents = %v, want [RelatedDoc]", got)
	}

	// 설정이 꺼져 있으면 ok + 빈 목록이다.
	exec(`insert into other (name, data, coverage) values ('related_document_enabled', '0', '')`)
	if got := related_names("SourceDoc"); len(got) != 0 {
		t.Fatalf("disabled related documents = %v, want empty", got)
	}
	exec(`update other set data = '1' where name = 'related_document_enabled'`)

	// 기준 문서 열람 권한이 없으면 require auth를 유지한다.
	result := route.Api_func_search_related(anon, "SecretSource")
	if response, _ := result["response"].(string); response != "require auth" {
		t.Fatalf("restricted source response = %v, want require auth", result["response"])
	}

	// 빈 이름/공백/없는 문서는 성공적인 빈 결과다.
	for _, doc_name := range []string{"", "   ", "NoSuchDoc"} {
		if got := related_names(doc_name); len(got) != 0 {
			t.Fatalf("Api_func_search_related(%q) = %v, want empty", doc_name, got)
		}
	}

	// 검색 페이지 View가 같은 결과를 관련 문서 영역으로 렌더링한다.
	out := route.View_main_search(anon, "SourceDoc", "1", "title")
	if !strings.Contains(out, tool.Get_language(db, "related_document", true)) ||
		!strings.Contains(out, `href="/w/RelatedDoc"`) {
		t.Fatalf("search page does not render the related document section")
	}

	exec(`update other set data = '0' where name = 'related_document_enabled'`)
	out = route.View_main_search(anon, "SourceDoc", "1", "title")
	if strings.Contains(out, `href="/w/RelatedDoc"`) {
		t.Fatalf("search page renders related documents while the setting is disabled")
	}
}
