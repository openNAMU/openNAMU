package test

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

type user_notice_row struct {
	id     string
	data   string
	date   string
	readme string
}

func Test_user_notice_pagination_order(t *testing.T) {
	backends := []string{"sqlite", "turso"}
	if os.Getenv("MYSQL_AUDIT_DSN") != "" {
		backends = append(backends, "mysql")
	}

	for _, backend := range backends {
		t.Run(backend, func(t *testing.T) {
			db := New_record_db(t, backend)
			defer tool.DB_close(db)

			t.Run("counts_and_order", func(t *testing.T) {
				user := "order_user"
				for i := 1; i <= 101; i++ {
					Exec_user_notice(t, db, user, fmt.Sprint(i), "order_data_"+fmt.Sprint(i), "2026-01-01 12:00:00", "")
				}

				page1 := User_notice_ids(db, user, 0)
				page2 := User_notice_ids(db, user, 50)
				page3 := User_notice_ids(db, user, 100)

				t.Run("page1_order", func(t *testing.T) {
					if len(page1) != 50 {
						t.Fatalf("page1 count = %d, want 50", len(page1))
					}
					expected := Ids_desc(101, 52)
					if !Slice_equal(page1, expected) {
						t.Errorf("page1 order = %v, want %v", page1, expected)
					}
				})

				t.Run("page2_order", func(t *testing.T) {
					if len(page2) != 50 {
						t.Fatalf("page2 count = %d, want 50", len(page2))
					}
					expected := Ids_desc(51, 2)
					if !Slice_equal(page2, expected) {
						t.Errorf("page2 order = %v, want %v", page2, expected)
					}
				})

				t.Run("page3_order", func(t *testing.T) {
					if len(page3) != 1 {
						t.Fatalf("page3 count = %d, want 1", len(page3))
					}
					if page3[0] != "1" {
						t.Errorf("page3 id = %s, want 1", page3[0])
					}
				})

				all := append(append(page1, page2...), page3...)
				if len(all) != 101 {
					t.Fatalf("total collected = %d, want 101", len(all))
				}
				if !Sorted_slice_equal(all, Ids_asc(1, 101)) {
					t.Errorf("all pages missing or duplicated IDs; want sorted 1..101")
				}
			})

			t.Run("same_timestamp", func(t *testing.T) {
				user := "same_ts_user"
				for i := 1; i <= 55; i++ {
					Exec_user_notice(t, db, user, fmt.Sprint(i), "same_ts_data_"+fmt.Sprint(i), "2026-01-01 12:00:00", "")
				}

				page1 := User_notice_ids(db, user, 0)
				page2 := User_notice_ids(db, user, 50)

				if len(page1) != 50 || len(page2) != 5 {
					t.Fatalf("same_timestamp page counts = %d, %d, want 50, 5", len(page1), len(page2))
				}
				if !Slice_equal(page1, Ids_desc(55, 6)) {
					t.Errorf("same_timestamp page1 = %v, want %v", page1, Ids_desc(55, 6))
				}
				if !Slice_equal(page2, Ids_desc(5, 1)) {
					t.Errorf("same_timestamp page2 = %v, want %v", page2, Ids_desc(5, 1))
				}

				repeat1 := User_notice_ids(db, user, 0)
				repeat2 := User_notice_ids(db, user, 50)
				if !Slice_equal(page1, repeat1) || !Slice_equal(page2, repeat2) {
					t.Errorf("same_timestamp ordering is not stable across repeated queries")
				}
			})

			t.Run("counts_boundary", func(t *testing.T) {
				for _, total := range []int{49, 50, 51, 100, 101} {
					t.Run(fmt.Sprintf("total=%d", total), func(t *testing.T) {
						user := fmt.Sprintf("boundary_user_%d", total)
						for i := 1; i <= total; i++ {
							Exec_user_notice(t, db, user, fmt.Sprint(i), "boundary_data_"+fmt.Sprint(i), "2026-01-01 12:00:00", "")
						}

						page1 := User_notice_ids(db, user, 0)
						page2 := User_notice_ids(db, user, 50)
						page3 := User_notice_ids(db, user, 100)

						want1 := total
						if want1 > 50 {
							want1 = 50
						}
						want2 := 0
						if total > 50 {
							want2 = total - 50
							if want2 > 50 {
								want2 = 50
							}
						}
						want3 := 0
						if total > 100 {
							want3 = total - 100
						}

						if len(page1) != want1 || len(page2) != want2 || len(page3) != want3 {
							t.Fatalf("boundary page counts = %d, %d, %d, want %d, %d, %d", len(page1), len(page2), len(page3), want1, want2, want3)
						}
					})
				}
			})

			t.Run("read_unread_states", func(t *testing.T) {
				user := "readme_user"
				Exec_user_notice(t, db, user, "1", "readme_unread", "2026-01-01 12:00:00", "")
				Exec_user_notice(t, db, user, "2", "readme_read", "2026-01-01 12:00:00", "1")
				Exec_user_notice(t, db, user, "3", "readme_unread_second", "2026-01-01 12:00:00", "")

				rows := User_notice_rows(db, user, 0)
				if len(rows) != 3 {
					t.Fatalf("readme rows = %d, want 3", len(rows))
				}
				if rows[0].id != "3" || rows[1].id != "2" || rows[2].id != "1" {
					t.Fatalf("readme order = %v, want 3,2,1", Ids_of_rows(rows))
				}
				if rows[1].readme != "1" {
					t.Errorf("id 2 readme = %q, want 1", rows[1].readme)
				}

				html := View_page(tool.Config{IP: user, Session: &emptySession{}}, user, 1)
				if !strings.Contains(html, "style=\"opacity: 0.75;\"") {
					t.Error("view missing read notification opacity style")
				}
			})

			t.Run("separate_inboxes", func(t *testing.T) {
				Exec_user_notice(t, db, "user_a", "1", "a_data_1", "2026-01-01 12:00:00", "")
				Exec_user_notice(t, db, "user_a", "2", "a_data_2", "2026-01-01 12:00:00", "")
				Exec_user_notice(t, db, "user_b", "1", "b_data_1", "2026-01-01 12:00:00", "")
				Exec_user_notice(t, db, "user_b", "2", "b_data_2", "2026-01-01 12:00:00", "")
				Exec_user_notice(t, db, "user_b", "3", "b_data_3", "2026-01-01 12:00:00", "")

				a := User_notice_ids(db, "user_a", 0)
				b := User_notice_ids(db, "user_b", 0)

				if len(a) != 2 || len(b) != 3 {
					t.Fatalf("inbox counts = %d, %d, want 2, 3", len(a), len(b))
				}
				if !Slice_equal(a, Ids_desc(2, 1)) {
					t.Errorf("user_a IDs = %v, want %v", a, Ids_desc(2, 1))
				}
				if !Slice_equal(b, Ids_desc(3, 1)) {
					t.Errorf("user_b IDs = %v, want %v", b, Ids_desc(3, 1))
				}
			})

			t.Run("owner_viewing_another_user", func(t *testing.T) {
				Exec_user_notice(t, db, "bob1", "1", "bob_data_1", "2026-01-01 12:00:00", "")
				Exec_user_notice(t, db, "bob1", "2", "bob_data_2", "2026-01-01 12:00:00", "")
				Exec_user_notice(t, db, "alice", "1", "alice_data_1", "2026-01-01 12:00:00", "")

				html := View_page(tool.Config{IP: "admin_ip", Session: &emptySession{}}, "bob1", 1)
				if strings.Contains(html, "alice_data_1") {
					t.Errorf("owner viewing another user leaked alice's notification into bob's inbox")
				}
				if !strings.Contains(html, "bob_data_2") {
					t.Errorf("owner viewing another user missing bob_data_2")
				}
				if !strings.Contains(html, `/alarm_user/bob1/delete/2`) {
					t.Errorf("owner viewing another user missing delete link for bob1 id 2")
				}
			})

			t.Run("delete_single_and_pagination", func(t *testing.T) {
				user := "delete_user"
				for i := 1; i <= 101; i++ {
					Exec_user_notice(t, db, user, fmt.Sprint(i), "delete_data_"+fmt.Sprint(i), "2026-01-01 12:00:00", "")
				}

				delete_id := "75"
				if api_err := route.Api_alarm_delete_post(tool.Config{IP: "admin_ip", Session: &emptySession{}}, user, delete_id, false); api_err != nil {
					t.Fatalf("delete response = %v, want ok", api_err)
				}

				page1 := User_notice_ids(db, user, 0)
				page2 := User_notice_ids(db, user, 50)
				if len(page1) != 50 || len(page2) != 50 {
					t.Fatalf("delete page counts = %d, %d, want 50, 50", len(page1), len(page2))
				}

				all := append(append(page1, page2...), Page3_ids(db, user, 100)...)
				if len(all) != 100 {
					t.Fatalf("post-delete collected = %d, want 100", len(all))
				}
				for _, id := range all {
					if id == delete_id {
						t.Fatalf("deleted notification id %s still present", id)
					}
				}
				if !Sorted_slice_equal(all, Ids_except(1, 101, delete_id)) {
					t.Errorf("post-delete pagination missing or duplicated IDs")
				}

				html1 := View_page(tool.Config{IP: user, Session: &emptySession{}}, user, 1)
				html2 := View_page(tool.Config{IP: user, Session: &emptySession{}}, user, 2)
				if !Has_next(html1, db) {
					t.Errorf("page 1 after deletion should have next link because 100 records remain")
				}
				if !Has_prev(html2, db) {
					t.Errorf("page 2 after deletion missing previous link")
				}
				if Has_next(html2, db) {
					t.Errorf("page 2 after deletion still has next link, want none")
				}
			})

			t.Run("view_links_read_status", func(t *testing.T) {
				user := "link_user"
				Exec_user_notice(t, db, user, "1", "one", "2026-01-01 12:00:00", "")
				Exec_user_notice(t, db, user, "2", "two", "2026-01-01 12:00:00", "1")
				Exec_user_notice(t, db, user, "3", "three", "2026-01-01 12:00:00", "")

				html := View_page(tool.Config{IP: user, Session: &emptySession{}}, user, 1)
				for _, id := range []string{"3", "2", "1"} {
					if !strings.Contains(html, `/alarm/delete/`+id) {
						t.Errorf("missing delete link for notification %s", id)
					}
				}
				if !strings.Contains(html, "style=\"opacity: 0.75;\"") {
					t.Error("view missing read notification opacity style")
				}
				if !strings.Contains(html, "three") && !strings.Contains(html, "two") && !strings.Contains(html, "one") {
					t.Error("view missing notification data")
				}
			})
		})
	}
}

