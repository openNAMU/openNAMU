package test

import (
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_document_setting_rev_read(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	admin := Identifier_config("admin_ip")
	if api_err := route.Api_w_set_put(admin, "RevDoc", "document_markup", "namumark"); api_err != nil {
		t.Fatalf("set current setting: %v", api_err)
	}
	if _, err := db.Exec("insert into data_set (doc_name, doc_rev, set_name, set_data) values ('RevDoc', '1', 'document_markup', 'markdown')"); err != nil {
		t.Fatalf("seed revision setting: %v", err)
	}

	current, api_err := route.Api_document_setting_get(admin, "RevDoc", "document_markup", "")
	if api_err != nil || current.Data != "namumark" {
		t.Fatalf("current setting = %+v err %v", current, api_err)
	}
	old, api_err := route.Api_document_setting_get(admin, "RevDoc", "document_markup", "1")
	if api_err != nil || old.Data != "markdown" {
		t.Fatalf("revision setting = %+v err %v", old, api_err)
	}
}

func Test_acl_check_target_requires_permission(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into acl (title, data, type) values ('AclTargetDoc', 'owner', 'view')"); err != nil {
		t.Fatalf("seed acl: %v", err)
	}

	admin := Identifier_config("admin_ip")
	regular := Identifier_config("regular_ip")

	if _, api_err := route.Api_acl_check(regular, "AclTargetDoc", "view", "", "admin_ip"); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("regular target lookup error = %v, want require auth", api_err)
	}
	result, api_err := route.Api_acl_check(admin, "AclTargetDoc", "view", "", "admin_ip")
	if api_err != nil || !result.Data {
		t.Fatalf("admin target lookup = %+v err %v", result, api_err)
	}
	result, api_err = route.Api_acl_check(admin, "AclTargetDoc", "view", "", "regular_ip")
	if api_err != nil || result.Data {
		t.Fatalf("admin target regular lookup = %+v err %v, want denied", result, api_err)
	}
}

func Test_skin_main_setting_read_and_validate(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	user_config := Identifier_config("skin_user")
	if result := route.Api_user_setting_skin_set_main(user_config); result.Response != tool.Api_status_ok || result.Data == nil {
		t.Fatalf("read skin main result = %+v", result)
	}
	if result := route.Api_user_setting_skin_set_main(Identifier_config("1.2.3.4")); result.Response != tool.Api_status_require_auth {
		t.Fatalf("anonymous read = %+v, want require auth", result)
	}

	if api_err := route.Api_user_setting_skin_set_main_post(user_config, map[string]string{"main_css_bold": "normal"}); api_err != nil {
		t.Fatalf("save skin main: %v", api_err)
	}
	if api_err := route.Api_user_setting_skin_set_main_post(user_config, map[string]string{"main_css_bold": "evil"}); api_err == nil {
		t.Fatalf("invalid skin choice must be rejected")
	}
	result := route.Api_user_setting_skin_set_main(user_config)
	if result.Response != tool.Api_status_ok || result.Data["main_css_bold"] != "normal" {
		t.Fatalf("saved skin main = %+v", result)
	}
}

func Test_func_ban_and_skin_name(t *testing.T) {
	Setup_raw_test_db(t)

	admin := Identifier_config("admin_ip")
	ban := route.Api_func_ban(admin, "", "")
	if ban.Response != tool.Api_status_ok || ban.Ban != "" {
		t.Fatalf("admin ban = %+v", ban)
	}
	login_ban := route.Api_func_ban(admin, "", "login")
	if login_ban.Response != tool.Api_status_ok {
		t.Fatalf("login ban response = %+v", login_ban)
	}

	skin := route.Api_func_skin_name(admin, "")
	if skin.Response != tool.Api_status_ok || skin.Data == "" {
		t.Fatalf("skin name = %+v", skin)
	}
	template := route.Api_func_skin_name(admin, "0")
	if template.Response != tool.Api_status_ok || template.Data != "views/"+skin.Data+"/index.html" {
		t.Fatalf("skin template = %+v", template)
	}
}

func Test_wiki_set_filtered(t *testing.T) {
	Setup_raw_test_db(t)

	config := Identifier_config("admin_ip")
	set_result := route.Api_wiki_set(config)
	if set_result.Response != tool.Api_status_ok || set_result.Data == nil {
		t.Fatalf("wiki set = %+v", set_result)
	}
	for _, key := range []string{"skin", "wiki_name", "license", "logo", "head", "top_menu"} {
		if _, ok := set_result.Data[key]; !ok {
			t.Fatalf("wiki set missing %q: %+v", key, set_result.Data)
		}
	}

	custom_result := route.Api_wiki_custom(config)
	if custom_result.Response != tool.Api_status_ok || custom_result.Data == nil {
		t.Fatalf("wiki custom = %+v", custom_result)
	}
	for _, key := range []string{"user_email", "user_head", "user_acl_list"} {
		if _, ok := custom_result.Data[key]; ok {
			t.Fatalf("wiki custom must not expose %q", key)
		}
	}
	if _, ok := custom_result.Data["user_name"]; !ok {
		t.Fatalf("wiki custom missing user_name: %+v", custom_result.Data)
	}
}

func Test_ai_prompt_permission_and_disabled(t *testing.T) {
	Setup_raw_test_db(t)

	regular := Identifier_config("regular_ip")
	if result := route.Api_ai_prompt_post(regular, "hello", ""); result.Response != tool.Api_status_require_auth {
		t.Fatalf("regular ai prompt = %+v, want require auth", result)
	}

	admin := Identifier_config("admin_ip")
	if result := route.Api_ai_prompt_post(admin, "", ""); result.Response != tool.Api_status_invalid {
		t.Fatalf("empty prompt = %+v, want invalid", result)
	}
	if result := route.Api_ai_prompt_post(admin, "hello", ""); result.Response != tool.Api_status_error || result.Data != "ai disabled" {
		t.Fatalf("disabled ai prompt = %+v", result)
	}
}

func Test_func_llm_requires_login_and_key(t *testing.T) {
	Setup_raw_test_db(t)

	anonymous := Identifier_config("1.2.3.4")
	if result := route.Api_func_llm(anonymous, "hello"); result.Response != tool.Api_status_require_auth {
		t.Fatalf("anonymous llm = %+v, want require auth", result)
	}

	user_config := Identifier_config("llm_user")
	if result := route.Api_func_llm(user_config, "hello"); result.Response != tool.Api_status_error || result.Data != "invalid data" {
		t.Fatalf("keyless llm = %+v, want invalid data", result)
	}
}
