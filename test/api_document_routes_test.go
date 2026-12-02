package test

import (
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
	if response, _ := created["response"].(string); response != "ok" {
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
	if response, _ := updated["response"].(string); response != "ok" {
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
	if response, _ := stale["response"].(string); response != "error" {
		t.Fatalf("conflict response = %v", stale)
	}
	if error_name, _ := stale["data"].(string); error_name != "edit conflict" {
		t.Fatalf("conflict error = %q", error_name)
	}
	if data, _ := tool.Get_data_content(db, "ApiDocTest"); data != "둘째 본문" {
		t.Fatalf("conflicting edit overwrote the document: %q", data)
	}

	// Delete the document.
	deleted := route.Api_document_delete_values(config, "ApiDocTest", url.Values{
		"send":  {"delete"},
		"agree": {"y"},
	})
	if response, _ := deleted["response"].(string); response != "ok" {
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
	if response, _ := result["response"].(string); response == "ok" {
		t.Fatalf("edit without permission succeeded")
	}
	if _, exists := tool.Get_data_content(db, "NoPermissionDoc"); exists {
		t.Fatalf("document created without permission")
	}
}

// Test_api_document_captcha checks that the document API keeps the captcha the
// web forms require for browser sessions and only exempts bot key requests.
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

	config := Identifier_config("bot_owner")
	values := url.Values{"data": {"captcha test"}}

	// A browser session (no bot key) must solve the captcha.
	if route.Api_document_captcha_check(config, values, false) {
		t.Fatalf("captcha was not required without a bot key")
	}

	// A bot key request is exempt.
	if !route.Api_document_captcha_check(config, values, true) {
		t.Fatalf("bot key request was asked for a captcha")
	}
}
