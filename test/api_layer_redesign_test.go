package test

import (
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Test_api_acl_check covers the read-only ACL API: it answers for the
// requester's identity and rejects empty resource names.
func Test_api_acl_check(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into acl (title, data, type) values ('SecretDoc', 'owner', 'view')"); err != nil {
		t.Fatalf("seed acl: %v", err)
	}

	admin := Identifier_config("admin_ip")
	regular := Identifier_config("regular_ip")

	result, api_err := route.Api_acl_check(admin, "SecretDoc", "view", "", "")
	if api_err != nil || result.Response != tool.Api_status_ok {
		t.Fatalf("admin acl check = %+v err %v", result, api_err)
	}
	if !result.Data {
		t.Fatalf("owner should pass the secret document view acl")
	}

	result, api_err = route.Api_acl_check(regular, "SecretDoc", "view", "", "")
	if api_err != nil || result.Data {
		t.Fatalf("regular acl check = %+v err %v, want denied", result, api_err)
	}

	if _, api_err := route.Api_acl_check(admin, "", "view", "", ""); api_err == nil {
		t.Fatalf("empty document name must fail")
	}
	if _, api_err := route.Api_acl_check(admin, "SecretDoc", "", "", ""); api_err == nil {
		t.Fatalf("empty tool name must fail")
	}
}

// Test_api_document_setting_get reads document settings through the API and
// enforces the render ACL of the document.
func Test_api_document_setting_get(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	admin := Identifier_config("admin_ip")
	regular := Identifier_config("regular_ip")

	if api_err := route.Api_w_set_put(admin, "SetDoc", "document_markup", "namumark"); api_err != nil {
		t.Fatalf("seed document_markup: %v", api_err)
	}
	result, api_err := route.Api_document_setting_get(admin, "SetDoc", "document_markup", "")
	if api_err != nil || result.Data != "namumark" {
		t.Fatalf("setting = %+v err %v", result, api_err)
	}

	if _, api_err := route.Api_document_setting_get(admin, "SetDoc", "acl_date", ""); api_err == nil {
		t.Fatalf("unknown setting key must be rejected")
	}
	if _, api_err := route.Api_document_setting_get(admin, "SetDoc", "last_edit", ""); api_err != nil {
		t.Fatalf("last_edit must be readable through the read list: %v", api_err)
	}
	if _, api_err := route.Api_document_setting_get(admin, "", "document_markup", ""); api_err == nil {
		t.Fatalf("empty document must be rejected")
	}

	if _, err := db.Exec("insert into acl (title, data, type) values ('HiddenSetDoc', 'owner', 'view')"); err != nil {
		t.Fatalf("seed acl: %v", err)
	}
	if _, api_err := route.Api_document_setting_get(regular, "HiddenSetDoc", "document_markup", ""); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("restricted render acl error = %v, want require auth", api_err)
	}
}

// Test_api_login_post covers the login API and its view wrapper.
func Test_api_login_post(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into alist (name, acl) values ('user', 'login_available')"); err != nil {
		t.Fatalf("seed user login permission: %v", err)
	}

	admin := Identifier_config("admin_ip")
	if api_err := route.Api_add_user(admin, "login_user", "password123", "", ""); api_err != nil {
		t.Fatalf("add user: %v", api_err)
	}

	login_config := Identifier_config("admin_ip")
	result, api_err := route.Api_login_post(login_config, "login_user", "password123", "")
	if api_err != nil || result.Response != tool.Api_status_ok || result.Next != "" {
		t.Fatalf("login = %+v err %v", result, api_err)
	}

	if _, api_err := route.Api_login_post(login_config, "login_user", "wrong", ""); api_err == nil || api_err.Code != "password error" {
		t.Fatalf("wrong password error = %v, want password error", api_err)
	}

	// View is a thin wrapper over the API and maps the error code to the page.
	if page := route.View_login_login_post_full(login_config, "login_user", "password123", ""); page == "" {
		t.Fatalf("login view returned empty page")
	}
}

// Test_api_register_post covers validation and creation through the API.
func Test_api_register_post(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	admin := Identifier_config("admin_ip")

	if _, api_err := route.Api_register_post(admin, "reg_user", "password123", "mismatch", "", ""); api_err == nil || api_err.Code != "password error" {
		t.Fatalf("mismatch error = %v, want password error", api_err)
	}

	result, api_err := route.Api_register_post(admin, "reg_user", "password123", "password123", "", "")
	if api_err != nil || result.Response != tool.Api_status_ok {
		t.Fatalf("register = %+v err %v", result, api_err)
	}

	exists := tool.Get_user_set_exists(db, "reg_user", "pw")
	if !exists {
		t.Fatalf("registered user has no password row")
	}

	// 이미 있는 사용자는 가입 검증에서 거부된다.
	if _, api_err := route.Api_register_post(admin, "reg_user", "password123", "password123", "", ""); api_err == nil {
		t.Fatalf("duplicate user must be rejected")
	}
}
