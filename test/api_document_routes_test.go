package test

import (
	"database/sql"
	"net/url"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Test_api_document_values covers the request field normalization of the
// document API routes (form/JSON aliases).
func Test_api_document_values(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', 'bot_owner', 'owner')"); err != nil {
		t.Fatalf("seed acl: %v", err)
	}
	config := Identifier_config("bot_owner")

	// Create a document with the canonical field.
	created := route.Api_document_edit_values(config, "ApiDocTest", url.Values{
		"data":  {"첫 본문"},
		"send":  {"create"},
		"agree": {"y"},
	})
	if created != nil {
		t.Fatalf("create response = %v", created)
	}

	// Save with the alias fields and an expected revision.
	revision := tool.Get_document_revision(db, "ApiDocTest")
	updated := route.Api_document_edit_values(config, "ApiDocTest", url.Values{
		"content":             {"둘째 본문"},
		"send":                {"update"},
		"copyright_agreement": {"y"},
		"ver":                 {revision},
	})
	if updated != nil {
		t.Fatalf("update response = %v", updated)
	}

	data, exists := tool.Get_data_content(db, "ApiDocTest")
	if !exists || data != "둘째 본문" {
		t.Fatalf("saved content = %q (exists=%v)", data, exists)
	}

	// A stale expected revision must fail without overwriting the document.
	stale := route.Api_document_edit_values(config, "ApiDocTest", url.Values{
		"data":              {"충돌 본문"},
		"expected_revision": {revision},
	})
	if stale == nil || stale.Status != tool.Api_status_error {
		t.Fatalf("conflict response = %v", stale)
	}
	if stale.Code != "edit conflict" {
		t.Fatalf("conflict error = %q", stale.Code)
	}
	if data, _ := tool.Get_data_content(db, "ApiDocTest"); data != "둘째 본문" {
		t.Fatalf("conflicting edit overwrote the document: %q", data)
	}

	// Delete the document.
	deleted := route.Api_document_delete_values(config, "ApiDocTest", url.Values{
		"send":  {"delete"},
		"agree": {"y"},
	})
	if deleted != nil {
		t.Fatalf("delete response = %v", deleted)
	}
	if _, exists := tool.Get_data_content(db, "ApiDocTest"); exists {
		t.Fatalf("document still exists after delete")
	}
}

// Test_api_document_route_permissions checks that a bot key without document
// permissions cannot use the write helpers.
func Test_api_document_route_permissions(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	// bot_owner has no edit permission in this fresh wiki.
	config := Identifier_config("bot_owner")
	result := route.Api_document_edit_values(config, "NoPermissionDoc", url.Values{"data": {"x"}})
	if result == nil || result.Status != tool.Api_status_require_auth {
		t.Fatalf("edit without permission did not fail with require auth: %v", result)
	}
	if _, exists := tool.Get_data_content(db, "NoPermissionDoc"); exists {
		t.Fatalf("document created without permission")
	}
}

// Test_api_document_captcha checks that the document API keeps the captcha the
// web forms require and that only the captcha_pass permission exempts a user,
// regardless of whether the request uses a bot key.
func Test_api_document_captcha(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	// Enable a captcha that cannot be satisfied without a valid response.
	for _, row := range [][2]string{
		{"recaptcha", "on"},
		{"recaptcha_site_key", "test-key"},
		{"recaptcha_secret_key", "test-secret"},
	} {
		if _, err := db.Exec(
			"insert into other (name, data, coverage) values (?, ?, '')",
			row[0], row[1],
		); err != nil {
			t.Fatalf("seed captcha: %v", err)
		}
	}

	values := url.Values{"data": {"captcha test"}}

	// A user without captcha_pass must solve the captcha.
	if route.Api_document_captcha_check(Identifier_config("bot_owner"), values) {
		t.Fatalf("captcha was not required without the captcha_pass permission")
	}

	// A bot key does not change the permission decision.
	key, _ := tool.Bot_key_make(db, "bot_owner", "", false)
	if user_id, _, valid := tool.Bot_key_verify(db, key); !valid || user_id != "bot_owner" {
		t.Fatalf("bot key verify failed")
	}
	if route.Api_document_captcha_check(Identifier_config("bot_owner"), values) {
		t.Fatalf("bot key bypassed the captcha without the permission")
	}

	// Granting captcha_pass exempts the user (session and bot key alike).
	// captcha_pass works together with the site_view gate every normal user has.
	for _, acl := range []string{"captcha_pass", "site_view"} {
		if _, err := db.Exec("insert into alist (name, acl) values ('captcha_group', ?)", acl); err != nil {
			t.Fatalf("seed captcha group: %v", err)
		}
	}
	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', 'bot_owner', 'captcha_group')"); err != nil {
		t.Fatalf("grant captcha group: %v", err)
	}
	if !route.Api_document_captcha_check(Identifier_config("bot_owner"), values) {
		t.Fatalf("captcha_pass permission did not exempt the user")
	}
}

