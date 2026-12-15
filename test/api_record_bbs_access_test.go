package test

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Seed_record_access_auth(db *sql.DB, t *testing.T) {
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	exec(`insert into alist (name, acl) values ('hidel_group', 'hidel')`)
	exec(`insert into alist (name, acl) values ('view_group', 'view')`)
	exec(`insert into user_set (name, id, data) values ('acl', 'hidel_user', 'hidel_group')`)
	exec(`insert into user_set (name, id, data) values ('acl', 'hidel_user', 'view_group')`)
	exec(`insert into user_set (name, id, data) values ('acl', 'regular', 'view_group')`)
	exec(`insert into user_set (name, id, data) values ('acl', 'alice', 'view_group')`)
}

func Record_test_seed_post(db *sql.DB, t *testing.T, set_id, set_code, user, title, date string) {
	Record_test_seed_user_id(db, t, set_code, set_id, user)
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values ('title', ?, ?, ?)`, set_code, set_id, title)
	exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values ('date', ?, ?, ?)`, set_code, set_id, date)
}

func Seed_record_access_posts(db *sql.DB, t *testing.T) {

	for i := 1; i <= 60; i++ {
		set_id := fmt.Sprintf("%d", i)
		Record_test_seed_post(db, t, set_id, "3", "alice", fmt.Sprintf("Post %d", i), "2026-01-01 00:00:00")
	}

	for i := 1; i <= 60; i++ {
		set_code := fmt.Sprintf("%d", i)
		Record_test_seed_post(db, t, "200", set_code, "alice", fmt.Sprintf("Board 200 Post %d", i), "2026-01-02 00:00:00")
	}

	for i := 1; i <= 60; i++ {
		set_id := fmt.Sprintf("%d-3", i)
		Record_test_seed_comment(db, t, set_id, "1", "2026-02-01 00:00:00", "alice")
	}

	for i := 1; i <= 60; i++ {
		set_code := fmt.Sprintf("%d", i)
		Record_test_seed_comment(db, t, "200-3", set_code, "2026-02-02 00:00:00", "alice")
	}

	Record_test_seed_post(db, t, "999", "3", "alice", "Access Post", "2026-03-01 00:00:00")
}

func Assert_api_denied(t *testing.T, name string, api_err *tool.Api_error) {
	if api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("%s error = %v, want require auth", name, api_err)
	}
}

func Assert_record_rows_ok(t *testing.T, name string, res route.Api_record_list_result, api_err *tool.Api_error, data_len int) {
	if api_err != nil {
		t.Fatalf("%s error = %v, want ok", name, api_err)
	}
	if len(res.Data) < data_len {
		t.Fatalf("%s data len = %d, want >= %d", name, len(res.Data), data_len)
	}
}

func Assert_record_flat_ok(t *testing.T, name string, res route.Api_record_list_flat_result, api_err *tool.Api_error, data_len int) {
	if api_err != nil {
		t.Fatalf("%s error = %v, want ok", name, api_err)
	}
	if len(res.Data) < data_len {
		t.Fatalf("%s data len = %d, want >= %d", name, len(res.Data), data_len)
	}
}

