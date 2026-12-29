package test

import (
	"database/sql"
	"net/url"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Custom_title_test_backends() []string {
	return []string{"sqlite", "turso"}
}

func Custom_title_test_setup(t *testing.T, backend string) *sql.DB {
	t.Helper()
	db := Audit_setup(t, backend)
	Audit_seed_auth(db, t)
	return db
}

func Custom_title_test_create_user(t *testing.T, db *sql.DB, user_name string) {
	t.Helper()
	if _, err := db.Exec("insert into user_set (name, id, data) values ('pw', ?, 'x')", user_name); err != nil {
		t.Fatalf("create user %s: %v", user_name, err)
	}
}

func Custom_title_test_admin_config() tool.Config {
	return tool.Config{IP: "admin_ip", Session: &emptySession{}}
}

func Custom_title_test_create(t *testing.T, db *sql.DB, label string, conditions string) string {
	t.Helper()
	api_err := route.Api_custom_title_post(Custom_title_test_admin_config(), map[string]string{
		"action":     "save",
		"label":      label,
		"conditions": conditions,
	})
	if api_err != nil {
		t.Fatalf("create custom title %q: %#v", label, api_err)
	}
	for _, title := range tool.Custom_title_list(db) {
		if title.Label == label {
			return title.Id
		}
	}
	t.Fatalf("created custom title %q not found", label)
	return ""
}

func Custom_title_test_labels(t *testing.T, db *sql.DB, user_name string) map[string]bool {
	t.Helper()
	labels := map[string]bool{}
	for _, title := range tool.Custom_title_eligible_list(db, user_name) {
		labels[title.Label] = true
	}
	return labels
}

func Test_Custom_title_get_bbs_post_count(t *testing.T) {
	for _, backend := range Custom_title_test_backends() {
		t.Run(backend, func(t *testing.T) {
			db := Custom_title_test_setup(t, backend)
			rows := [][4]string{
				{"user_id", "1", "1", "post_user"},
				{"user_id", "2", "2", "post_user"},
				{"user_id", "3", "-1", "post_user"},
				{"user_id", "4", "0", "post_user"},
				{"user_id", "5", "-2", "post_user"},
				{"user_id", "6", "1", "other_user"},
				{"comment_user_id", "1", "-1-3", "post_user"},
			}
			for _, row := range rows {
				if _, err := db.Exec(
					"insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)",
					row[0], row[1], row[2], row[3],
				); err != nil {
					t.Fatalf("seed bbs_data: %v", err)
				}
			}
			if got := tool.Get_bbs_post_count(db, "post_user"); got != "3" {
				t.Fatalf("Get_bbs_post_count = %q, want 3", got)
			}
			if got := tool.Get_bbs_post_count(db, "other_user"); got != "1" {
				t.Fatalf("Get_bbs_post_count other = %q, want 1", got)
			}
			if got := tool.Get_bbs_post_count(db, ""); got != "0" {
				t.Fatalf("Get_bbs_post_count empty = %q, want 0", got)
			}
		})
	}
}

func Test_Custom_title_definition_crud_and_validation(t *testing.T) {
	for _, backend := range Custom_title_test_backends() {
		t.Run(backend, func(t *testing.T) {
			db := Custom_title_test_setup(t, backend)
			Custom_title_test_create_user(t, db, "title_user")

			unauth_err := route.Api_custom_title_post(tool.Config{IP: "not_admin", Session: &emptySession{}}, map[string]string{
				"action": "save",
				"label":  "unauthorized",
			})
			if unauth_err == nil || unauth_err.Status != tool.Api_status_require_auth {
				t.Fatalf("unauthorized create error = %#v", unauth_err)
			}

			invalid_cases := []map[string]string{
				{"action": "save", "label": "   "},
				{"action": "save", "label": "line\nbreak"},
				{"action": "save", "label": strings.Repeat("a", 65)},
				{"action": "save", "label": "invalid edit", "conditions": "edit nope"},
				{"action": "save", "label": "negative edit", "conditions": "edit -1"},
				{"action": "save", "label": "invalid type", "conditions": "unknown 1"},
				{"action": "save", "label": "invalid group", "conditions": "group missing_group"},
				{"action": "save", "label": "extra fields", "conditions": "edit 1 2"},
				{"action": "save", "label": "🌳"},
				{"action": "unknown", "label": "unknown action"},
			}
			for _, form := range invalid_cases {
				api_err := route.Api_custom_title_post(Custom_title_test_admin_config(), form)
				if api_err == nil || api_err.Code != "custom title configuration" {
					t.Fatalf("invalid form %#v error = %#v", form, api_err)
				}
			}
			if len(tool.Custom_title_list(db)) != 0 {
				t.Fatal("invalid definition attempts saved custom titles")
			}

			title_id := Custom_title_test_create(t, db, "테스트 칭호", "edit 2\npost 1\ndiscussion 3\nlevel 5\ngroup trust_a\nedit 2\r\n")
			titles := tool.Custom_title_list(db)
			if len(titles) != 1 || titles[0].Id != title_id || titles[0].Label != "테스트 칭호" {
				t.Fatalf("custom title list = %#v", titles)
			}
			want_conditions := []string{"edit 2", "post 1", "discussion 3", "level 5", "group trust_a"}
			if strings.Join(titles[0].Conditions, "|") != strings.Join(want_conditions, "|") {
				t.Fatalf("conditions = %v, want %v", titles[0].Conditions, want_conditions)
			}
			other_count := 0
			if err := db.QueryRow("select count(*) from other where name = 'custom_title_condition' and coverage = ?", title_id).Scan(&other_count); err != nil {
				t.Fatalf("count conditions: %v", err)
			}
			if other_count != len(want_conditions) {
				t.Fatalf("stored condition rows = %d, want %d", other_count, len(want_conditions))
			}

			duplicate_err := route.Api_custom_title_post(Custom_title_test_admin_config(), map[string]string{
				"action": "save",
				"label":  "테스트 칭호",
			})
			if duplicate_err == nil || duplicate_err.Code != "custom title configuration" {
				t.Fatalf("duplicate label error = %#v", duplicate_err)
			}

			if _, err := db.Exec("insert into user_set (name, id, data) values ('user_title', 'title_user', '테스트 칭호')"); err != nil {
				t.Fatalf("seed selected title: %v", err)
			}
			if err := route.Api_custom_title_grant_post(Custom_title_test_admin_config(), map[string]string{
				"action":    "grant",
				"title_id":  title_id,
				"user_name": "title_user",
			}); err != nil {
				t.Fatalf("grant title before rename: %#v", err)
			}
			rename_err := route.Api_custom_title_post(Custom_title_test_admin_config(), map[string]string{
				"action":     "save",
				"id":         title_id,
				"label":      "바뀐 칭호",
				"conditions": "post 2",
			})
			if rename_err != nil {
				t.Fatalf("rename custom title: %#v", rename_err)
			}
			if got := tool.Get_user_set_data(db, "title_user", "user_title"); got != "바뀐 칭호" {
				t.Fatalf("renamed user_title = %q, want 바뀐 칭호", got)
			}
			renamed, exists := tool.Custom_title_get(db, title_id)
			if !exists || renamed.Label != "바뀐 칭호" || strings.Join(renamed.Conditions, "|") != "post 2" {
				t.Fatalf("renamed title = %#v, exists = %v", renamed, exists)
			}
			old_count := 0
			if err := db.QueryRow("select count(*) from other where name = 'custom_title_condition' and coverage = ? and data = 'edit 2'", title_id).Scan(&old_count); err != nil {
				t.Fatalf("count old conditions: %v", err)
			}
			if old_count != 0 {
				t.Fatal("old condition survived title update")
			}

			delete_err := route.Api_custom_title_post(Custom_title_test_admin_config(), map[string]string{
				"action": "delete",
				"id":     title_id,
			})
			if delete_err != nil {
				t.Fatalf("delete custom title: %#v", delete_err)
			}
			if _, exists := tool.Custom_title_get(db, title_id); exists {
				t.Fatal("deleted custom title still exists")
			}
			if got := tool.Get_user_set_data(db, "title_user", "user_title"); got != "" {
				t.Fatalf("deleted title selection = %q, want empty", got)
			}
			leftover_count := 0
			if err := db.QueryRow("select count(*) from user_set where name in ('custom_title_grant', 'custom_title_revoke') and data = ?", title_id).Scan(&leftover_count); err != nil {
				t.Fatalf("count deleted title grants: %v", err)
			}
			if leftover_count != 0 {
				t.Fatalf("deleted title left %d grant/revoke rows", leftover_count)
			}
		})
	}
}

func Test_Custom_title_dynamic_eligibility_conditions(t *testing.T) {
	for _, backend := range Custom_title_test_backends() {
		t.Run(backend, func(t *testing.T) {
			db := Custom_title_test_setup(t, backend)
			Custom_title_test_create_user(t, db, "eligible_user")
			if _, err := db.Exec("insert into alist (name, acl) values ('user', 'rankup')"); err != nil {
				t.Fatalf("grant rankup permission: %v", err)
			}
			if _, err := db.Exec("insert into other (name, data, coverage) values ('rankup_condition', 'edit 1', 'trust_a')"); err != nil {
				t.Fatalf("seed rankup condition: %v", err)
			}

			Custom_title_test_create(t, db, "편집", "edit 2")
			Custom_title_test_create(t, db, "게시글", "post 2")
			Custom_title_test_create(t, db, "토론", "discussion 2")
			Custom_title_test_create(t, db, "레벨", "level 5")
			Custom_title_test_create(t, db, "승급", "group trust_a")
			Custom_title_test_create(t, db, "복합", "edit 1\npost 1")

			if got := Custom_title_test_labels(t, db, "eligible_user"); len(got) != 0 {
				t.Fatalf("unexpected initial eligible titles: %v", got)
			}

			for i := 0; i < 2; i++ {
				if _, err := db.Exec(
					"insert into history (title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?)",
					"doc", "data", "2026-01-01 00:00:00", "eligible_user", "", "0", "", "",
				); err != nil {
					t.Fatalf("seed history: %v", err)
				}
			}
			labels := Custom_title_test_labels(t, db, "eligible_user")
			if !labels["편집"] || !labels["승급"] {
				t.Fatalf("after history eligible titles = %v", labels)
			}
			if labels["게시글"] || labels["토론"] || labels["레벨"] || labels["복합"] {
				t.Fatalf("unexpected titles after history: %v", labels)
			}

			for i := 0; i < 2; i++ {
				set_id := "1"
				set_code := "1" + string(rune('0'+i))
				if i == 1 {
					set_id = "-1"
				}
				if _, err := db.Exec(
					"insert into bbs_data (set_name, set_code, set_id, set_data) values ('user_id', ?, ?, ?)",
					set_code, set_id, "eligible_user",
				); err != nil {
					t.Fatalf("seed bbs post: %v", err)
				}
				if _, err := db.Exec(
					"insert into bbs_data (set_name, set_code, set_id, set_data) values ('comment_user_id', ?, ?, ?)",
					set_code, "-1-1", "eligible_user",
				); err != nil {
					t.Fatalf("seed discussion: %v", err)
				}
			}
			labels = Custom_title_test_labels(t, db, "eligible_user")
			if !labels["게시글"] || !labels["토론"] || !labels["복합"] {
				t.Fatalf("after bbs activity eligible titles = %v", labels)
			}

			if _, err := db.Exec("insert into user_set (name, id, data) values ('level', 'eligible_user', '5')"); err != nil {
				t.Fatalf("seed level: %v", err)
			}
			labels = Custom_title_test_labels(t, db, "eligible_user")
			if !labels["레벨"] {
				t.Fatalf("after level eligible titles = %v", labels)
			}

		})
	}
}

func Test_Custom_title_manual_grant_revoke_and_selection(t *testing.T) {
	for _, backend := range Custom_title_test_backends() {
		t.Run(backend, func(t *testing.T) {
			db := Custom_title_test_setup(t, backend)
			Custom_title_test_create_user(t, db, "grant_user")
			condition_id := Custom_title_test_create(t, db, "조건 칭호", "edit 5")
			manual_id := Custom_title_test_create(t, db, "수동 칭호", "")

			unauth_err := route.Api_custom_title_grant_post(tool.Config{IP: "not_admin", Session: &emptySession{}}, map[string]string{
				"action":    "grant",
				"title_id":  manual_id,
				"user_name": "grant_user",
			})
			if unauth_err == nil || unauth_err.Status != tool.Api_status_require_auth {
				t.Fatalf("unauthorized grant error = %#v", unauth_err)
			}
			for _, form := range []map[string]string{
				{"action": "bad", "title_id": manual_id, "user_name": "grant_user"},
				{"action": "grant", "title_id": "missing", "user_name": "grant_user"},
				{"action": "grant", "title_id": manual_id, "user_name": "1.2.3.4"},
				{"action": "grant", "title_id": manual_id, "user_name": "no_such_user"},
			} {
				api_err := route.Api_custom_title_grant_post(Custom_title_test_admin_config(), form)
				if api_err == nil || api_err.Code != "custom title grant" {
					t.Fatalf("invalid grant form %#v error = %#v", form, api_err)
				}
			}

			labels := Custom_title_test_labels(t, db, "grant_user")
			if labels["조건 칭호"] || labels["수동 칭호"] {
				t.Fatalf("manual-only title initially eligible: %v", labels)
			}
			set_err := route.Api_user_setting_post(tool.Config{IP: "grant_user", Session: &emptySession{}}, url.Values{"user_title": {"수동 칭호"}})
			if set_err != nil {
				t.Fatalf("set ineligible title: %#v", set_err)
			}
			if got := tool.Get_user_title(db, "grant_user"); got != "" {
				t.Fatalf("ineligible title stored: %q", got)
			}

			if api_err := route.Api_custom_title_grant_post(Custom_title_test_admin_config(), map[string]string{
				"action": "grant", "title_id": condition_id, "user_name": "grant_user",
			}); api_err != nil {
				t.Fatalf("grant condition title: %#v", api_err)
			}
			if labels := Custom_title_test_labels(t, db, "grant_user"); !labels["조건 칭호"] {
				t.Fatalf("manually granted condition title not eligible: %v", labels)
			}
			if api_err := route.Api_custom_title_grant_post(Custom_title_test_admin_config(), map[string]string{
				"action": "grant", "title_id": manual_id, "user_name": "grant_user",
			}); api_err != nil {
				t.Fatalf("grant manual title: %#v", api_err)
			}
			if set_err := route.Api_user_setting_post(tool.Config{IP: "grant_user", Session: &emptySession{}}, url.Values{"user_title": {"조건 칭호"}}); set_err != nil {
				t.Fatalf("select granted title: %#v", set_err)
			}
			if got := tool.Get_user_title(db, "grant_user"); got != "조건 칭호" {
				t.Fatalf("selected title = %q", got)
			}

			if api_err := route.Api_custom_title_grant_post(Custom_title_test_admin_config(), map[string]string{
				"action": "revoke", "title_id": condition_id, "user_name": "grant_user",
			}); api_err != nil {
				t.Fatalf("revoke condition title: %#v", api_err)
			}
			if got := tool.Get_user_title(db, "grant_user"); got != "" {
				t.Fatalf("revoked title selection remains: %q", got)
			}
			if labels := Custom_title_test_labels(t, db, "grant_user"); labels["조건 칭호"] {
				t.Fatalf("revoked title still eligible: %v", labels)
			}

			for i := 0; i < 5; i++ {
				if _, err := db.Exec(
					"insert into history (title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?)",
					"doc", "data", "2026-01-01 00:00:00", "grant_user", "", "0", "", "",
				); err != nil {
					t.Fatalf("seed history for grant user: %v", err)
				}
			}
			if labels := Custom_title_test_labels(t, db, "grant_user"); labels["조건 칭호"] {
				t.Fatalf("revoked title became eligible despite revoke override: %v", labels)
			}
			if api_err := route.Api_custom_title_grant_post(Custom_title_test_admin_config(), map[string]string{
				"action": "clear", "title_id": condition_id, "user_name": "grant_user",
			}); api_err != nil {
				t.Fatalf("clear title override: %#v", api_err)
			}
			if labels := Custom_title_test_labels(t, db, "grant_user"); !labels["조건 칭호"] {
				t.Fatalf("cleared title not eligible from conditions: %v", labels)
			}
		})
	}
}

func Test_Custom_title_view_selection_and_escaping(t *testing.T) {
	for _, backend := range Custom_title_test_backends() {
		t.Run(backend, func(t *testing.T) {
			db := Custom_title_test_setup(t, backend)
			Custom_title_test_create_user(t, db, "escape_user")
			label := `<b>bad</b> title`
			title_id := Custom_title_test_create(t, db, label, "")

			if api_err := route.Api_custom_title_grant_post(Custom_title_test_admin_config(), map[string]string{
				"action": "grant", "title_id": title_id, "user_name": "escape_user",
			}); api_err != nil {
				t.Fatalf("grant escaping title: %#v", api_err)
			}
			if api_err := route.Api_user_setting_post(tool.Config{IP: "escape_user", Session: &emptySession{}}, url.Values{"user_title": {label}}); api_err != nil {
				t.Fatalf("select escaping title: %#v", api_err)
			}
			rendered := tool.IP_parser(db, "escape_user", "127.0.0.1")
			if strings.Contains(rendered, "<b>bad</b>") || !strings.Contains(rendered, "&lt;b&gt;bad&lt;/b&gt;") {
				t.Fatalf("custom title not escaped in IP_parser: %q", rendered)
			}

			page := route.View_setting_custom_title(tool.Config{IP: "admin_ip", Session: &emptySession{}})
			if !strings.Contains(page, `name="conditions"`) || !strings.Contains(page, `name="label"`) {
				t.Fatal("custom title settings page missing form fields")
			}
			if strings.Contains(page, label) || !strings.Contains(page, tool.HTML_escape(label)) {
				t.Fatal("custom title settings page did not escape title label")
			}
			if !strings.Contains(page, tool.Get_language(db, "custom_title_setting", true)) {
				t.Fatal("custom title settings page missing translated title")
			}

			legacy_err := route.Api_user_setting_post(tool.Config{IP: "escape_user", Session: &emptySession{}}, url.Values{"user_title": {"🌳"}})
			if legacy_err != nil {
				t.Fatalf("legacy title selection: %#v", legacy_err)
			}
			if got := tool.Get_user_title(db, "escape_user"); got != "🌳" {
				t.Fatalf("legacy title stored = %q", got)
			}

			_ = route.View_setting_custom_title_post(Custom_title_test_admin_config(), map[string]string{
				"action": "save", "label": "view title", "conditions": "",
			})
			found_view_title := false
			for _, title := range tool.Custom_title_list(db) {
				if title.Label == "view title" {
					found_view_title = true
				}
			}
			if !found_view_title {
				t.Fatal("custom title view post did not create title")
			}
			if _, exists := tool.Custom_title_get(db, title_id); !exists {
				t.Fatal("existing title disappeared after view post")
			}
			error_page := route.View_setting_custom_title_post(Custom_title_test_admin_config(), map[string]string{
				"action": "save", "label": "🌳",
			})
			if !strings.Contains(error_page, tool.Get_language(db, "custom_title_config_error", true)) {
				t.Fatal("custom title view post did not render configuration error")
			}
		})
	}
}
