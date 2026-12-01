package test

import (
	"database/sql"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

const ip_user_document_ip = "203.0.113.7"
const ip_user_document_other_ip = "198.51.100.9"

// Setup_ip_user_document_db seeds the default-like permissions an anonymous IP
// has on a normal openNAMU install (site_view/view/new_make/edit) plus an admin
// identity, so the IP user document rules can be checked through Check_acl.
func Setup_ip_user_document_db(t *testing.T) *sql.DB {
	t.Helper()

	db := Setup_rss_db(t, false)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	for _, group := range []string{"ip", "user"} {
		for _, permission := range []string{"site_view", "view", "new_make", "edit", "move"} {
			exec("insert into alist (name, acl) values (?, ?)", group, permission)
		}
	}
	exec("insert into user_set (name, id, data) values ('acl', 'admin_ip', 'owner')")

	return db
}

func Test_User_document_ip_owner_helper(t *testing.T) {
	cases := []struct {
		name     string
		page     string
		ip       string
		is_ip    bool
		is_owner bool
	}{
		{"owner", "user:203.0.113.7", "203.0.113.7", true, true},
		{"owner subpage", "user:203.0.113.7/2026-12-01", "203.0.113.7", true, true},
		{"other ip", "user:203.0.113.7", "198.51.100.9", true, false},
		{"ipv6 same address", "user:2001:0db8:0:0:0:0:0:1", "2001:db8::1", true, true},
		{"ipv6 other address", "user:2001:db8::1", "2001:db8::2", true, false},
		{"regular user", "user:regularuser", "regularuser", false, false},
		{"other namespace", "ip:203.0.113.7", "203.0.113.7", false, false},
		{"not an address", "user:tool:something", "203.0.113.7", false, false},
	}

	for _, test_case := range cases {
		is_ip, is_owner := tool.User_document_ip_owner(test_case.page, test_case.ip)
		if is_ip != test_case.is_ip || is_owner != test_case.is_owner {
			t.Fatalf("%s: User_document_ip_owner(%q, %q) = (%v, %v), want (%v, %v)",
				test_case.name, test_case.page, test_case.ip, is_ip, is_owner, test_case.is_ip, test_case.is_owner)
		}
	}
}

func Test_User_document_ip_owner_only_for_owner(t *testing.T) {
	db := Setup_ip_user_document_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values (?, ?)", "user:"+ip_user_document_ip, "ip user document"); err != nil {
		t.Fatalf("seed ip user document: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data) values (?, ?)", "user:"+ip_user_document_ip+"/2026-12-01", "ip user today doc"); err != nil {
		t.Fatalf("seed ip user subpage: %v", err)
	}

	owner := tool.Config{IP: ip_user_document_ip, Session: &emptySession{}}
	other := tool.Config{IP: ip_user_document_other_ip, Session: &emptySession{}}
	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	for _, doc_name := range []string{"user:" + ip_user_document_ip, "user:" + ip_user_document_ip + "/2026-12-01"} {
		if !tool.Check_acl(db, doc_name, "", "render", owner.IP) {
			t.Fatalf("%s: owner render denied", doc_name)
		}
		if tool.Check_acl(db, doc_name, "", "render", other.IP) {
			t.Fatalf("%s: other IP render allowed", doc_name)
		}
		if !tool.Check_acl(db, doc_name, "", "render", admin.IP) {
			t.Fatalf("%s: admin render denied", doc_name)
		}
		if !tool.Check_acl(db, doc_name, "", "", owner.IP) {
			t.Fatalf("%s: owner edit denied", doc_name)
		}
		if tool.Check_acl(db, doc_name, "", "", other.IP) {
			t.Fatalf("%s: other IP edit allowed", doc_name)
		}
	}

	raw := route.Api_w_raw(owner, "user:"+ip_user_document_ip, "", "")
	if response, _ := raw["response"].(string); response != "ok" {
		t.Fatalf("owner raw response = %v, want ok", raw["response"])
	}
	raw = route.Api_w_raw(other, "user:"+ip_user_document_ip, "", "")
	if response, _ := raw["response"].(string); response != "require auth" {
		t.Fatalf("other IP raw response = %v, want require auth", raw["response"])
	}
}

func Test_User_document_ip_make_guard(t *testing.T) {
	db := Setup_ip_user_document_db(t)
	defer tool.DB_close(db)

	owner := tool.Config{IP: ip_user_document_ip, Session: &emptySession{}}
	other := tool.Config{IP: ip_user_document_other_ip, Session: &emptySession{}}
	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	ip_document := "user:" + ip_user_document_ip
	if tool.Check_acl(db, ip_document, "", "document_make_acl", other.IP) {
		t.Fatal("other IP can create another IP's user document")
	}
	if !tool.Check_acl(db, ip_document, "", "document_make_acl", owner.IP) {
		t.Fatal("owner cannot create own user document")
	}
	if !tool.Check_acl(db, ip_document, "", "document_make_acl", admin.IP) {
		t.Fatal("admin cannot create an IP user document")
	}

	if tool.Check_acl(db, ip_document, "", "document_move", other.IP) {
		t.Fatal("other IP can move a document onto another IP's user document")
	}
	if !tool.Check_acl(db, ip_document, "", "document_move", owner.IP) {
		t.Fatal("owner cannot move a document onto own user document")
	}

	// 일반 문서 생성은 기존과 동일하게 IP 권한을 따른다.
	if !tool.Check_acl(db, "NormalNewDoc", "", "document_make_acl", other.IP) {
		t.Fatal("normal document creation for an IP was blocked")
	}
}

func Test_User_document_non_ip_behavior_unchanged(t *testing.T) {
	db := Setup_ip_user_document_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into data (title, data) values ('user:regularuser', 'regular user document')"); err != nil {
		t.Fatalf("seed user document: %v", err)
	}

	// 기존 사용자 문서는 기본 설정에서 공개 열람된다.
	if !tool.Check_acl(db, "user:regularuser", "", "render", ip_user_document_other_ip) {
		t.Fatal("regular user document render is no longer public by default")
	}

	// DECU ACL이 없으면 기존과 같이 소유자도 편집할 수 없다.
	if tool.Check_acl(db, "user:regularuser", "", "", "regularuser") {
		t.Fatal("regular user document edit became allowed without DECU ACL")
	}

	if _, err := db.Exec("insert into acl (title, data, type) values ('user:regularuser', 'site_view', 'decu')"); err != nil {
		t.Fatalf("seed decu acl: %v", err)
	}
	if !tool.Check_acl(db, "user:regularuser", "", "", "regularuser") {
		t.Fatal("regular user owner edit denied even with DECU ACL")
	}
}

func Test_View_user_shows_ip_user_document_link(t *testing.T) {
	db := Setup_ip_user_document_db(t)
	defer tool.DB_close(db)

	config := tool.Config{IP: ip_user_document_ip, Session: &emptySession{}}
	out := route.View_user_safe(config, "")

	if !strings.Contains(out, `href="/w/user:`+ip_user_document_ip+`"`) {
		t.Fatal("IP user page does not link to the IP user document")
	}
	if !strings.Contains(out, tool.Get_language(db, "user_document", true)) {
		t.Fatal("IP user page does not label the user document link")
	}
}
