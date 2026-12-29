package test

import (
	"encoding/json"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_wiki_template_export_and_import(t *testing.T) {
	db := Audit_setup(t, "sqlite")
	defer tool.DB_close(db)
	Audit_seed_auth(db, t)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	exec("insert into user_set (name, id, data) values ('acl', 'regular_ip', 'user')")
	exec("insert into alist (name, acl) values ('template_group', 'edit')")
	exec("insert into alist (name, acl) values ('template_group', 'view')")
	exec("insert into alist (name, acl) values ('template_group', 'nothing')")
	for name, value := range map[string]string{
		"name":                       "Template Wiki",
		"frontpage":                  "TemplateMain",
		"frontpage_type":             "bbs",
		"auto_link":                  "on",
		"upload":                     "7",
		"encode":                     "sha3-salt",
		"trusted_proxies":            "127.0.0.1",
		"session_key":                "secret-session",
		"salt_key":                   "secret-salt",
		"smtp_pass":                  "secret-smtp",
		"wiki_access_password":       "secret-wiki-pass",
		"wiki_access_password_need":  "on",
		"body":                       "<b>phrase body</b>",
		"body_markup":                "html",
		"email_title":                "Template email",
		"user_document_view_acl_all": "user",
	} {
		exec("insert into other (name, data, coverage) values (?, ?, '')", name, value)
	}

	owner := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	regular := tool.Config{IP: "regular_ip", Session: &emptySession{}}

	exported, api_err := route.Api_wiki_template_export(owner, nil)
	if api_err != nil || exported.Response != tool.Api_status_ok || len(exported.Data) == 0 {
		t.Fatalf("export = %+v, err = %+v", exported, api_err)
	}
	decoded := route.Wiki_template_file{}
	if err := json.Unmarshal(exported.Data, &decoded); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if decoded.Version != 1 || decoded.Main["name"] != "Template Wiki" || decoded.Main["frontpage_type"] != "bbs" {
		t.Fatalf("exported main = %+v", decoded.Main)
	}
	if decoded.Phrase["body"] != "<b>phrase body</b>" || decoded.Phrase["body_markup"] != "html" {
		t.Fatalf("exported phrase = %+v", decoded.Phrase)
	}
	if got := decoded.Permission_group["template_group"]; len(got) != 2 || !tool.Arr_in_str(got, "edit") || !tool.Arr_in_str(got, "view") {
		t.Fatalf("exported template_group = %v", got)
	}
	if _, exists := decoded.Permission_group["owner"]; exists {
		t.Fatal("default owner group must not be exported")
	}
	exported_text := string(exported.Data)
	for _, secret := range []string{"encode", "trusted_proxies", "session_key", "salt_key", "smtp_pass", "wiki_access_password", "secret-smtp", "secret-session"} {
		if strings.Contains(exported_text, secret) {
			t.Fatalf("export leaked %q: %s", secret, exported_text)
		}
	}

	if _, api_err := route.Api_wiki_template_import(owner, exported.Data, nil); api_err != nil {
		t.Fatalf("round-trip import failed: %+v", api_err)
	}

	main_only, api_err := route.Api_wiki_template_export(owner, []string{"main"})
	if api_err != nil {
		t.Fatalf("selected export error: %+v", api_err)
	}
	main_decoded := route.Wiki_template_file{}
	if err := json.Unmarshal(main_only.Data, &main_decoded); err != nil {
		t.Fatalf("decode selected export: %v", err)
	}
	if main_decoded.Phrase != nil || main_decoded.Permission_group != nil {
		t.Fatalf("selected export included unselected sections: %+v", main_decoded)
	}

	if _, api_err := route.Api_wiki_template_export(regular, nil); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("regular export error = %+v, want require auth", api_err)
	}
	if _, api_err := route.Api_wiki_template_export(owner, []string{"unknown"}); api_err == nil {
		t.Fatal("unknown section export must fail")
	}

	template := route.Wiki_template_file{
		Version: 1,
		Main: map[string]string{
			"name":           "Imported Wiki",
			"frontpage":      "ImportedMain",
			"frontpage_type": "document",
			"auto_link":      "on",
		},
		Phrase: map[string]string{
			"email_title": "Imported email",
			"body":        "<i>imported body</i>",
			"body_markup": "html",
		},
		Permission_group: map[string][]string{
			"imported_group": {"edit", "view"},
		},
	}
	raw, err := json.Marshal(template)
	if err != nil {
		t.Fatalf("marshal import template: %v", err)
	}

	if _, api_err := route.Api_wiki_template_import(regular, raw, nil); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("regular import error = %+v, want require auth", api_err)
	}

	main_result, api_err := route.Api_wiki_template_import(owner, raw, []string{"main"})
	if api_err != nil || main_result.Response != tool.Api_status_ok || main_result.Imported == 0 {
		t.Fatalf("main import = %+v, err = %+v", main_result, api_err)
	}
	if got := tool.Get_setting_value_exact(db, "name", "", ""); got != "Imported Wiki" {
		t.Fatalf("imported name = %q", got)
	}
	if got := tool.Get_setting_value_exact(db, "email_title", "", ""); got != "Template email" {
		t.Fatalf("unselected phrase changed to %q", got)
	}
	if tool.Auth_group_exists(db, "imported_group") {
		t.Fatal("unselected permission group was imported")
	}

	all_result, api_err := route.Api_wiki_template_import(owner, raw, nil)
	if api_err != nil || all_result.Response != tool.Api_status_ok {
		t.Fatalf("full import = %+v, err = %+v", all_result, api_err)
	}
	if got := tool.Get_setting_value_exact(db, "email_title", "", ""); got != "Imported email" {
		t.Fatalf("imported email_title = %q", got)
	}
	if got := tool.Get_setting_value_exact(db, "body", "", ""); got != "<i>imported body</i>" {
		t.Fatalf("imported body = %q", got)
	}
	if got := tool.Get_setting_value_exact(db, "body_markup", "", ""); got != "html" {
		t.Fatalf("imported body_markup = %q", got)
	}
	if !tool.Auth_group_exists(db, "imported_group") {
		t.Fatal("imported permission group is missing")
	}
	permissions := tool.Get_auth_permission_list(db, "imported_group")
	if !tool.Arr_in_str(permissions, "edit") || !tool.Arr_in_str(permissions, "view") {
		t.Fatalf("imported group permissions = %v", permissions)
	}

	before_name := tool.Get_setting_value_exact(db, "name", "", "")
	invalid_cases := []route.Wiki_template_file{
		{
			Version: 1,
			Main:    map[string]string{"name": "Should Not Save", "encode": "sha256"},
		},
		{
			Version: 1,
			Main:    map[string]string{"name": "Should Not Save", "frontpage_type": "invalid"},
		},
		{
			Version: 1,
			Main:    map[string]string{"name": "Should Not Save"},
			Phrase:  map[string]string{"unknown_phrase": "x"},
		},
		{
			Version:          1,
			Main:             map[string]string{"name": "Should Not Save"},
			Permission_group: map[string][]string{"owner": {"owner"}},
		},
		{
			Version:          1,
			Main:             map[string]string{"name": "Should Not Save"},
			Permission_group: map[string][]string{"bad_permission_group": {"not_a_permission"}},
		},
	}
	for index, invalid_template := range invalid_cases {
		data, err := json.Marshal(invalid_template)
		if err != nil {
			t.Fatalf("marshal invalid case %d: %v", index, err)
		}
		if _, api_err := route.Api_wiki_template_import(owner, data, nil); api_err == nil {
			t.Fatalf("invalid case %d unexpectedly succeeded", index)
		}
		if got := tool.Get_setting_value_exact(db, "name", "", ""); got != before_name {
			t.Fatalf("invalid case %d partially changed name to %q", index, got)
		}
	}
	if _, api_err := route.Api_wiki_template_import(owner, []byte(`{"version":2}`), nil); api_err == nil {
		t.Fatal("invalid version unexpectedly succeeded")
	}
	if _, api_err := route.Api_wiki_template_import(owner, []byte(`{`), nil); api_err == nil {
		t.Fatal("malformed JSON unexpectedly succeeded")
	}
	if _, api_err := route.Api_wiki_template_import(owner, raw, []string{"main", "phrase"}); api_err != nil {
		t.Fatalf("multi-section import failed: %+v", api_err)
	}
}
