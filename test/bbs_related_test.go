package test

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/blevesearch/bleve/v2"
	"github.com/gin-gonic/gin"

	"opennamu/route"
	"opennamu/route/tool"
)

const bbs_related_child_env = "OPENNAMU_BBS_RELATED_CHILD"

func Test_Bbs_related_pipeline(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^Test_Bbs_related_child$")
	command.Env = append(os.Environ(), bbs_related_child_env+"=1")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("bbs-related child failed: %v\n%s", err, output)
	}
}

func Test_Bbs_related_child(t *testing.T) {
	if os.Getenv(bbs_related_child_env) != "1" {
		t.Skip("bbs-related subprocess helper")
	}

	db := Setup_search_acl_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec(`insert into alist (name, acl) values ('ip', 'bbs')`)
	exec(`insert into alist (name, acl) values ('user', 'bbs')`)
	exec(`insert into other (name, data, coverage) values ('name', 'TestWiki', '')`)
	exec(`insert into other (name, data, coverage) values ('language', 'ko-KR', '')`)
	exec(`insert into other (name, data, coverage) values ('ver', 'bbs_related_test', '')`)
	exec(`insert into other (name, data, coverage) values ('related_document_enabled', '1', '')`)

	for _, value := range []struct {
		name string
		data string
	}{
		{"bbs_name", "BBS related test board"},
		{"bbs_view_acl", "normal"},
		{"bbs_edit_acl", "normal"},
		{"bbs_comment_acl", "normal"},
		{"bbs_type", "comment"},
	} {
		exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', '901', ?)`, value.name, value.data)
	}

	seed_post := func(set_id string, set_code string, values map[string]string) {
		t.Helper()
		exec(`insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', ?, 'normal')`, "bbs_view_acl", set_id)
		for name, value := range values {
			exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, name, set_code, set_id, value)
		}
	}

	seed_post("901", "1", map[string]string{
		"title":         "BbsRelatedPost",
		"data":          "bbsrelatedmarker body",
		"date":          "2026-01-01 00:00:00",
		"user_id":       "1.2.3.4",
		"comment_count": "0",
	})

	seed_post("901", "2", map[string]string{
		"title":         "SameTitleDoc",
		"data":          "sametitlemarker body",
		"date":          "2026-01-01 00:00:00",
		"user_id":       "1.2.3.4",
		"comment_count": "0",
	})

	seed_post("901", "3", map[string]string{
		"date":          "2026-01-01 00:00:00",
		"user_id":       "1.2.3.4",
		"comment_count": "0",
	})

	seed_post("901", "4", map[string]string{
		"title":         "ThreadDocPost",
		"data":          "threaddocmarker body",
		"document":      "ThreadLinkedDoc",
		"date":          "2026-01-01 00:00:00",
		"user_id":       "1.2.3.4",
		"comment_count": "0",
	})

	wiki_docs := []struct {
		title string
		body  string
	}{
		{"RelatedDoc", "bbsrelatedmarker alpha"},
		{"SameTitleDoc", "sametitlemarker alpha"},
		{"RestrictedRelated", "bbsrelatedmarker beta"},
		{"user:Someone", "bbsrelatedmarker gamma"},
		{"RedirectRelated", "bbsrelatedmarker delta"},
		{"ThreadLinkedDoc", "threaddocmarker alpha"},
		{"ThreadOtherDoc", "threaddocmarker beta"},
	}
	for _, doc := range wiki_docs {
		exec(`insert into data (title, data) values (?, ?)`, doc.title, doc.body)
	}
	exec(`insert into acl (title, data, type) values ('RestrictedRelated', 'owner', 'view')`)
	exec(`insert into back (title, link, type, data) values ('RelatedDoc', 'RedirectRelated', 'redirect', '')`)

	if err := os.MkdirAll(filepath.Join("..", "tmp"), 0o755); err != nil {
		t.Fatalf("create project tmp directory: %v", err)
	}
	index_directory, err := os.MkdirTemp(filepath.Join("..", "tmp"), "bbs_related_")
	if err != nil {
		t.Fatalf("create temporary index directory: %v", err)
	}
	defer os.RemoveAll(index_directory)

	index, err := bleve.New(filepath.Join(index_directory, "index"), tool.Search_index_mapping())
	if err != nil {
		t.Fatalf("create search index: %v", err)
	}
	defer index.Close()

	for _, doc := range wiki_docs {
		if err := index.Index(doc.title, tool.Search_document{
			Title_search: tool.Do_remove_spaces(doc.title),
			Data:         doc.body,
		}); err != nil {
			t.Fatalf("index %q: %v", doc.title, err)
		}
	}
	tool.Search_index_set_ready(index)

	anon := tool.Config{IP: "1.2.3.4", Session: &emptySession{}}

	assert_data := func(name string, got []string, want ...string) {
		t.Helper()
		sort.Strings(got)
		sort.Strings(want)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s related data = %v, want %v", name, got, want)
		}
	}

	result, api_err := route.Api_bbs_related(anon, "901", "1")
	if api_err != nil || result.Response != tool.Api_status_ok {
		t.Fatalf("related post 1 = %#v err %v", result, api_err)
	}
	assert_data("post 1", result.Data, "RelatedDoc")

	result, api_err = route.Api_bbs_related(anon, "901", "2")
	if api_err != nil || result.Response != tool.Api_status_ok {
		t.Fatalf("related post 2 = %#v err %v", result, api_err)
	}
	assert_data("same title", result.Data, "SameTitleDoc")

	result, api_err = route.Api_bbs_related(anon, "901", "3")
	if api_err != nil || result.Response != tool.Api_status_ok || len(result.Data) != 0 {
		t.Fatalf("empty post = %#v err %v", result, api_err)
	}

	result, api_err = route.Api_bbs_related(anon, "901", "4")
	if api_err != nil || result.Response != tool.Api_status_ok {
		t.Fatalf("thread linked post = %#v err %v", result, api_err)
	}
	assert_data("linked document excluded", result.Data, "ThreadOtherDoc")

	for _, target := range [][2]string{{"", "1"}, {"901", ""}} {
		if _, api_err := route.Api_bbs_related(anon, target[0], target[1]); api_err == nil {
			t.Fatalf("invalid target %v must fail", target)
		}
	}
	if _, api_err := route.Api_bbs_related(anon, "901", "999"); api_err == nil || api_err.Status != tool.Api_status_not_exist {
		t.Fatalf("missing post error = %v, want not exist", api_err)
	}

	exec(`update other set data = '0' where name = 'related_document_enabled'`)
	result, api_err = route.Api_bbs_related(anon, "901", "1")
	if api_err != nil || len(result.Data) != 0 {
		t.Fatalf("disabled related post = %#v err %v", result, api_err)
	}
	exec(`update other set data = '1' where name = 'related_document_enabled'`)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest("GET", "/bbs/w/901/1", nil)
	context.Params = gin.Params{{Key: "comment_select", Value: ""}, {Key: "page", Value: "1"}}
	page := route.View_bbs_in_w(context, anon, "901", "1")
	if !strings.Contains(page, `href="/w/RelatedDoc"`) {
		t.Fatalf("BBS post HTML lacks related wiki document link")
	}

	exec(`update other set data = '0' where name = 'related_document_enabled'`)
	page = route.View_bbs_in_w(context, anon, "901", "1")
	if strings.Contains(page, `href="/w/RelatedDoc"`) {
		t.Fatalf("BBS post HTML shows related wiki document while disabled")
	}

	empty_hits, err := tool.Search_index_related_text_with_index(index, "", "", "")
	if err != nil || len(empty_hits) != 0 {
		t.Fatalf("empty related text search = %v err %v", empty_hits, err)
	}
}
