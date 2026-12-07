package test

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_event_notice_edit_immediate(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'pw', 'test')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'date', ?)", time.Now().Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}

	config := tool.Config{IP: "admin_ip"}
	if api_err := route.Api_edit_post(config, "EventNoticeDoc", "content", "", "", ""); api_err != nil {
		t.Fatalf("edit failed: %+v", api_err)
	}

	if !Event_notice_flag(db, "admin_ip", "event_notice_edit_1") {
		t.Fatal("first edit notice flag missing")
	}
	if !Event_notice_has_message(db, "admin_ip") {
		t.Fatal("first edit notice missing")
	}
}

func Test_event_notice_edit_avoid_duplicate(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'pw', 'test')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'date', ?)", time.Now().Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}

	config := tool.Config{IP: "admin_ip"}
	for index := 0; index < 2; index++ {
		if api_err := route.Api_edit_post(config, "EventNoticeDoc", "content "+string(rune('a'+index)), "", "", ""); api_err != nil {
			t.Fatalf("edit %d failed: %+v", index, api_err)
		}
	}

	if !Event_notice_flag(db, "admin_ip", "event_notice_edit_1") {
		t.Fatal("first edit notice flag missing")
	}
	if !Event_notice_has_message(db, "admin_ip") {
		t.Fatal("first edit notice missing")
	}
}

func Test_event_notice_edit_tenth(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'pw', 'test')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'date', ?)", time.Now().Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}

	for index := 0; index < 9; index++ {
		if _, err := db.Exec(
			"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, 'EventNoticeDoc', 'content', '', 'admin_ip', '', '0', '', '')",
			strings.Repeat("0", 8)+string(rune('1'+index)),
		); err != nil {
			t.Fatal(err)
		}
	}

	config := tool.Config{IP: "admin_ip"}
	if api_err := route.Api_edit_post(config, "EventNoticeDoc", "tenth", "", "", ""); api_err != nil {
		t.Fatalf("edit failed: %+v", api_err)
	}

	if !Event_notice_flag(db, "admin_ip", "event_notice_edit_10") {
		t.Fatal("10th edit notice flag missing")
	}
}

func Test_event_notice_topic_immediate(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'pw', 'test')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'date', ?)", time.Now().Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec("insert into bbs_set (set_id, set_name, set_data) values ('-1', 'bbs_name', '토론')"); err != nil {
		t.Fatal(err)
	}

	config := tool.Config{IP: "admin_ip"}
	result := route.Api_thread_bbs_post(config, "0", "Example", "event notice topic", "", "event notice topic")
	if result.Response != tool.Api_status_ok {
		t.Fatalf("thread post response = %+v", result)
	}

	if !Event_notice_flag(db, "admin_ip", "event_notice_topic_1") {
		t.Fatal("first topic notice flag missing")
	}
}

func Test_event_notice_join_100_daily(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'pw', 'test')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'date', ?)", time.Now().Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}

	join_date := time.Now().AddDate(0, 0, -100).Format("2006-01-02 15:04:05")
	if _, err := db.Exec(
		"insert into other (name, data, coverage) values ('event_notice_initialized', '1', '')",
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		"update user_set set data = ? where id = 'admin_ip' and name = 'date'",
		join_date,
	); err != nil {
		t.Fatal(err)
	}

	if err := tool.Maintenance_event_notice(db, time.Now().Format("2006-01-02")); err != nil {
		t.Fatal(err)
	}

	if !Event_notice_flag(db, "admin_ip", "event_notice_join_100") {
		t.Fatal("join 100 notice flag missing")
	}
}

func Test_event_notice_initialize_marks_existing_without_notice(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'pw', 'test')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("insert into user_set (id, name, data) values ('admin_ip', 'date', ?)", time.Now().Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(
		"update user_set set data = ? where id = 'admin_ip' and name = 'date'",
		time.Now().AddDate(0, 0, -400).Format("2006-01-02 15:04:05"),
	); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 10; index++ {
		if _, err := db.Exec(
			"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, 'EventNoticeDoc', 'content', '', 'admin_ip', '', '0', '', '')",
			strings.Repeat("0", 8)+string(rune('1'+index)),
		); err != nil {
			t.Fatal(err)
		}
	}

	if err := tool.Maintenance_event_notice(db, time.Now().Format("2006-01-02")); err != nil {
		t.Fatal(err)
	}

	for _, flag := range []string{
		"event_notice_join_100",
		"event_notice_join_365",
		"event_notice_edit_1",
		"event_notice_edit_10",
	} {
		exists := false
		if err := db.QueryRow(
			"select 1 from user_set where id = 'admin_ip' and name = ?",
			flag,
		).Scan(&exists); err == nil {
			exists = true
		}
		if !exists {
			t.Fatalf("baseline flag missing: %s", flag)
		}
	}

	count := 0
	if err := db.QueryRow("select count(*) from user_notice where name = 'admin_ip'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("baseline created %d notices, want 0", count)
	}
}

func Event_notice_flag(db *sql.DB, user_name string, flag string) bool {
	found := ""
	if err := db.QueryRow(
		"select name from user_set where id = ? and name = ?",
		user_name,
		flag,
	).Scan(&found); err != nil {
		return false
	}
	return found != ""
}

func Event_notice_has_message(db *sql.DB, user_name string) bool {
	count := 0
	if err := db.QueryRow(
		"select count(*) from user_notice where name = ?",
		user_name,
	).Scan(&count); err != nil {
		return false
	}
	return count > 0
}
