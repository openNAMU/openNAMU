package test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Setup_query_api_db(t *testing.T) *sql.DB {
	t.Helper()

	db_dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(db_dir, 0755); err != nil {
		t.Fatalf("mkdir db dir: %v", err)
	}
	os.Setenv("NAMU_DB", db_dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")

	tool.DB_init()
	db := tool.DB_connect()

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	exec("insert into alist (name, acl) values ('owner', 'owner')")
	exec("insert into alist (name, acl) values ('admin', 'admin')")
	exec("insert into alist (name, acl) values ('user', 'user')")
	exec("insert into alist (name, acl) values ('ip', 'ip')")

	exec("insert into data (title, data) values ('Alpha','content Alpha')")
	exec("insert into data (title, data) values ('Beta','content Beta')")
	exec("insert into data (title, data) values ('page','content page')")
	exec("insert into data (title, data) values ('Other','content Other')")

	exec("insert into back (title, link, type, data) values ('example.com','Alpha','external','')")
	exec("insert into back (title, link, type, data) values ('example.com','Beta','external','')")
	exec("insert into back (title, link, type, data) values ('example.com','Other','external','')")
	exec("insert into back (title, link, type, data) values ('www.example.com','page','external','')")
	exec("insert into back (title, link, type, data) values ('sub.example.com','Other','external','')")

	return db
}

func Test_Query_api_docs_for_host(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{}

	got := route.Api_external_docs_for_host(config, "1", "https://example.com/Page")
	if got.Response != tool.Api_status_ok {
		t.Fatalf("response = %v", got.Response)
	}
	data := got.Data
	if len(data) != 3 {
		t.Fatalf("docs_for_host count = %d, want 3 (Alpha, Beta, Other)", len(data))
	}
	found := map[string]bool{}
	for _, row := range data {
		found[row[0]] = true
		if row[1] != "example.com" {
			t.Errorf("docs_for_host host = %q, want example.com", row[1])
		}
	}
	if !found["Alpha"] || !found["Beta"] || !found["Other"] {
		t.Fatalf("docs_for_host missing docs, got %v", found)
	}
}

func Test_Query_api_docs_for_host_case(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{}

	got := route.Api_external_docs_for_host(config, "1", "HTTP://EXAMPLE.COM/a")
	if got.Response != tool.Api_status_ok {
		t.Fatalf("response = %v", got.Response)
	}
	data := got.Data
	if len(data) != 3 {
		t.Fatalf("docs_for_host case count = %d, want 3", len(data))
	}
	for _, row := range data {
		if row[1] != "example.com" {
			t.Errorf("docs_for_host case host = %q, want example.com", row[1])
		}
	}
}

func Test_Query_api_docs_for_host_www(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{}

	got := route.Api_external_docs_for_host(config, "1", "https://www.example.com/a")
	if got.Response != tool.Api_status_ok {
		t.Fatalf("response = %v", got.Response)
	}
	data := got.Data
	if len(data) != 1 {
		t.Fatalf("docs_for_host www count = %d, want 1 (page)", len(data))
	}
	if data[0][0] != "page" || data[0][1] != "www.example.com" {
		t.Fatalf("docs_for_host www row = %v, want [page www.example.com]", data[0])
	}
}

func Test_Query_api_hosts_of_doc(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{}

	got := route.Api_external_hosts_of_doc(config, "Other")
	if got.Response != tool.Api_status_ok {
		t.Fatalf("response = %v", got.Response)
	}
	hosts := got.Data
	if !reflect.DeepEqual(hosts, []string{"example.com", "sub.example.com"}) {
		t.Fatalf("hosts_of_doc = %v, want [example.com sub.example.com]", hosts)
	}

	gotSingle := route.Api_external_hosts_of_doc(config, "Alpha")
	hostsSingle := gotSingle.Data
	if !reflect.DeepEqual(hostsSingle, []string{"example.com"}) {
		t.Fatalf("hosts_of_doc Alpha = %v, want [example.com]", hostsSingle)
	}
}

func Test_Query_api_count_for_host(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{}

	got := route.Api_external_count_for_host(config, "https://example.com/Page")
	if got.Response != tool.Api_status_ok {
		t.Fatalf("response = %v", got.Response)
	}
	count := got.Count
	if count != 3 {
		t.Fatalf("count_for_host = %d, want 3", count)
	}

	gotwww := route.Api_external_count_for_host(config, "https://www.example.com/a")
	countwww := gotwww.Count
	if countwww != 1 {
		t.Fatalf("count_for_host www = %d, want 1", countwww)
	}
}

func Test_Query_api_count_for_host_empty(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{}

	for _, bad := range []string{"", "not a host", "mailto:x", "//rel", "#anchor", "ftp://example.com", "localhost"} {
		got := route.Api_external_count_for_host(config, bad)
		if got.Response != tool.Api_status_ok {
			t.Fatalf("bad host %q: response = %v", bad, got.Response)
		}
		count := got.Count
		if count != 0 {
			t.Fatalf("bad host %q: count = %v, want 0", bad, count)
		}
	}
}

func Test_Query_api_hosts_of_doc_missing(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{}

	got := route.Api_external_hosts_of_doc(config, "NonExistentDoc")
	if got.Response != tool.Api_status_ok {
		t.Fatalf("hosts_of_doc for missing doc: response = %v, want ok", got.Response)
	}
	if got.Data == nil {
		t.Fatal("hosts_of_doc for missing doc: data should be empty list, got nil")
	}
}

func Test_Query_api_require_auth(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{}

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	exec("insert into data (title, data) values ('Secret','hidden content')")
	exec("insert into acl (title, data, type) values ('Secret','owner','view')")
	exec("insert into back (title, link, type, data) values ('example.com','Secret','external','')")

	got := route.Api_external_hosts_of_doc(config, "Secret")
	if got.Response != "require auth" {
		t.Fatalf("hosts_of_doc for owner-restricted doc: response = %v, want require auth", got)
	}
}

func Test_Query_api_hosts_of_doc_case_sibling(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	exec("insert into data (title, data) values ('Page','content Page')")
	exec("delete from back where link = 'page'")
	exec("insert into back (title, link, type, data) values ('example.com','Page','external','')")
	exec("insert into back (title, link, type, data) values ('other.example.com','page','external','')")

	exec("insert into acl (title, data, type) values ('Page','owner','view')")

	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")

	admin := tool.Config{IP: "admin_ip"}
	anon := tool.Config{}

	pageOut := route.Api_external_hosts_of_doc(admin, "Page")
	pageHosts := pageOut.Data
	if !reflect.DeepEqual(pageHosts, []string{"example.com"}) {
		t.Fatalf("Page hosts = %v, want [example.com]", pageHosts)
	}
	lcPageOut := route.Api_external_hosts_of_doc(admin, "page")
	lcPageHosts := lcPageOut.Data
	if !reflect.DeepEqual(lcPageHosts, []string{"other.example.com"}) {
		t.Fatalf("page hosts = %v, want [other.example.com]", lcPageHosts)
	}

	lcPublicOut := route.Api_external_hosts_of_doc(anon, "page")
	hosts := lcPublicOut.Data
	if !reflect.DeepEqual(hosts, []string{"other.example.com"}) {
		t.Fatalf("page (public) hosts = %v, want [other.example.com]", hosts)
	}
	for _, h := range hosts {
		if h == "example.com" {
			t.Fatalf("public doc page leaked non-public case-sibling Page host: %v", hosts)
		}
	}
}

func Test_Query_api_docs_for_host_excludes_deleted_doc(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{}
	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	exec("insert into data (title, data) values ('Orphan','content Orphan')")
	exec("insert into back (title, link, type, data) values ('orphan.example.com','Orphan','external','')")

	got := route.Api_external_docs_for_host(config, "1", "orphan.example.com")
	if rows := got.Data; len(rows) != 1 || rows[0][0] != "Orphan" {
		t.Fatalf("docs_for_host for Orphan = %v, want 1 row [Orphan]", got.Data)
	}

	exec("delete from data where title = 'Orphan'")
	got2 := route.Api_external_docs_for_host(config, "1", "orphan.example.com")
	if rows := got2.Data; len(rows) != 0 {
		t.Fatalf("deleted doc Orphan still reported after delete: %v", got2.Data)
	}

	count := route.Api_external_count_for_host(config, "orphan.example.com").Count
	if count != 0 {
		t.Fatalf("count_for_host for deleted Orphan = %d, want 0", count)
	}
}

func Test_Query_api_count_matches_list(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{}
	got := route.Api_external_docs_for_host(config, "1", "https://example.com/Page")
	data := got.Data
	count := route.Api_external_count_for_host(config, "https://example.com/Page").Count
	if count != len(data) {
		t.Fatalf("count=%d but list length=%d (want equal)", count, len(data))
	}
}

func Test_Query_api_all_hosts(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}

	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")
	admin := tool.Config{IP: "admin_ip"}

	got := route.Api_external_all_hosts(tool.Config{}, "1")
	if got.Response != "require auth" {
		t.Fatalf("non-admin all_hosts response = %v, want require auth", got.Response)
	}

	got = route.Api_external_all_hosts(admin, "1")
	if got.Response != tool.Api_status_ok {
		t.Fatalf("admin all_hosts response = %v, want ok", got.Response)
	}
	data := got.Data
	want := [][]string{
		{"example.com", "3"},
		{"sub.example.com", "1"},
		{"www.example.com", "1"},
	}
	if !reflect.DeepEqual(data, want) {
		t.Fatalf("all_hosts page 1 = %v, want %v", data, want)
	}
}

