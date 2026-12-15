package test

import (
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_Reset_rebuilds_backlinks(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("reset seed exec: %v", err)
		}
	}

	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")
	admin := tool.Config{IP: "admin_ip"}

	exec("insert into data (title, data, type) values ('bl_src_a', '[[bl_dst_b]] content a', 'document')")
	exec("insert into data (title, data, type) values ('bl_dst_b', 'content b', 'document')")
	exec("insert into data (title, data, type) values ('bl_nolink', 'no links here', 'document')")

	out, api_err := route.Api_setting_backlink_reset_post(admin)
	if api_err != nil || out.Response != tool.Api_status_ok {
		t.Fatalf("reset response = %v, want ok", out)
	}

	if !Has_backlink(db, "bl_src_a", "bl_dst_b", t) {
		t.Fatalf("src_a does not backlink to bl_dst_b after reset")
	}
	if Has_backlink(db, "bl_src_a", "bl_nolink", t) {
		t.Fatalf("src_a unexpectedly backlinks to bl_nolink")
	}
	if Has_backlink(db, "bl_nolink", "bl_dst_b", t) {
		t.Fatalf("bl_nolink unexpectedly backlinks to bl_dst_b")
	}
}

func Test_Reset_does_not_restore_deleted_doc(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")
	admin := tool.Config{IP: "admin_ip"}

	exec("insert into data (title, data, type) values ('bl_del_a', '[[bl_dst_b]]', 'document')")
	exec("insert into data (title, data, type) values ('bl_dst_b', 'b', 'document')")

	exec("delete from data where title = 'bl_del_a'")

	out, api_err := route.Api_setting_backlink_reset_post(admin)

	if api_err != nil || out.Response != tool.Api_status_ok {
		t.Fatalf("reset response = %v, want ok (deleted doc must not be restored)", out)
	}

	if Has_backlink(db, "bl_del_a", "bl_dst_b", t) {
		t.Fatalf("deleted doc bl_del_a was incorrectly restored (backlink to bl_dst_b)")
	}
}

func Test_Restore_backlink_backup(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("restore exec: %v", err)
		}
	}
	doc := "bl_restore_a"

	exec("insert into data (title, data, type) values (?, 'content', 'document')", doc)
	exec("insert into back (link, title, type, data) values (?, 'orig_target', '', '')", doc)
	exec("insert into back (link, title, type, data) values (?, 'orig_target2', 'redirect', '')", doc)
	exec("insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, '', 'link_count', ?)", doc, "2")

	backup, err := route.Take_backlink_backup(db)
	if err != nil {
		t.Fatalf("Take_backlink_backup: %v", err)
	}

	if Has_backlink(db, doc, "orig_target", t) {
		t.Fatalf("backlink still present after Take_backlink_backup wipe")
	}

	exec("insert into back (link, title, type, data) values (?, 'wrong_target', '', '')", doc)
	exec("insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, '', 'link_count', ?)", doc, "99")

	if err := route.Restore_backlink_backup(db, doc, backup); err != nil {
		t.Fatalf("Restore_backlink_backup: %v", err)
	}

	if !Has_backlink(db, doc, "orig_target", t) {
		t.Fatalf("orig_target missing after restore")
	}
	if !Has_backlink(db, doc, "orig_target2", t) {
		t.Fatalf("orig_target2 (redirect) missing after restore")
	}
	if Has_backlink(db, doc, "wrong_target", t) {
		t.Fatalf("wrong_target present after restore (should be replaced)")
	}
}
