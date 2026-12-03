package test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"opennamu/route"
	"opennamu/route/tool"
)

const alarm_document_admin_ip = "admin_ip"

func Setup_alarm_document_db(t *testing.T) *sql.DB {
	t.Helper()

	db := Setup_rss_db(t, false)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	// 관리자(owner) + 등록 사용자
	exec("insert into user_set (name, id, data) values ('acl', ?, 'owner')", alarm_document_admin_ip)
	for _, name := range []string{"Alice", "Bob", "Carol", "SettingUser"} {
		exec("insert into user_set (name, id, data) values ('pw', ?, 'hash')", name)
	}

	exec("insert into data (title, data) values ('DocA', 'document body')")
	exec("insert into data (title, data) values ('QueueDoc', 'queue body')")

	now := time.Now()
	recent := now.AddDate(0, 0, -1).Format("2006-01-02 15:04:05")
	recent2 := now.AddDate(0, 0, -2).Format("2006-01-02 15:04:05")
	old := now.AddDate(0, 0, -400).Format("2006-01-02 15:04:05")

	rows := []struct {
		id, title, date, ip, hide, history_type string
	}{
		{"1", "DocA", recent, "Alice", "", ""},
		{"2", "DocA", old, "Alice", "", ""},
		{"3", "DocA", recent2, "Bob", "", ""},
		{"4", "DocA", old, "Carol", "", ""},
		{"5", "DocA", recent, "203.0.113.7", "", ""},
		{"6", "DocA", recent, "tool:ai_test", "", ""},
		{"7", "DocA", recent, "SettingUser", "", "setting"},
		{"8", "DocA", recent, "NoPwUser", "", ""},
		{"9", "DocA", recent, alarm_document_admin_ip, "", ""},
		{"10", "DocA", recent, "HiddenUser", "O", ""},
		{"11", "DeletedDoc", recent, "Alice", "", ""},
	}
	for _, row := range rows {
		exec(
			"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, 'history body', ?, ?, 'edit', '+1', ?, ?)",
			row.id, row.title, row.date, row.ip, row.hide, row.history_type,
		)
	}

	return db
}

func alarm_document_config(ip string) tool.Config {
	return tool.Config{IP: ip, Session: &emptySession{}}
}

func Test_Alarm_document_recipients_scope_and_filters(t *testing.T) {
	db := Setup_alarm_document_db(t)
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "alarm_send", alarm_document_admin_ip) {
		t.Fatal("admin identity does not have alarm_send permission")
	}

	recipients, total, err := route.Alarm_document_recipients(db, "DocA", alarm_document_admin_ip, "all", 0)
	if err != nil {
		t.Fatalf("all recipients: %v", err)
	}
	want_all := []string{"Alice", "Bob", "Carol", "SettingUser"}
	if strings.Join(recipients, ",") != strings.Join(want_all, ",") {
		t.Fatalf("all recipients = %v, want %v", recipients, want_all)
	}
	if total != 8 {
		t.Fatalf("all total = %d, want 8", total)
	}

	recipients, _, err = route.Alarm_document_recipients(db, "DocA", alarm_document_admin_ip, "recent", 30)
	if err != nil {
		t.Fatalf("recent recipients: %v", err)
	}
	want_recent := []string{"Alice", "Bob", "SettingUser"}
	if strings.Join(recipients, ",") != strings.Join(want_recent, ",") {
		t.Fatalf("recent recipients = %v, want %v", recipients, want_recent)
	}

	if _, _, err := route.Alarm_document_recipients(db, "DocA", alarm_document_admin_ip, "recent", 0); err == nil {
		t.Fatal("invalid recent days was accepted")
	}
}

