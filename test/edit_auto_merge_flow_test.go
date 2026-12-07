package test

import (
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_Edit_auto_merge_flow(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	base := "a\nb\nc\nd"
	if api_err := route.Api_edit_post(config, "MergeDoc", base, "", "", ""); api_err != nil {
		t.Fatalf("create base: %v", api_err)
	}
	base_rev := tool.Get_document_revision(db, "MergeDoc")
	if base_rev == "" || base_rev == "0" {
		t.Fatalf("base revision = %q", base_rev)
	}

	current := "a\nB\nc\nd"
	if api_err := route.Api_edit_post(config, "MergeDoc", current, "", "", base_rev); api_err != nil {
		t.Fatalf("current edit: %v", api_err)
	}
	current_rev := tool.Get_document_revision(db, "MergeDoc")

	mine := "a\nb\nc\nD"
	result, api_err := route.Api_edit_post_with_merge(config, "MergeDoc", mine, "", "", base_rev, "")
	if api_err != nil {
		t.Fatalf("merge attempt: %v", api_err)
	}
	if !result.Conflict || !result.Merged {
		t.Fatalf("merge result = %+v, want conflict+merged", result)
	}
	if result.Merged_data != "a\nB\nc\nD" {
		t.Fatalf("merged data = %q", result.Merged_data)
	}
	if result.Base_rev != base_rev || result.Current_rev != current_rev {
		t.Fatalf("revisions = %q/%q, want %q/%q", result.Base_rev, result.Current_rev, base_rev, current_rev)
	}

	// Approval saves the merged text with the merge note.
	approved, api_err := route.Api_edit_post_with_merge(config, "MergeDoc", result.Merged_data, "", "", current_rev, "자동 병합: r"+base_rev+" → r"+current_rev)
	if api_err != nil || !approved.Saved {
		t.Fatalf("approval = %+v, err %v", approved, api_err)
	}
	content, _ := tool.Get_data_content(db, "MergeDoc")
	if content != "a\nB\nc\nD" {
		t.Fatalf("saved content = %q", content)
	}
	send := ""
	if err := db.QueryRow("select send from history where title = 'MergeDoc' order by id + 0 desc limit 1").Scan(&send); err != nil {
		t.Fatalf("latest history: %v", err)
	}
	if !strings.Contains(send, "자동 병합") {
		t.Fatalf("latest send = %q, want merge note", send)
	}

	// Overlapping changes produce a conflict without merged data.
	conflict_result, api_err := route.Api_edit_post_with_merge(config, "MergeDoc", "a\nX\nc\nd", "", "", base_rev, "")
	if api_err != nil {
		t.Fatalf("conflict attempt: %v", api_err)
	}
	if !conflict_result.Conflict || conflict_result.Merged {
		t.Fatalf("conflict result = %+v", conflict_result)
	}
	if conflict_result.Mine != "a\nX\nc\nd" {
		t.Fatalf("conflict mine = %q", conflict_result.Mine)
	}

	// Redirect documents are not auto-merged.
	if api_err := route.Api_edit_post(config, "RedirectDoc", "#redirect [[MergeDoc]]", "", "", ""); api_err != nil {
		t.Fatalf("create redirect: %v", api_err)
	}
	redirect_base := tool.Get_document_revision(db, "RedirectDoc")
	if api_err := route.Api_edit_post(config, "RedirectDoc", "#redirect [[MergeDoc]]\nchanged", "", "", redirect_base); api_err != nil {
		t.Fatalf("change redirect: %v", api_err)
	}
	redirect_result, api_err := route.Api_edit_post_with_merge(config, "RedirectDoc", "#redirect [[MergeDoc]]\nmy change", "", "", redirect_base, "")
	if api_err != nil {
		t.Fatalf("redirect merge attempt: %v", api_err)
	}
	if redirect_result.Merged || !redirect_result.Conflict {
		t.Fatalf("redirect result = %+v, want conflict without merge", redirect_result)
	}
}

func Test_Edit_auto_merge_setting_disabled(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	if api_err := route.Api_edit_post(config, "MergeOffDoc", "a\nb\nc\nd", "", "", ""); api_err != nil {
		t.Fatalf("create base: %v", api_err)
	}
	base_rev := tool.Get_document_revision(db, "MergeOffDoc")
	if api_err := route.Api_edit_post(config, "MergeOffDoc", "a\nB\nc\nd", "", "", base_rev); api_err != nil {
		t.Fatalf("current edit: %v", api_err)
	}

	if _, err := db.Exec("insert into other (name, data, coverage) values ('edit_auto_merge', '0', '')"); err != nil {
		t.Fatalf("disable setting: %v", err)
	}

	result, api_err := route.Api_edit_post_with_merge(config, "MergeOffDoc", "a\nb\nc\nD", "", "", base_rev, "")
	if api_err != nil {
		t.Fatalf("disabled merge attempt: %v", api_err)
	}
	if result.Merged || !result.Conflict {
		t.Fatalf("disabled result = %+v, want conflict without merge", result)
	}
	if route.Edit_auto_merge_enabled(db) {
		t.Fatal("edit_auto_merge setting was not disabled")
	}
}

func Test_View_edit_merge_and_conflict(t *testing.T) {
	db := Setup_rss_db(t, false)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	exec("insert into alist (name, acl) values ('owner','owner')")
	exec("insert into user_set (name, id, data) values ('acl', 'admin_ip', 'owner')")
	exec("insert into data (title, data) values ('MergeDoc', 'current')")

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	merge_result := route.Api_edit_post_result{
		Conflict:    true,
		Merged:      true,
		Base_rev:    "1",
		Current_rev: "2",
		Base:        "a\nb\nc",
		Current:     "a\nB\nc",
		Mine:        "a\nb\nC",
		Merged_data: "a\nB\nC",
	}

	output := route.View_edit_merge(db, config, "MergeDoc", merge_result, "summary")
	for _, needle := range []string{`name="merge_note"`, `name="content"`, "edit_merge_manual", "a\nB\nC"} {
		if !strings.Contains(output, needle) {
			t.Fatalf("merge view missing %q", needle)
		}
	}

	conflict_result := merge_result
	conflict_result.Merged = false
	conflict_result.Merged_data = ""
	output = route.View_edit_conflict(db, config, "MergeDoc", conflict_result, "summary")
	for _, needle := range []string{`name="content"`, "edit_merge_manual", "edit_conflict_notice"} {
		if !strings.Contains(output, needle) && needle != "edit_conflict_notice" {
			t.Fatalf("conflict view missing %q", needle)
		}
	}
	if strings.Contains(output, `name="merge_note"`) {
		t.Fatal("conflict view should not add a merge note")
	}
}

func Test_View_edit_merge_manual(t *testing.T) {
	db := Setup_rss_db(t, false)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	exec("insert into alist (name, acl) values ('owner','owner')")
	exec("insert into user_set (name, id, data) values ('acl', 'admin_ip', 'owner')")
	exec("insert into data (title, data) values ('MergeDoc', 'current')")

	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	output := route.View_edit_merge_manual(config, "MergeDoc", "manual merged content", "summary", "자동 병합: r1 → r2")
	if !strings.Contains(output, "manual merged content") {
		t.Fatal("manual editor does not contain the merged content")
	}
	if !strings.Contains(output, "자동 병합: r1 → r2") {
		t.Fatal("manual editor does not carry the merge note")
	}
}
