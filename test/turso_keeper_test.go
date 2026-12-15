package test

import (
	"testing"
	"time"

	"opennamu/route/tool"
)

func keeper_attach_ms(t *testing.T) float64 {
	t.Helper()
	db := tool.DB_connect()
	defer tool.DB_close(db)

	start := time.Now()
	var one int
	if err := db.QueryRow(`select 1`).Scan(&one); err != nil {
		t.Fatalf("attach query: %v", err)
	}
	return time.Since(start).Seconds() * 1000
}

func Test_keeper_turso_start_stop_idempotent(t *testing.T) {
	if !tool.Turso_platform_supported() {
		t.Skip("turso unsupported platform")
	}
	audit_setup(t, "turso")
	tool.Stop_keeper()

	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("keeper start: %v", err)
	}
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("keeper start x2: %v", err)
	}

	warm := keeper_attach_ms(t)
	if warm > 10 {
		t.Errorf("attach after Start_keeper = %.2fms, want warm (<10ms) - held connection not warmed", warm)
	}
	t.Logf("turso keeper ON attach=%.2fms", warm)

	if err := tool.Stop_keeper(); err != nil {
		t.Fatalf("keeper stop: %v", err)
	}
	if err := tool.Stop_keeper(); err != nil {
		t.Fatalf("keeper stop x2: %v", err)
	}

	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("keeper re-start: %v", err)
	}
	if warm2 := keeper_attach_ms(t); warm2 > 10 {
		t.Errorf("attach after re-arm = %.2fms, want warm", warm2)
	}
	tool.Stop_keeper()
}

func Test_keeper_turso_rebind_on_type_change(t *testing.T) {
	if !tool.Turso_platform_supported() {
		t.Skip("turso unsupported platform")
	}
	dir := t.TempDir()

	t.Setenv("NAMU_DB", dir+"/shared")
	t.Setenv("NAMU_DB_TYPE", "sqlite")
	tool.DB_init()
	tool.Stop_keeper()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("sqlite keeper start: %v", err)
	}

	t.Setenv("NAMU_DB_TYPE", "turso")
	tool.DB_init()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("turso keeper start (rebind): %v", err)
	}
	if warm := keeper_attach_ms(t); warm > 10 {
		t.Errorf("attach after type-change rebind = %.2fms, want warm (<10ms) - keeper likely no-op'd on same path", warm)
	}
	tool.Stop_keeper()
}

func Test_keeper_turso_off_baseline(t *testing.T) {
	if !tool.Turso_platform_supported() {
		t.Skip("turso unsupported platform")
	}
	audit_setup(t, "turso")
	tool.Stop_keeper()

	cold := keeper_attach_ms(t)
	t.Logf("turso keeper OFF cold attach=%.2fms", cold)
	if cold < 10 {
		t.Logf("note: cold attach was fast (%.2fms) - instance may still be warm from audit_setup; informational only", cold)
	}
}

func Test_keeper_sqlite_sanity(t *testing.T) {
	audit_setup(t, "sqlite")

	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("sqlite keeper start: %v", err)
	}
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("sqlite keeper start x2: %v", err)
	}

	db := tool.DB_connect()
	var one int
	if err := db.QueryRow(`select 1`).Scan(&one); err != nil {
		t.Fatalf("query with keeper on: %v", err)
	}
	tool.DB_close(db)
}