func Test_Api_alarm_document_preview_and_limits(t *testing.T) {
	db := Setup_alarm_document_db(t)
	defer tool.DB_close(db)

	config := alarm_document_config(alarm_document_admin_ip)

	result := route.Api_alarm_document_preview(config, "DocA", "<b>hello</b>", "all", 0)
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("preview response = %v", result["response"])
	}
	if count, _ := result["count"].(int); count != 4 {
		t.Fatalf("preview count = %v, want 4", result["count"])
	}
	if total, _ := result["total"].(int); total != 8 {
		t.Fatalf("preview total = %v, want 8", result["total"])
	}

	// 최근 범위 옵션
	result = route.Api_alarm_document_preview(config, "DocA", "<b>hello</b>", "recent", 30)
	if count, _ := result["count"].(int); count != 3 {
		t.Fatalf("recent preview count = %v, want 3", result["count"])
	}

	// 삭제 문서(history만 존재)
	result = route.Api_alarm_document_preview(config, "DeletedDoc", "deleted", "all", 0)
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("deleted doc preview response = %v", result["response"])
	}
	if exists, _ := result["exists"].(bool); exists {
		t.Fatal("deleted document was reported as existing")
	}

	// 메시지 검증
	if response, _ := route.Api_alarm_document_preview(config, "DocA", "", "all", 0)["response"].(string); response != "invalid" {
		t.Fatalf("empty message response = %v", response)
	}
	if response, _ := route.Api_alarm_document_preview(config, "DocA", strings.Repeat("a", 4001), "all", 0)["response"].(string); response != "invalid" {
		t.Fatalf("long message response = %v", response)
	}

	// 상한
	previous_cap := tool.Alarm_document_recipient_cap
	tool.Alarm_document_recipient_cap = 2
	result = route.Api_alarm_document_preview(config, "DocA", "<b>hello</b>", "all", 0)
	tool.Alarm_document_recipient_cap = previous_cap
	if response, _ := result["response"].(string); response != "too_many" {
		t.Fatalf("over-cap response = %v", result["response"])
	}
	if count, _ := result["count"].(int); count != 4 {
		t.Fatalf("over-cap count = %v, want 4", result["count"])
	}

	// 권한 없음
	if response, _ := route.Api_alarm_document_preview(alarm_document_config("1.2.3.4"), "DocA", "x", "all", 0)["response"].(string); response != "require auth" {
		t.Fatalf("non-admin response = %v", response)
	}
}

func Test_Send_alarm_document_job_batches(t *testing.T) {
	db := Setup_alarm_document_db(t)
	defer tool.DB_close(db)

	recipients := []string{}
	for index := 0; index < 60; index++ {
		recipients = append(recipients, "BatchUser"+strconv.Itoa(index))
	}

	job := tool.Alarm_document_job{
		Sender:     alarm_document_admin_ip,
		Display:    "관리자",
		Doc_name:   "QueueDoc",
		Message:    "<b>batched</b>",
		Recipients: recipients,
	}
	sent, err := tool.Send_alarm_document_job(db, job)
	if err != nil {
		t.Fatalf("send job: %v", err)
	}
	if sent != 60 {
		t.Fatalf("sent = %d, want 60", sent)
	}

	count := 0
	if err := db.QueryRow("select count(*) from user_notice where data like '관리자 | <b>batched</b>' ").Scan(&count); err != nil {
		t.Fatalf("count notices: %v", err)
	}
	if count != 60 {
		t.Fatalf("notice count = %d, want 60", count)
	}
}

func Test_Api_alarm_document_send_async(t *testing.T) {
	db := Setup_alarm_document_db(t)
	defer tool.DB_close(db)

	tool.Start_alarm_document_worker()

	config := alarm_document_config(alarm_document_admin_ip)
	result := route.Api_alarm_document_send(config, "DocA", "<b>async</b>", "all", 0)
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("send response = %v", result["response"])
	}
	if count, _ := result["count"].(int); count != 4 {
		t.Fatalf("send count = %v, want 4", result["count"])
	}

	wait_alarm_document_notices(t, db, []string{"Alice", "Bob", "Carol", "SettingUser"}, "DocA", "<b>async</b>")

	for _, name := range []string{"203.0.113.7", "NoPwUser", "HiddenUser", alarm_document_admin_ip} {
		if count := alarm_document_notice_count(t, db, name); count != 0 {
			t.Fatalf("%s received %d notices, want 0", name, count)
		}
	}

	audit := 0
	if err := db.QueryRow("select count(*) from re_admin where what like 'alarm_document (%'").Scan(&audit); err != nil {
		t.Fatalf("count audit rows: %v", err)
	}
	if audit == 0 {
		t.Fatal("audit history row was not written")
	}
}

