package test

import (
	"database/sql"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Seed_blame_history stores the document and its three revisions.
func Seed_blame_history(t *testing.T, db *sql.DB, doc_name string, hidden_revision string) {
	t.Helper()

	exec := func(query string, values ...any) {
		if _, err := db.Exec(query, values...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec("insert into data (title, data, type) values (?, ?, ?)", doc_name, "첫 줄\n둘째 줄 바뀜\n셋째 줄\n", "")

	revisions := []struct {
		id   string
		data string
		ip   string
		date string
		hide string
	}{
		{"1", "첫 줄\n둘째 줄\n", "1.1.1.1", "2026-01-01 00:00:00", ""},
		{"2", "첫 줄\n둘째 줄 바뀜\n", "user_a", "2026-01-02 00:00:00", hidden_revision},
		{"3", "첫 줄\n둘째 줄 바뀜\n셋째 줄\n", "2.2.2.2", "2026-01-03 00:00:00", ""},
	}
	for _, revision := range revisions {
		exec(
			"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			revision.id, doc_name, revision.data, revision.date, revision.ip, "save", "", revision.hide, "",
		)
	}
}

// Grant_blame_group makes the ip a member of the auth group, so the tests can
// separate "no permission" from "blocked by the document ACL".
func Grant_blame_group(t *testing.T, db *sql.DB, ip string, group string) {
	t.Helper()

	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', ?, ?)", ip, group); err != nil {
		t.Fatalf("grant %s: %v", group, err)
	}
}

// Get_blame_data runs the API and returns its line data.
func Get_blame_data(t *testing.T, doc_name string, rev string, ip string) (string, []map[string]string) {
	t.Helper()

	api_data := route.Api_w_blame(Identifier_config(ip), doc_name, rev)
	response, _ := api_data["response"].(string)
	line_list, _ := api_data["data"].([]map[string]string)

	return response, line_list
}

// Test_api_w_blame_lines checks that every line is credited to the revision
// that changed it last.
func Test_api_w_blame_lines(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	doc_name := "BlameDoc"
	Seed_blame_history(t, db, doc_name, "")
	Grant_blame_group(t, db, "owner_ip", "owner")

	response, line_list := Get_blame_data(t, doc_name, "", "owner_ip")
	if response != "ok" {
		t.Fatalf("response = %q, want ok", response)
	}
	if len(line_list) != 3 {
		t.Fatalf("lines = %d, want 3 (%v)", len(line_list), line_list)
	}

	want := []struct {
		line string
		rev  string
		ip   string
	}{
		{"첫 줄", "1", "1.1.1.1"},
		{"둘째 줄 바뀜", "2", "user_a"},
		{"셋째 줄", "3", "2.2.2.2"},
	}
	for index, want_line := range want {
		if line_list[index]["line"] != want_line.line {
			t.Fatalf("line %d = %q, want %q", index, line_list[index]["line"], want_line.line)
		}
		if line_list[index]["rev"] != want_line.rev {
			t.Fatalf("line %d rev = %q, want %q", index, line_list[index]["rev"], want_line.rev)
		}
		if line_list[index]["ip"] != want_line.ip {
			t.Fatalf("line %d ip = %q, want %q", index, line_list[index]["ip"], want_line.ip)
		}
	}

	// A revision number limits the attribution to that revision.
	api_data := route.Api_w_blame(Identifier_config("owner_ip"), doc_name, "2")
	if response, _ := api_data["response"].(string); response != "ok" {
		t.Fatalf("revision blame response = %q", response)
	}
	revision_list, _ := api_data["data"].([]map[string]string)
	if len(revision_list) != 2 {
		t.Fatalf("revision blame lines = %d, want 2", len(revision_list))
	}
	if revision_list[1]["rev"] != "2" || revision_list[1]["ip"] != "user_a" {
		t.Fatalf("revision 2 attribution = %v", revision_list[1])
	}
	if revision, _ := api_data["revision"].(string); revision != "2" {
		t.Fatalf("revision = %q, want 2", revision)
	}
}

// Test_api_w_blame_hidden checks that a hidden revision is not exposed without
// the hidel permission.
func Test_api_w_blame_hidden(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	doc_name := "BlameHiddenDoc"
	Seed_blame_history(t, db, doc_name, "1")
	Grant_blame_group(t, db, "public_ip", "regular_group")

	// The group can read history, so only the hidden revision blocks the page.
	visible_doc := "BlameVisibleDoc"
	Seed_blame_history(t, db, visible_doc, "")
	if response, _ := Get_blame_data(t, visible_doc, "", "public_ip"); response != "ok" {
		t.Fatalf("visible document response = %q, want ok", response)
	}

	if response, _ := Get_blame_data(t, doc_name, "", "public_ip"); response != "require auth" {
		t.Fatalf("hidden revision response = %q, want require auth", response)
	}
}

// Test_api_w_blame_acl checks that the document render ACL is enforced.
func Test_api_w_blame_acl(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	doc_name := "BlameAclDoc"
	Seed_blame_history(t, db, doc_name, "")
	if _, err := db.Exec("insert into acl (title, data, type) values (?, ?, ?)", doc_name, "owner", "view"); err != nil {
		t.Fatalf("seed acl: %v", err)
	}
	Grant_blame_group(t, db, "public_ip", "regular_group")

	response, _ := Get_blame_data(t, doc_name, "", "public_ip")
	if response != "require auth" {
		t.Fatalf("acl response = %q, want require auth", response)
	}
}

// Test_view_w_blame renders the blame page with the author and revision links.
func Test_view_w_blame(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	doc_name := "BlameViewDoc"
	Seed_blame_history(t, db, doc_name, "")
	Grant_blame_group(t, db, "owner_ip", "owner")

	html := route.View_w_blame(Identifier_config("owner_ip"), doc_name, "")
	for _, want := range []string{"첫 줄", "셋째 줄", `href="/render/2/`, `href="/render/3/`, "user_a"} {
		if !strings.Contains(html, want) {
			t.Fatalf("blame view missing %q", want)
		}
	}

	if !strings.Contains(html, "/history/") {
		t.Fatalf("blame view missing the return link")
	}
}
