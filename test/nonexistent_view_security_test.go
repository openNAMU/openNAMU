package test

import (
	"strings"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_view_not_exist_suspicious_classifier(t *testing.T) {
	for _, doc_name := range []string{
		".env",
		"wp-admin/setup.php",
		"../etc/passwd",
		"%2e%2e%2f",
		"foo union select bar",
		"example/.git/config",
		"wp-login.php",
		"phpmyadmin/index.php",
		"foo%00bar",
	} {
		if !tool.Document_view_name_suspicious(doc_name) {
			t.Errorf("expected suspicious document name: %q", doc_name)
		}
	}

	for _, doc_name := range []string{
		"없는문서",
		"Help:Manual",
		"A/B",
		"정상.문서",
		"MyPage",
		"2e2e-notes",
	} {
		if tool.Document_view_name_suspicious(doc_name) {
			t.Errorf("unexpected suspicious document name: %q", doc_name)
		}
	}
}

func Test_list_view_not_exist_security_split_and_delete(t *testing.T) {
	for _, backend := range []string{"sqlite", "turso"} {
		t.Run(backend, func(t *testing.T) {
			db := Audit_setup(t, backend)
			Audit_seed_auth(db, t)

			execute := func(query string, args ...any) {
				t.Helper()
				if _, err := db.Exec(query, args...); err != nil {
					t.Fatalf("exec %q: %v", query, err)
				}
			}
			insert_view := func(doc_name string, doc_rev string, count string) {
				t.Helper()
				execute(
					"insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, ?, 'view_count', ?)",
					doc_name, doc_rev, count,
				)
			}
			row_count := func(doc_name string) int {
				t.Helper()
				var count int
				if err := db.QueryRow(
					"select count(*) from data_set where doc_name = ? and set_name = 'view_count'",
					doc_name,
				).Scan(&count); err != nil {
					t.Fatalf("count query for %q: %v", doc_name, err)
				}
				return count
			}
			data_map := func(data [][]string) map[string]string {
				t.Helper()
				result := map[string]string{}
				for _, row := range data {
					if len(row) >= 2 {
						result[row[0]] = row[1]
					}
				}
				return result
			}

			today := tool.Get_date()
			yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
			insert_view("NormalMissing", today, "3")
			insert_view("NormalMissing", yesterday, "2")
			insert_view("NormalMissing", "", "9")
			insert_view("AnotherMissing", today, "1")
			insert_view("2e2e-notes", today, "4")
			insert_view("wp-admin", today, "50")
			insert_view("wp-admin", "", "999")
			insert_view("../etc/passwd", today, "40")
			insert_view(".env", today, "30")
			insert_view(".env", "", "30")
			insert_view(".env", tool.Get_month(), "30")
			insert_view("%2e%2e%2f", today, "20")

			execute("insert into data (title, data, type) values (?, ?, '')", "wp-admin", "existing document")
			execute("insert into data (title, data, type) values (?, ?, '')", "NormalExisting", "existing normal document")

			owner := tool.Config{IP: "admin_ip", Session: &emptySession{}}
			other := tool.Config{IP: "other_ip", Session: &emptySession{}}

			normal_result := route.Api_list_view_not_exist_page(owner, "1")
			if normal_result.Response != tool.Api_status_ok {
				t.Fatalf("normal list response = %q, want ok", normal_result.Response)
			}
			normal_data := data_map(normal_result.Data)
			if normal_data["NormalMissing"] != "5" || normal_data["AnotherMissing"] != "1" || normal_data["2e2e-notes"] != "4" {
				t.Fatalf("normal list = %#v, want normal missing documents with summed views", normal_result.Data)
			}
			for _, doc_name := range []string{"wp-admin", "../etc/passwd", ".env", "%2e%2e%2f", "NormalExisting"} {
				if _, exists := normal_data[doc_name]; exists {
					t.Fatalf("normal list unexpectedly contains %q: %#v", doc_name, normal_result.Data)
				}
			}

			suspicious_result := route.Api_list_view_not_exist_page_kind(owner, "1", "suspicious")
			if suspicious_result.Response != tool.Api_status_ok {
				t.Fatalf("suspicious list response = %q, want ok", suspicious_result.Response)
			}
			suspicious_data := data_map(suspicious_result.Data)
			if suspicious_data["../etc/passwd"] != "40" || suspicious_data[".env"] != "30" || suspicious_data["%2e%2e%2f"] != "20" {
				t.Fatalf("suspicious list = %#v, want only suspicious nonexistent documents", suspicious_result.Data)
			}
			for _, doc_name := range []string{"wp-admin", "2e2e-notes", "NormalMissing"} {
				if _, exists := suspicious_data[doc_name]; exists {
					t.Fatalf("suspicious list unexpectedly contains %q: %#v", doc_name, suspicious_result.Data)
				}
			}

			for _, config := range []tool.Config{other} {
				if result := route.Api_list_view_not_exist_page_kind(config, "1", "suspicious"); result.Response != tool.Api_status_require_auth {
					t.Fatalf("non-owner suspicious list response = %q, want require auth", result.Response)
				}
				if err := route.Api_list_view_not_exist_delete_post(config); err == nil || err.Status != tool.Api_status_require_auth {
					t.Fatalf("non-owner delete result = %#v, want require auth", err)
				}
				if err := route.Api_list_view_not_exist_delete_name_post(config, ".env"); err == nil || err.Status != tool.Api_status_require_auth {
					t.Fatalf("non-owner single delete result = %#v, want require auth", err)
				}
			}
			if result := route.Api_list_view_not_exist_page_kind(owner, "1", "invalid"); result.Response != tool.Api_status_invalid {
				t.Fatalf("invalid kind response = %q, want invalid", result.Response)
			}
			if html := route.View_list_view_not_exist_page_kind(other, "1", "suspicious"); strings.Contains(html, "../etc/passwd") {
				t.Fatalf("non-owner suspicious view leaked suspicious document data")
			}
			if html := route.View_list_view_not_exist_page_kind(owner, "1", "suspicious"); !strings.Contains(html, `method="post"`) || !strings.Contains(html, `name="doc_name"`) {
				t.Fatalf("owner suspicious view missing delete form")
			}

			if err := route.Api_list_view_not_exist_delete_name_post(owner, "NormalMissing"); err == nil {
				t.Fatalf("single delete of normal missing document succeeded")
			}
			if err := route.Api_list_view_not_exist_delete_name_post(owner, "wp-admin"); err == nil {
				t.Fatalf("single delete of existing document succeeded")
			}
			if count := row_count("wp-admin"); count != 2 {
				t.Fatalf("existing document rows changed during rejected single delete: %d", count)
			}
			if err := route.Api_list_view_not_exist_delete_name_post(owner, ".env"); err != nil {
				t.Fatalf("owner single delete result = %#v, want nil", err)
			}
			if count := row_count(".env"); count != 0 {
				t.Fatalf("single delete left rows for .env: %d", count)
			}
			if count := row_count("../etc/passwd"); count != 1 {
				t.Fatalf("single delete removed other suspicious rows: %d", count)
			}
			remaining_suspicious := route.Api_list_view_not_exist_page_kind(owner, "1", "suspicious")
			remaining_data := data_map(remaining_suspicious.Data)
			if _, exists := remaining_data[".env"]; exists || remaining_data["../etc/passwd"] != "40" {
				t.Fatalf("suspicious list after single delete = %#v", remaining_suspicious.Data)
			}

			if err := route.Api_list_view_not_exist_delete_post(owner); err != nil {
				t.Fatalf("owner delete result = %#v, want nil", err)
			}
			for _, doc_name := range []string{"../etc/passwd", ".env", "%2e%2e%2f"} {
				if count := row_count(doc_name); count != 0 {
					t.Errorf("suspicious rows remain for %q: %d", doc_name, count)
				}
			}
			for _, doc_name := range []string{"NormalMissing", "AnotherMissing", "2e2e-notes"} {
				if count := row_count(doc_name); count == 0 {
					t.Errorf("normal rows deleted for %q", doc_name)
				}
			}
			if count := row_count("wp-admin"); count != 2 {
				t.Errorf("existing suspicious-named document rows = %d, want 2", count)
			}

			after_delete := route.Api_list_view_not_exist_page_kind(owner, "1", "suspicious")
			if after_delete.Response != tool.Api_status_ok || len(after_delete.Data) != 0 {
				t.Fatalf("suspicious list after delete = %#v, want ok with empty data", after_delete)
			}
		})
	}
}