func Test_Api_alarm_document_send_deleted_document(t *testing.T) {
	db := Setup_alarm_document_db(t)
	defer tool.DB_close(db)

	tool.Start_alarm_document_worker()

	config := alarm_document_config(alarm_document_admin_ip)
	result := route.Api_alarm_document_send(config, "DeletedDoc", "deleted notice", "all", 0)
	if response, _ := result["response"].(string); response != "ok" {
		t.Fatalf("deleted doc send response = %v", result["response"])
	}

	wait_alarm_document_notices(t, db, []string{"Alice"}, "DeletedDoc", "deleted notice")
}

func Test_View_alarm_document_flow(t *testing.T) {
	db := Setup_alarm_document_db(t)
	defer tool.DB_close(db)

	tool.Start_alarm_document_worker()

	config := alarm_document_config(alarm_document_admin_ip)

	// 문서명 입력
	output := route.View_alarm_document(config, "", nil)
	if !strings.Contains(output, `name="doc_name"`) {
		t.Fatal("document name form is missing")
	}

	// 메시지 입력 폼
	output = route.View_alarm_document(config, "DocA", nil)
	if !strings.Contains(output, `name="scope"`) || !strings.Contains(output, "/alarm_document/DocA") {
		t.Fatal("message form is missing")
	}

	// 확인 단계
	values := url.Values{"data": {"<b>view</b>"}, "scope": {"all"}}
	output = route.View_alarm_document(config, "DocA", values)
	if !strings.Contains(output, `name="confirm"`) || !strings.Contains(output, "Alice") {
		t.Fatal("confirmation form is missing recipients")
	}

	// 전송 단계
	values.Set("confirm", "1")
	output = route.View_alarm_document(config, "DocA", values)
	if !strings.Contains(output, tool.Get_language(db, "alarm_send_queued", true)) {
		t.Fatal("queued message is missing")
	}
	wait_alarm_document_notices(t, db, []string{"Alice", "Bob", "Carol", "SettingUser"}, "DocA", "<b>view</b>")

	// 비관리자
	output = route.View_alarm_document(alarm_document_config("1.2.3.4"), "DocA", nil)
	if !strings.Contains(output, tool.Get_language(db, "authority_error", true)) {
		t.Fatal("non-admin did not get an authorization error")
	}
}

func Test_View_w_document_alarm_menu(t *testing.T) {
	db := Setup_alarm_document_db(t)
	defer tool.DB_close(db)

	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodGet, "/w/DocA", nil)

	output, _ := route.View_w(context, alarm_document_config(alarm_document_admin_ip), "DocA", "")
	if !strings.Contains(output, "/alarm_document/DocA") {
		t.Fatal("document menu does not link to the contributor notification form")
	}
}

func alarm_document_notice_count(t *testing.T, db *sql.DB, name string) int {
	t.Helper()
	count := 0
	if err := db.QueryRow("select count(*) from user_notice where name = ?", name).Scan(&count); err != nil {
		t.Fatalf("count notices for %s: %v", name, err)
	}
	return count
}

func wait_alarm_document_notices(t *testing.T, db *sql.DB, names []string, doc_name string, message string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		ready := true
		for _, name := range names {
			data := ""
			if err := db.QueryRow("select data from user_notice where name = ? order by id + 0 desc limit 1", name).Scan(&data); err != nil {
				ready = false
				break
			}
			if !strings.Contains(data, "/w/"+doc_name) || !strings.Contains(data, message) {
				t.Fatalf("notice for %s = %q, want document link and message", name, data)
			}
		}
		if ready {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for notices: %v", names)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
