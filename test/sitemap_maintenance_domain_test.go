package test

import (
	"os"
	"path/filepath"
	"testing"

	"opennamu/route/tool"
)

func Test_Maintenance_sitemap_auto_skips_without_domain(t *testing.T) {
	t.Chdir(t.TempDir())
	db := New_test_db(t, filepath.Join(t.TempDir(), "sitemap-maintenance.db"))
	defer tool.DB_close(db)

	if _, err := db.Exec(`insert into data (title, data, type) values ('Doc', 'content', 'd')`); err != nil {
		t.Fatalf("insert document: %v", err)
	}

	Set_test_setting(db, t, "sitemap_auto_make", "1")
	Set_test_setting(db, t, "ua_expiration_date", "")
	Set_test_setting(db, t, "auth_history_expiration_date", "")

	if err := tool.Maintenance_daily(db); err != nil {
		t.Fatalf("daily maintenance must not fail on a missing domain setting: %v", err)
	}
	if _, err := os.Stat("sitemap.xml"); err == nil {
		t.Errorf("sitemap.xml must not be created when the domain setting is missing")
	}

	if _, err := db.Exec(`INSERT INTO other (name, data, coverage) VALUES ('domain', 'wiki.example.org', '')`); err != nil {
		t.Fatalf("insert domain setting: %v", err)
	}
	if err := tool.Maintenance_daily(db); err != nil {
		t.Fatalf("daily maintenance with a domain setting: %v", err)
	}
	if _, err := os.Stat("sitemap.xml"); err != nil {
		t.Fatalf("sitemap.xml missing after maintenance with a domain setting: %v", err)
	}
	if _, err := os.Stat("sitemap_0.xml"); err != nil {
		t.Fatalf("sitemap_0.xml missing after maintenance with a domain setting: %v", err)
	}
}
