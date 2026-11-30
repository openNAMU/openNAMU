package test

import (
	"database/sql"
	"fmt"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func ext_host_check_seed_dead(t *testing.T, db *sql.DB, host string, doc_name string, fail_since string) {
	t.Helper()
	if _, err := db.Exec("insert into data (title, data, type) values (?, 'content', '')", doc_name); err != nil {
		t.Fatalf("seed document: %v", err)
	}
	if _, err := db.Exec("insert into back (title, link, type, data) values (?, ?, 'external', '')", host, doc_name); err != nil {
		t.Fatalf("seed external backlink: %v", err)
	}
	if _, err := db.Exec(
		"insert into external_host_check (host, status, fail_since, last_checked, last_code) values (?, 'dead', ?, '2026-11-30 00:00:00', '404')",
		host,
		fail_since,
	); err != nil {
		t.Fatalf("seed dead host: %v", err)
	}
}

func Test_Api_external_host_check_dead_list_permissions_and_pagination(t *testing.T) {
	for _, backend := range []string{"sqlite", "turso"} {
		t.Run(backend, func(t *testing.T) {
			db := audit_setup(t, backend)
			audit_seed_auth(db, t)

			for index := 0; index < 51; index++ {
				ext_host_check_seed_dead(
					t,
					db,
					fmt.Sprintf("dead%02d.example", index),
					fmt.Sprintf("DeadDoc%02d", index),
					fmt.Sprintf("2026-11-%02d 00:00:00", index%28+1),
				)
			}
			ext_host_check_seed_dead(t, db, "alive.example", "AliveDoc", "2026-11-01 00:00:00")
			if _, err := db.Exec("update external_host_check set status = 'alive' where host = 'alive.example'"); err != nil {
				t.Fatalf("mark host alive: %v", err)
			}

			admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
			result := route.Api_external_host_check_dead_list(admin, "1")
			if response, _ := result["response"].(string); response != "ok" {
				t.Fatalf("dead list response = %v, want ok", result)
			}
			data, _ := result["data"].([][]string)
			if len(data) != 50 {
				t.Fatalf("page 1 rows = %d, want 50", len(data))
			}
			total, _ := result["total"].(int)
			if total != 51 {
				t.Fatalf("total = %d, want 51", total)
			}

			result = route.Api_external_host_check_dead_list(admin, "2")
			data, _ = result["data"].([][]string)
			if len(data) != 1 {
				t.Fatalf("page 2 rows = %d, want 1", len(data))
			}

			non_admin := tool.Config{IP: "198.51.100.9", Session: &emptySession{}}
			result = route.Api_external_host_check_dead_list(non_admin, "1")
			if response, _ := result["response"].(string); response != "require auth" {
				t.Fatalf("non-admin response = %q, want require auth", response)
			}

			if _, err := db.Exec("delete from data where title = 'DeadDoc00'"); err != nil {
				t.Fatalf("delete document: %v", err)
			}
			result = route.Api_external_host_check_dead_list(admin, "1")
			total, _ = result["total"].(int)
			if total != 50 {
				t.Fatalf("total after document delete = %d, want 50", total)
			}
		})
	}
}

func Test_Api_setting_ext_link_post_validates_and_saves(t *testing.T) {
	db := audit_setup(t, "sqlite")
	audit_seed_auth(db, t)

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	result := route.Api_setting_ext_link_post(admin, map[string]string{
		"ext_link_check":           "on",
		"ext_link_check_dead_days": "7",
	})
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("save response = %v, want ok", result)
	}
	if got := tool.Get_setting_value(db, "ext_link_check", "", ""); got != "on" {
		t.Fatalf("ext_link_check = %q, want on", got)
	}
	if got := tool.Get_setting_value(db, "ext_link_check_dead_days", "", ""); got != "7" {
		t.Fatalf("ext_link_check_dead_days = %q, want 7", got)
	}

	// Invalid values are rejected and the previous setting is preserved.
	for _, invalid := range []string{"", "0", "366", "abc"} {
		result = route.Api_setting_ext_link_post(admin, map[string]string{
			"ext_link_check_dead_days": invalid,
		})
		if response, _ := result["response"].(string); response != "error" {
			t.Fatalf("invalid days %q response = %q, want error", invalid, response)
		}
	}
	if got := tool.Get_setting_value(db, "ext_link_check_dead_days", "", ""); got != "7" {
		t.Fatalf("ext_link_check_dead_days after invalid = %q, want 7", got)
	}

	// Unchecked box clears the setting.
	result = route.Api_setting_ext_link_post(admin, map[string]string{
		"ext_link_check_dead_days": "10",
	})
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("uncheck response = %v, want ok", result)
	}
	if got := tool.Get_setting_value(db, "ext_link_check", "", ""); got != "" {
		t.Fatalf("ext_link_check after uncheck = %q, want empty", got)
	}
	if got := tool.Get_setting_value(db, "ext_link_check_dead_days", "", ""); got != "10" {
		t.Fatalf("ext_link_check_dead_days after update = %q, want 10", got)
	}

	non_admin := tool.Config{IP: "198.51.100.9", Session: &emptySession{}}
	result = route.Api_setting_ext_link_post(non_admin, map[string]string{
		"ext_link_check_dead_days": "7",
	})
	if response, _ := result["response"].(string); response != "require auth" {
		t.Fatalf("non-admin save response = %q, want require auth", response)
	}
}

func Test_Api_external_host_check_status_counts(t *testing.T) {
	db := audit_setup(t, "sqlite")
	audit_seed_auth(db, t)

	ext_host_check_seed_dead(t, db, "dead.example", "DeadDoc", "2026-11-20 00:00:00")
	for _, row := range [][]string{
		{"alive.example", "alive", "", "2026-11-30 00:00:00", "200"},
		{"failing.example", "fail", "2026-11-29 00:00:00", "2026-11-30 00:00:00", "connect"},
		{"blocked.example", "blocked", "", "2026-11-30 00:00:00", "blocked"},
	} {
		if _, err := db.Exec(
			"insert into external_host_check (host, status, fail_since, last_checked, last_code) values (?, ?, ?, ?, ?)",
			row[0], row[1], row[2], row[3], row[4],
		); err != nil {
			t.Fatalf("seed check row: %v", err)
		}
	}

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	result := route.Api_external_host_check_status(admin)
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("status response = %v, want ok", result)
	}
	counts, _ := result["counts"].(map[string]int)
	if counts["dead"] != 1 || counts["alive"] != 1 || counts["fail"] != 1 || counts["blocked"] != 1 {
		t.Fatalf("counts = %v, want one of each status", counts)
	}
	if last_checked, _ := result["last_checked"].(string); last_checked != "2026-11-30 00:00:00" {
		t.Fatalf("last_checked = %q, want 2026-11-30 00:00:00", last_checked)
	}

	non_admin := tool.Config{IP: "198.51.100.9", Session: &emptySession{}}
	result = route.Api_external_host_check_status(non_admin)
	if response, _ := result["response"].(string); response != "require auth" {
		t.Fatalf("non-admin status response = %q, want require auth", response)
	}
}
