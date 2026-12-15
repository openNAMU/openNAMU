package test

import (
	"testing"
	"time"

	"opennamu/route/tool"
)

func Keeper_switch_to_mysql(t *testing.T, prev_db, prev_type string) {
	t.Helper()

	t.Setenv("NAMU_DB_TYPE", "mysql")
	t.Setenv("NAMU_DB", prev_db+"_mysql")
	tool.DB_boot()

	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("mysql keeper arm (release of previous keeper) failed: %v", err)
	}

	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("mysql keeper arm x2: %v", err)
	}

	if err := tool.Stop_keeper(); err != nil {
		t.Fatalf("mysql keeper stop: %v", err)
	}
	if err := tool.Stop_keeper(); err != nil {
		t.Fatalf("mysql keeper stop x2: %v", err)
	}
}

func Test_keeper_release_on_switch_to_mysql(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NAMU_DB", dir+"/a")
	t.Setenv("NAMU_DB_TYPE", "sqlite")
	tool.DB_init()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("sqlite keeper start: %v", err)
	}

	Keeper_switch_to_mysql(t, dir+"/a", "sqlite")

	t.Setenv("NAMU_DB_TYPE", "sqlite")
	t.Setenv("NAMU_DB", dir+"/a")
	tool.DB_boot()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("sqlite keeper re-arm after mysql switch: %v", err)
	}
	if err := tool.Stop_keeper(); err != nil {
		t.Fatalf("sqlite keeper stop: %v", err)
	}
}

func Test_keeper_release_on_switch_from_turso_to_mysql(t *testing.T) {
	if !tool.Turso_platform_supported() {
		t.Skip("turso unsupported platform")
	}

	dir := t.TempDir()
	t.Setenv("NAMU_DB", dir+"/t")
	t.Setenv("NAMU_DB_TYPE", "turso")
	tool.DB_init()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("turso keeper start: %v", err)
	}

	warm := Attach_series_ms(t, 3)
	if warm > 10 {
		t.Fatalf("turso keeper attach = %.2fms before switch, expected warm", warm)
	}

	Keeper_switch_to_mysql(t, dir+"/t", "turso")

	t.Setenv("NAMU_DB_TYPE", "turso")
	t.Setenv("NAMU_DB", dir+"/t")
	tool.DB_boot()
	cold := Attach_series_ms(t, 3)
	t.Logf("turso attach: keeper-armed %.2fms -> after mysql switch re-open %.2fms", warm, cold)
	if cold < 10 {
		t.Errorf("attach after switch-back = %.2fms, want cold (>=10ms) - old turso keeper survived the mysql switch", cold)
	}
}

func Test_keeper_mysql_alone_noop(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NAMU_DB", dir+"/m")
	t.Setenv("NAMU_DB_TYPE", "mysql")
	tool.DB_boot()

	for i := 0; i < 2; i++ {
		if err := tool.Start_keeper(); err != nil {
			t.Fatalf("mysql Start_keeper #%d: %v", i+1, err)
		}
		if err := tool.Stop_keeper(); err != nil {
			t.Fatalf("mysql Stop_keeper #%d: %v", i+1, err)
		}
	}

	if err := tool.Stop_keeper(); err != nil {
		t.Fatalf("mysql Stop_keeper extra: %v", err)
	}
}

func Test_keeper_unknown_type_releases(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NAMU_DB", dir+"/u")
	t.Setenv("NAMU_DB_TYPE", "sqlite")
	tool.DB_init()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("sqlite keeper start: %v", err)
	}

	t.Setenv("NAMU_DB_TYPE", "totally_unknown_type")
	tool.DB_boot()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("unknown-type keeper arm (release path) failed: %v", err)
	}
	if err := tool.Stop_keeper(); err != nil {
		t.Fatalf("keeper stop after unknown-type switch: %v", err)
	}
}

func Attach_series_ms(t *testing.T, n int) float64 {
	t.Helper()
	var times []float64
	for i := 0; i < n; i++ {
		db := tool.DB_connect()
		start := time.Now()
		var one int
		if err := db.QueryRow(`select 1`).Scan(&one); err != nil {
			tool.DB_close(db)
			t.Fatalf("attach query: %v", err)
		}
		times = append(times, time.Since(start).Seconds()*1000)
		tool.DB_close(db)
	}

	for i := 0; i < len(times); i++ {
		for j := i + 1; j < len(times); j++ {
			if times[j] < times[i] {
				times[i], times[j] = times[j], times[i]
			}
		}
	}
	return times[len(times)/2]
}