func Test_record_bbs_access(t *testing.T) {
	backends := []string{"sqlite", "turso"}
	if os.Getenv("MYSQL_AUDIT_DSN") != "" {
		backends = append(backends, "mysql")
	}

	for _, backend := range backends {
		t.Run(backend, func(t *testing.T) {
			db := New_record_db(t, backend)
			defer tool.DB_close(db)

			Seed_record_access_auth(db, t)
			Seed_record_access_posts(db, t)

			t.Run("Api_record_bbs_denied_regular", func(t *testing.T) {
				for _, page := range []string{"1", "2"} {
					_, api_err := route.Api_record_bbs(tool.Config{IP: "regular"}, "alice", page)
					Assert_api_denied(t, "Api_record_bbs regular "+page, api_err)
				}
			})
			t.Run("Api_record_bbs_allowed_self", func(t *testing.T) {
				for page, min_len := range map[string]int{"1": 1, "2": 1} {
					res, api_err := route.Api_record_bbs(tool.Config{IP: "alice"}, "alice", page)
					Assert_record_rows_ok(t, "Api_record_bbs self "+page, res, api_err, min_len)
				}
			})
			t.Run("Api_record_bbs_allowed_hidel", func(t *testing.T) {
				for page, min_len := range map[string]int{"1": 1, "2": 1} {
					res, api_err := route.Api_record_bbs(tool.Config{IP: "hidel_user"}, "alice", page)
					Assert_record_rows_ok(t, "Api_record_bbs hidel "+page, res, api_err, min_len)
				}
			})

			t.Run("Api_record_bbs_in_denied_regular", func(t *testing.T) {
				for _, page := range []string{"1", "2"} {
					_, api_err := route.Api_record_bbs_in(tool.Config{IP: "regular"}, "alice", "200", page)
					Assert_api_denied(t, "Api_record_bbs_in regular "+page, api_err)
				}
			})
			t.Run("Api_record_bbs_in_allowed_self", func(t *testing.T) {
				for page, min_len := range map[string]int{"1": 1, "2": 1} {
					res, api_err := route.Api_record_bbs_in(tool.Config{IP: "alice"}, "alice", "200", page)
					Assert_record_flat_ok(t, "Api_record_bbs_in self "+page, res, api_err, min_len)
				}
			})
			t.Run("Api_record_bbs_in_allowed_hidel", func(t *testing.T) {
				for page, min_len := range map[string]int{"1": 1, "2": 1} {
					res, api_err := route.Api_record_bbs_in(tool.Config{IP: "hidel_user"}, "alice", "200", page)
					Assert_record_flat_ok(t, "Api_record_bbs_in hidel "+page, res, api_err, min_len)
				}
			})
			t.Run("Api_record_bbs_in_special_report_denied_even_hidel", func(t *testing.T) {
				_, api_err := route.Api_record_bbs_in(tool.Config{IP: "hidel_user"}, "alice", "-2", "1")
				Assert_api_denied(t, "Api_record_bbs_in -2 hidel", api_err)
				_, api_err = route.Api_record_bbs_in(tool.Config{IP: "alice"}, "alice", "-2", "1")
				Assert_api_denied(t, "Api_record_bbs_in -2 self", api_err)
				_, api_err = route.Api_record_bbs_in(tool.Config{IP: "regular"}, "alice", "-2", "1")
				Assert_api_denied(t, "Api_record_bbs_in -2 regular", api_err)
			})
			t.Run("Api_record_bbs_in_special_thread_allowed_ok_empty", func(t *testing.T) {
				_, api_err := route.Api_record_bbs_in(tool.Config{IP: "alice"}, "alice", "-1", "1")
				if api_err != nil {
					t.Fatalf("Api_record_bbs_in -1 self error = %v, want ok", api_err)
				}
				_, api_err = route.Api_record_bbs_in(tool.Config{IP: "hidel_user"}, "alice", "-1", "1")
				if api_err != nil {
					t.Fatalf("Api_record_bbs_in -1 hidel error = %v, want ok", api_err)
				}
			})
			t.Run("Api_record_bbs_in_special_wiki_allowed_ok_empty", func(t *testing.T) {
				_, api_err := route.Api_record_bbs_in(tool.Config{IP: "alice"}, "alice", "0", "1")
				if api_err != nil {
					t.Fatalf("Api_record_bbs_in 0 self error = %v, want ok", api_err)
				}
				_, api_err = route.Api_record_bbs_in(tool.Config{IP: "hidel_user"}, "alice", "0", "1")
				if api_err != nil {
					t.Fatalf("Api_record_bbs_in 0 hidel error = %v, want ok", api_err)
				}
			})

			t.Run("Api_record_bbs_comment_denied_regular", func(t *testing.T) {
				for _, page := range []string{"1", "2"} {
					_, api_err := route.Api_record_bbs_comment(tool.Config{IP: "regular"}, "alice", page)
					Assert_api_denied(t, "Api_record_bbs_comment regular "+page, api_err)
				}
			})
			t.Run("Api_record_bbs_comment_allowed_self", func(t *testing.T) {
				for page, min_len := range map[string]int{"1": 1, "2": 1} {
					res, api_err := route.Api_record_bbs_comment(tool.Config{IP: "alice"}, "alice", page)
					Assert_record_rows_ok(t, "Api_record_bbs_comment self "+page, res, api_err, min_len)
				}
			})
			t.Run("Api_record_bbs_comment_allowed_hidel", func(t *testing.T) {
				for page, min_len := range map[string]int{"1": 1, "2": 1} {
					res, api_err := route.Api_record_bbs_comment(tool.Config{IP: "hidel_user"}, "alice", page)
					Assert_record_rows_ok(t, "Api_record_bbs_comment hidel "+page, res, api_err, min_len)
				}
			})

			t.Run("Api_record_bbs_comment_in_denied_regular", func(t *testing.T) {
				for _, page := range []string{"1", "2"} {
					_, api_err := route.Api_record_bbs_comment_in(tool.Config{IP: "regular"}, "alice", "200", page)
					Assert_api_denied(t, "Api_record_bbs_comment_in regular "+page, api_err)
				}
			})
			t.Run("Api_record_bbs_comment_in_allowed_self", func(t *testing.T) {
				for page, min_len := range map[string]int{"1": 1, "2": 1} {
					res, api_err := route.Api_record_bbs_comment_in(tool.Config{IP: "alice"}, "alice", "200", page)
					Assert_record_rows_ok(t, "Api_record_bbs_comment_in self "+page, res, api_err, min_len)
				}
			})
			t.Run("Api_record_bbs_comment_in_allowed_hidel", func(t *testing.T) {
				for page, min_len := range map[string]int{"1": 1, "2": 1} {
					res, api_err := route.Api_record_bbs_comment_in(tool.Config{IP: "hidel_user"}, "alice", "200", page)
					Assert_record_rows_ok(t, "Api_record_bbs_comment_in hidel "+page, res, api_err, min_len)
				}
			})

			t.Run("View_record_bbs_denied_regular", func(t *testing.T) {
				out := route.View_record_bbs(tool.Config{IP: "regular", Session: &emptySession{}}, "alice", "1")
				if strings.Contains(out, "Access Post") || strings.Contains(out, "2026-03-01") {
					t.Fatalf("View_record_bbs regular exposed Access Post")
				}
			})
			t.Run("View_record_bbs_allowed_self", func(t *testing.T) {
				out := route.View_record_bbs(tool.Config{IP: "alice", Session: &emptySession{}}, "alice", "1")
				if !strings.Contains(out, "Access Post") && !strings.Contains(out, "2026-03-01") {
					t.Fatalf("View_record_bbs self missing Access Post")
				}
			})
			t.Run("View_record_bbs_allowed_hidel", func(t *testing.T) {
				out := route.View_record_bbs(tool.Config{IP: "hidel_user", Session: &emptySession{}}, "alice", "1")
				if !strings.Contains(out, "Access Post") && !strings.Contains(out, "2026-03-01") {
					t.Fatalf("View_record_bbs hidel missing Access Post")
				}
			})
			t.Run("View_record_bbs_in_denied_regular", func(t *testing.T) {
				out := route.View_record_bbs_in(tool.Config{IP: "regular", Session: &emptySession{}}, "alice", "999", "1")
				if strings.Contains(out, "Access Post") || strings.Contains(out, "2026-03-01") || strings.Contains(out, "/bbs/w/999/3") {
					t.Fatalf("View_record_bbs_in regular exposed Access Post")
				}
			})
			t.Run("View_record_bbs_in_allowed_self", func(t *testing.T) {
				out := route.View_record_bbs_in(tool.Config{IP: "alice", Session: &emptySession{}}, "alice", "999", "1")
				if !strings.Contains(out, "Access Post") && !strings.Contains(out, "2026-03-01") && !strings.Contains(out, "/bbs/w/999/3") {
					t.Fatalf("View_record_bbs_in self missing Access Post")
				}
			})
			t.Run("View_record_bbs_in_allowed_hidel", func(t *testing.T) {
				out := route.View_record_bbs_in(tool.Config{IP: "hidel_user", Session: &emptySession{}}, "alice", "999", "1")
				if !strings.Contains(out, "Access Post") && !strings.Contains(out, "2026-03-01") && !strings.Contains(out, "/bbs/w/999/3") {
					t.Fatalf("View_record_bbs_in hidel missing Access Post")
				}
			})
		})
	}
}