func Has_prev(html string, db *sql.DB) bool {
	label := tool.Get_language(db, "previous", true)
	return strings.Contains(html, "("+label+")")
}

func Has_next(html string, db *sql.DB) bool {
	label := tool.Get_language(db, "next", true)
	return strings.Contains(html, "("+label+")")
}

func View_page(config tool.Config, user_name string, page int) string {
	values := To_url_values(map[string]string{"num": fmt.Sprint(page)})
	return route.View_alarm(config, user_name, values)
}

func To_url_values(values map[string]string) url.Values {
	v := url.Values{}
	for key, value := range values {
		v.Set(key, value)
	}
	return v
}

func Exec_user_notice(t *testing.T, db *sql.DB, name string, id, data, date, readme string) {
	if _, err := db.Exec(
		"insert into user_notice (id, name, data, date, readme) values (?, ?, ?, ?, ?)",
		id, name, data, date, readme,
	); err != nil {
		t.Fatalf("exec_user_notice %q: %v", name, err)
	}
}

func User_notice_ids(db *sql.DB, name string, offset int) []string {
	rows := tool.Get_user_notice_rows(db, name, offset)
	defer rows.Close()

	ids := []string{}
	for rows.Next() {
		var id, data, date, readme string
		if rows.Scan(&id, &data, &date, &readme) != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

func User_notice_rows(db *sql.DB, name string, offset int) []user_notice_row {
	rows := tool.Get_user_notice_rows(db, name, offset)
	defer rows.Close()

	result := []user_notice_row{}
	for rows.Next() {
		var id, data, date, readme string
		if rows.Scan(&id, &data, &date, &readme) != nil {
			continue
		}
		result = append(result, user_notice_row{id: id, data: data, date: date, readme: readme})
	}
	return result
}

func Page3_ids(db *sql.DB, name string, offset int) []string {
	return User_notice_ids(db, name, offset)
}

func Ids_of_rows(rows []user_notice_row) []string {
	ids := []string{}
	for _, row := range rows {
		ids = append(ids, row.id)
	}
	return ids
}

func Ids_desc(start, stop int) []string {
	out := []string{}
	for i := start; i >= stop; i-- {
		out = append(out, fmt.Sprint(i))
	}
	return out
}

func Ids_asc(start, stop int) []string {
	out := []string{}
	for i := start; i <= stop; i++ {
		out = append(out, fmt.Sprint(i))
	}
	return out
}

func Ids_except(start, stop int, remove string) []string {
	out := []string{}
	for i := start; i <= stop; i++ {
		id := fmt.Sprint(i)
		if id == remove {
			continue
		}
		out = append(out, id)
	}
	return out
}

func Slice_equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func Sorted_slice_equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	sa := append([]string{}, a...)
	sb := append([]string{}, b...)
	sort.Strings(sa)
	sort.Strings(sb)
	return Slice_equal(sa, sb)
}