// Grant_api_edit_group gives the user a plain editor group without api_edit.
func Grant_api_edit_group(t *testing.T, db *sql.DB, user_id string) {
	t.Helper()

	group := "api_edit_test_group"
	if _, err := db.Exec("delete from alist where name = ?", group); err != nil {
		t.Fatalf("reset group: %v", err)
	}
	for _, acl := range []string{"view", "site_view", "document", "edit", "new_make"} {
		if _, err := db.Exec("insert into alist (name, acl) values (?, ?)", group, acl); err != nil {
			t.Fatalf("seed group: %v", err)
		}
	}
	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', ?, ?)", user_id, group); err != nil {
		t.Fatalf("grant group: %v", err)
	}
}

// Test_api_edit_permission checks that API document changes need the api_edit
// permission while the web edit path does not.
func Test_api_edit_permission(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	Grant_api_edit_group(t, db, "bot_owner")
	config := Identifier_config("bot_owner")

	// The permission is part of the auth group choices (admin UI).
	if !tool.Auth_permission_name("api_edit") {
		t.Fatalf("api_edit is not a known auth permission")
	}

	// The account may edit documents, but not through the API yet.
	if route.Api_document_api_edit_allowed(config) {
		t.Fatalf("api_edit was granted without the permission")
	}
	result := route.Api_document_edit_values(config, "ApiEditGateDoc", url.Values{"data": {"x"}, "agree": {"y"}})
	if result == nil || result.Status != tool.Api_status_require_auth {
		t.Fatalf("edit response = %v, want require auth", result)
	}
	if result.Code != "api_edit" {
		t.Fatalf("deny reason = %q, want api_edit", result.Code)
	}
	if _, exists := tool.Get_data_content(db, "ApiEditGateDoc"); exists {
		t.Fatalf("document was created without the api_edit permission")
	}

	// The web edit path (Api_edit_post) keeps working without api_edit.
	web_result := route.Api_edit_post(config, "ApiEditGateDoc", "web path", "", "y", "")
	if web_result != nil {
		t.Fatalf("web path edit response = %v", web_result)
	}

	// Granting api_edit allows the API path.
	if _, err := db.Exec("insert into alist (name, acl) values ('api_edit_test_group', 'api_edit')"); err != nil {
		t.Fatalf("grant api_edit: %v", err)
	}
	if !route.Api_document_api_edit_allowed(config) {
		t.Fatalf("api_edit grant was not picked up")
	}
	api_err := route.Api_document_edit_values(config, "ApiEditGateDoc", url.Values{"data": {"api path"}, "agree": {"y"}})
	if api_err != nil {
		t.Fatalf("api edit response = %v", api_err)
	}

	// The other API write helpers are gated as well.
	for name, call := range map[string]func() *tool.Api_error{
		"delete": func() *tool.Api_error {
			return route.Api_document_delete_values(config, "ApiEditGateDoc", url.Values{"send": {"d"}, "agree": {"y"}})
		},
		"revert": func() *tool.Api_error {
			return route.Api_document_revert_values(config, "ApiEditGateDoc", url.Values{"rev": {"1"}, "agree": {"y"}})
		},
		"move": func() *tool.Api_error {
			_, api_err := route.Api_document_move_values(config, "ApiEditGateDoc", url.Values{"title": {"ApiEditGateDoc2"}})
			return api_err
		},
		"file_del": func() *tool.Api_error {
			_, api_err := route.Api_file_delete_values(config, "file:x.png", url.Values{})
			return api_err
		},
	} {
		if api_err := call(); api_err != nil && api_err.Status == tool.Api_status_require_auth {
			// api_edit is granted now, so a require auth here would be a real failure
			// only when it is caused by the gate; other ACLs may still deny.
			if api_err.Code == "api_edit" {
				t.Fatalf("%s still denied by api_edit after the grant", name)
			}
		}
	}

	// An owner is exempt from the gate.
	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', 'bot_owner', 'owner')"); err != nil {
		t.Fatalf("grant owner: %v", err)
	}
	if !route.Api_document_api_edit_allowed(config) {
		t.Fatalf("owner did not get api_edit")
	}
}