func Test_Query_api_all_hosts_paging(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}
	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")
	admin := tool.Config{IP: "admin_ip"}

	const extra = 51
	for i := 0; i < extra; i++ {
		host := fmt.Sprintf("host%03d", i)
		exec("insert into back (title, link, type, data) values (?, 'doc', 'external', '')", host)
	}
	total := 3 + extra

	page1 := route.Api_external_all_hosts(admin, "1")
	data1 := page1.Data
	if len(data1) != 50 {
		t.Fatalf("all_hosts page 1 count = %d, want 50 (total=%d)", len(data1), total)
	}
	page2 := route.Api_external_all_hosts(admin, "2")
	data2 := page2.Data
	want2 := total - 50
	if len(data2) != want2 {
		t.Fatalf("all_hosts page 2 count = %d, want %d", len(data2), want2)
	}

	pageLast := route.Api_external_all_hosts(admin, "10")
	dataLast := pageLast.Data
	if len(dataLast) != 0 {
		t.Fatalf("all_hosts page 10 not empty (count=%d), want 0", len(dataLast))
	}
}

func Test_Query_api_all_hosts_count_excludes_deleted_and_case_distinct(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed exec %v: %v", q, err)
		}
	}

	exec("insert into data (title, data) values ('DocA','c')")
	exec("insert into data (title, data) values ('DocB','c')")
	exec("insert into back (title, link, type, data) values ('tld.example.com','DocA','external','')")
	exec("insert into back (title, link, type, data) values ('tld.example.com','DocB','external','')")
	exec("insert into back (title, link, type, data) values ('tld.example.com','Ghost','external','')")

	exec("insert into data (title, data) values ('PageX','c')")
	exec("insert into data (title, data) values ('pagex','c')")
	exec("insert into back (title, link, type, data) values ('case.example.com','PageX','external','')")
	exec("insert into back (title, link, type, data) values ('case.example.com','pagex','external','')")

	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")
	admin := tool.Config{IP: "admin_ip"}
	got := route.Api_external_all_hosts(admin, "1")
	if got.Response != tool.Api_status_ok {
		t.Fatalf("all_hosts response = %v, want ok", got.Response)
	}
	data := got.Data
	countFor := func(host string) string {
		for _, row := range data {
			if row[0] == host {
				return row[1]
			}
		}
		return ""
	}
	if n := countFor("tld.example.com"); n != "2" {
		t.Errorf("tld.example.com count=%s, want 2 (Ghost deleted, excluded; DocA+DocB)", n)
	}
	if n := countFor("case.example.com"); n != "2" {
		t.Errorf("case.example.com count=%s, want 2 (PageX and pagex distinct)", n)
	}

	if c := route.Api_external_count_for_host(admin, "tld.example.com").Count; c != 2 {
		t.Errorf("count_for_host tld.example.com = %v, want 2", route.Api_external_count_for_host(admin, "tld.example.com").Count)
	}
}

