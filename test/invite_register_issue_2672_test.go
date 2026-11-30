package test

import (
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_User_register_post_allows_owner_when_invite_required(t *testing.T) {
	db := audit_setup(t, "sqlite")
	audit_seed_auth(db, t)

	if _, err := db.Exec("insert into other (name, data, coverage) values ('invite_required', 'on', '')"); err != nil {
		t.Fatalf("enable invite requirement: %v", err)
	}

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	if !tool.Check_permission(db, "user_manage", config.IP) {
		t.Fatal("fixture error: admin_ip has no user_manage permission")
	}
	if !tool.Invite_required(db) {
		t.Fatal("fixture error: invite requirement is not active")
	}

	page := route.User_register_post(config, "owner_added_user", "password123", "password123", "", "")
	if strings.Contains(page, tool.Get_language(db, "invite_error", true)) {
		t.Fatal("owner registration returned the invite error page")
	}

	var count int
	if err := db.QueryRow("select count(*) from user_set where id = ? and name = 'pw'", "owner_added_user").Scan(&count); err != nil {
		t.Fatalf("count user rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("owner registration created %d user rows, want 1", count)
	}
}

func Test_User_register_post_keeps_invite_requirement_for_others(t *testing.T) {
	db := audit_setup(t, "sqlite")
	audit_seed_auth(db, t)

	if _, err := db.Exec("insert into other (name, data, coverage) values ('invite_required', 'on', '')"); err != nil {
		t.Fatalf("enable invite requirement: %v", err)
	}
	invite_hash := tool.Invite_hash("issue-2672-invite-token")
	if _, err := db.Exec(
		"insert into user_set (id, name, data) values (?, 'invite', ?)",
		invite_hash,
		`{"issuer":"admin","date":"2026-01-01 00:00:00","end":""}`,
	); err != nil {
		t.Fatalf("insert invite: %v", err)
	}

	config := tool.Config{IP: "203.0.113.7", Session: &emptySession{}}
	if tool.Check_permission(db, "user_manage", config.IP) {
		t.Fatal("fixture error: non-admin IP has user_manage permission")
	}
	invite_error_text := tool.Get_language(db, "invite_error", true)

	error_name, resolved_hash := route.User_register_invite(db, config, "issue-2672-invite-token")
	if error_name != "" || resolved_hash == "" {
		t.Fatalf("valid invite resolve = (%q, %q), want no error and a hash", error_name, resolved_hash)
	}
	result := route.Api_add_user_invite(config, "invited_user", "password123", "", "", resolved_hash)
	if result["response"] != "ok" {
		t.Fatalf("valid invite registration response = %v, want ok", result)
	}

	var count int
	if err := db.QueryRow("select count(*) from user_set where id = ? and name = 'invite'", invite_hash).Scan(&count); err != nil {
		t.Fatalf("count invite rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("valid invite was not consumed, remaining rows=%d", count)
	}

	error_name, resolved_hash = route.User_register_invite(db, config, "")
	if error_name != "invite error" || resolved_hash != "" {
		t.Fatalf("missing invite resolve = (%q, %q), want invite error", error_name, resolved_hash)
	}

	// Bypass CAPTCHA so the invite requirement itself is exercised.
	if _, err := db.Exec("insert into alist (name, acl) values ('ip', 'admin_default_feature')"); err != nil {
		t.Fatalf("grant captcha bypass: %v", err)
	}
	page := route.User_register_post(config, "no_invite_user", "password123", "password123", "", "")
	if !strings.Contains(page, invite_error_text) {
		t.Fatal("registration without an invite did not return the invite error page")
	}
	if err := db.QueryRow("select count(*) from user_set where id = ? and name = 'pw'", "no_invite_user").Scan(&count); err != nil {
		t.Fatalf("count user rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("registration without an invite created %d user rows, want 0", count)
	}
}
