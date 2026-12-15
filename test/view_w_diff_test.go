package test

import (
	"database/sql"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Seed_diff_doc(db *sql.DB, t *testing.T) {
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}
	exec(`insert into data (title, data) values ('DiffDoc', 'Base content')`)
	exec(`insert into history (id, title, data, date, ip, send, leng, hide, type)
		values ('1', 'DiffDoc', 'Base content', '2026-01-01 00:00:00', 'admin_ip', 'edit', '+10', '', '')`)
	exec(`insert into history (id, title, data, date, ip, send, leng, hide, type)
		values ('2', 'DiffDoc', 'Base content', '2026-01-02 00:00:00', 'admin_ip', 'edit', '+10', '', '')`)
	exec(`insert into history (id, title, data, date, ip, send, leng, hide, type)
		values ('3', 'DiffDoc', 'Base content
Modified', '2026-01-03 00:00:00', 'admin_ip', 'edit', '+10', '', '')`)
}

func Test_view_w_diff_no_changes(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	Seed_diff_doc(db, t)

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	out := route.View_w_diff(config, "DiffDoc", "1", "2")
	if !strings.Contains(out, "변경 사항이 없습니다.") {
		t.Fatalf("identical revisions should show no-changes message, got: %q", out[:300])
	}
	if strings.Contains(out, "<table") {
		t.Fatalf("identical revisions should not show diff table, got: %q", out[:300])
	}

	out = route.View_w_diff(config, "DiffDoc", "1", "1")
	if !strings.Contains(out, "변경 사항이 없습니다.") {
		t.Fatalf("same revision should show no-changes message, got: %q", out[:300])
	}
	if strings.Contains(out, "<table") {
		t.Fatalf("same revision should not show diff table, got: %q", out[:300])
	}

	out = route.View_w_diff(config, "DiffDoc", "1", "3")
	if strings.Contains(out, "변경 사항이 없습니다.") {
		t.Fatalf("different revisions should not show no-changes message, got: %q", out[:300])
	}
	if !strings.Contains(out, "<table") {
		t.Fatalf("different revisions should show diff table, got: %q", out[:300])
	}
	if !strings.Contains(out, "r1") {
		t.Fatalf("diff table should reference revision 1, got: %q", out[:300])
	}
}

func Test_view_w_diff_error_handling(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	Seed_diff_doc(db, t)

	out := route.View_w_diff(tool.Config{IP: "admin_ip", Session: &emptySession{}}, "DiffDoc", "1", "99")
	if !strings.Contains(out, "/history/DiffDoc") {
		t.Fatalf("nonexistent revision should redirect to history page, got: %q", out[:300])
	}

	out = route.View_w_diff(tool.Config{IP: "stranger", Session: &emptySession{}}, "DiffDoc", "1", "2")
	if strings.Contains(out, "변경 사항이 없습니다.") {
		t.Fatalf("missing permission should not render the no-changes message, got: %q", out[:300])
	}
}