func Test_Query_api_batch_in_large(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	const total = 600
	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	for i := 0; i < total; i++ {
		doc_name := fmt.Sprintf("BatchDoc%04d", i)
		exec("insert into data (title, data) values (?, ?)", doc_name, "c")
		exec("insert into back (title, link, type, data) values ('large.example.com', ?, 'external', '')", doc_name)
	}

	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")
	admin := tool.Config{IP: "admin_ip"}

	count := route.Api_external_count_for_host(admin, "large.example.com").Count
	if count != total {
		t.Fatalf("count_for_host large.example.com = %d, want %d (IN query must handle >1 batch)", count, total)
	}

	all := route.Api_external_all_hosts(admin, "1")
	if all.Response != "ok" {
		t.Fatalf("all_hosts response = %v, want ok", all.Response)
	}
	allData := all.Data
	found := false
	for _, row := range allData {
		if row[0] != "large.example.com" {
			continue
		}
		found = true
		if row[1] != fmt.Sprintf("%d", total) {
			t.Fatalf("all_hosts large.example.com count=%s, want %d", row[1], total)
		}
	}
	if !found {
		t.Fatalf("all_hosts page 1 missing large.example.com; only %d rows returned", len(allData))
	}

	docRows := route.Api_external_docs_for_host(admin, "1", "large.example.com").Data
	if len(docRows) != 50 {
		t.Fatalf("docs_for_host large.example.com page 1 = %d rows, want 50", len(docRows))
	}
}

func Test_View_external_menu_single_slash(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	config := tool.Config{IP: "anonymous", Session: &emptySession{}}

	out := route.View_external_docs_for_host(config, "example.com", "1")
	if strings.Contains(out, "//ext_backlink") {
		t.Fatalf("rendered menu/content contains double-slash ext_backlink path")
	}
	if !strings.Contains(out, "/ext_backlink/example.com") {
		t.Fatalf("rendered menu/content missing single-slash ext_backlink path")
	}

	out2 := route.View_external_hosts_of_doc(config, "Alpha")
	if strings.Contains(out2, "//ext_backlink") || strings.Contains(out2, "//w/Alpha") {
		t.Fatalf("rendered menu/content contains double-slash path")
	}
	if !strings.Contains(out2, "/w/Alpha") {
		t.Fatalf("rendered menu/content missing single-slash w/ path")
	}
}
