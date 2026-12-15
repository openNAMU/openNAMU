package test

import (
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"opennamu/route/tool"
)

type abCounts struct {
	total, busyPrep, busyScan, other, panic int64
}

func (c *abCounts) Add(r *churnResult) {
	c.total += r.total
	c.busyPrep += r.busyPrep
	c.busyScan += r.busyScan
	c.other += r.other
	c.panic += r.panic
}

func Run_abchurn(t *testing.T, mode bool, writerShare int, authMode bool, iters int) *churnResult {
	_, _ = Setup_busy_env(t)
	seedDB := tool.DB_connect()
	Seed_auth(seedDB, t)
	tool.DB_close(seedDB)

	var stopKeeper func()
	if mode {
		if err := tool.Start_keeper(); err != nil {
			t.Fatalf("keeper start: %v", err)
		}
		stopKeeper = func() {
			if err := tool.Stop_keeper(); err != nil {
				t.Errorf("keeper stop: %v", err)
			}
		}
	}
	defer func() {
		if stopKeeper != nil {
			stopKeeper()
		}
	}()

	return Run_churn(t, 16, iters, writerShare, authMode)
}

func Heavy_ab(t *testing.T, workers, iters, repeats, writerShare int, authMode bool) (abCounts, abCounts) {
	var base, patch abCounts
	for rep := 1; rep <= repeats; rep++ {
		base.Add(Run_abchurn(t, false, writerShare, authMode, iters))
		patch.Add(Run_abchurn(t, true, writerShare, authMode, iters))
	}
	return base, patch
}

func Log_ab(t *testing.T, label string, base, patch abCounts) {
	t.Logf("%s baseline: total=%d busy@prepare=%d busy@scan=%d other=%d panic=%d",
		label, base.total, base.busyPrep, base.busyScan, base.other, base.panic)
	t.Logf("%s patched : total=%d busy@prepare=%d busy@scan=%d other=%d panic=%d",
		label, patch.total, patch.busyPrep, patch.busyScan, patch.other, patch.panic)
}

func Keeper_ab_read_churn_once(t *testing.T, rep int) {
	t.Helper()
	const iters = 300
	var base, patch abCounts
	start := time.Now()
	base.Add(Run_abchurn(t, false, 0, false, iters))
	patch.Add(Run_abchurn(t, true, 0, false, iters))
	elapsed := time.Since(start)
	t.Logf("read-churn A/B rep=%d elapsed=%s iters=%d", rep, elapsed, iters)
	t.Logf("  baseline: total=%d busy@prepare=%d busy@scan=%d other=%d panic=%d",
		base.total, base.busyPrep, base.busyScan, base.other, base.panic)
	t.Logf("  patched : total=%d busy@prepare=%d busy@scan=%d other=%d panic=%d",
		patch.total, patch.busyPrep, patch.busyScan, patch.other, patch.panic)

	if patch.panic != 0 {
		t.Fatalf("patched keeper read churn panicked: %d", patch.panic)
	}
	if patch.busyPrep != 0 {
		t.Errorf("patched keeper read churn still had busy@prepare=%d (want 0)", patch.busyPrep)
	}
	if patch.busyScan != 0 {
		t.Errorf("patched keeper read churn still had busy@scan=%d (want 0)", patch.busyScan)
	}
}

func Test_keeper_ab_read_churn_1(t *testing.T) { Keeper_ab_read_churn_once(t, 1) }
func Test_keeper_ab_read_churn_2(t *testing.T) { Keeper_ab_read_churn_once(t, 2) }
func Test_keeper_ab_read_churn_3(t *testing.T) { Keeper_ab_read_churn_once(t, 3) }

func Keeper_ab_auth_churn_once(t *testing.T, rep int) {
	t.Helper()
	const iters = 200
	var base, patch abCounts
	start := time.Now()
	base.Add(Run_abchurn(t, false, 0, true, iters))
	patch.Add(Run_abchurn(t, true, 0, true, iters))
	elapsed := time.Since(start)
	t.Logf("auth-churn A/B rep=%d elapsed=%s iters=%d", rep, elapsed, iters)
	t.Logf("  baseline: total=%d busy@prepare=%d busy@scan=%d other=%d panic=%d",
		base.total, base.busyPrep, base.busyScan, base.other, base.panic)
	t.Logf("  patched : total=%d busy@prepare=%d busy@scan=%d other=%d panic=%d",
		patch.total, patch.busyPrep, patch.busyScan, patch.other, patch.panic)

	if patch.panic != 0 {
		t.Fatalf("patched keeper auth churn panicked: %d", patch.panic)
	}
	if patch.busyPrep != 0 {
		t.Errorf("patched keeper auth churn still had busy@prepare=%d (want 0)", patch.busyPrep)
	}
	if patch.busyScan != 0 {
		t.Errorf("patched keeper auth churn still had busy@scan=%d (want 0)", patch.busyScan)
	}
}

func Test_keeper_ab_auth_churn_1(t *testing.T) { Keeper_ab_auth_churn_once(t, 1) }
func Test_keeper_ab_auth_churn_2(t *testing.T) { Keeper_ab_auth_churn_once(t, 2) }
func Test_keeper_ab_auth_churn_3(t *testing.T) { Keeper_ab_auth_churn_once(t, 3) }

func Test_keeper_pragmas(t *testing.T) {
	_, _ = Setup_busy_env(t)
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("keeper start: %v", err)
	}
	defer tool.Stop_keeper()

	db := tool.DB_connect()
	defer tool.DB_close(db)
	var journal, bt string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&journal); err != nil {
		t.Fatalf("journal_mode: %v", err)
	}
	if err := db.QueryRow("PRAGMA busy_timeout").Scan(&bt); err != nil {
		t.Fatalf("busy_timeout: %v", err)
	}
	t.Logf("keeper active: journal_mode=%q busy_timeout=%q", journal, bt)
	if journal != "wal" {
		t.Errorf("expected journal_mode=wal got %q", journal)
	}
	if bt != "5000" {
		t.Errorf("expected busy_timeout=5000 got %q", bt)
	}
}

func Test_keeper_read_parallelism(t *testing.T) {
	_, _ = Setup_busy_env(t)
	seedDB := tool.DB_connect()
	Seed_auth(seedDB, t)
	if _, err := seedDB.Exec("insert into data (title) values ('Para')"); err != nil {
		tool.DB_close(seedDB)
		t.Fatalf("seed para: %v", err)
	}
	tool.DB_close(seedDB)

	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("keeper start: %v", err)
	}
	defer tool.Stop_keeper()

	const readers, writers, iters = 8, 2, 64
	var wg sync.WaitGroup
	var panicCount int64
	var readOK int64
	start := time.Now()
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iters; j++ {
				db := tool.DB_connect()
				func() {
					defer func() {
						if rec := recover(); rec != nil {
							atomic.AddInt64(&panicCount, 1)
						}
					}()
					_ = tool.Get_user_auth(db, fmt.Sprintf("r%d-%d", i, j))
					atomic.AddInt64(&readOK, 1)
				}()
				tool.DB_close(db)
			}
		}()
	}
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iters; j++ {
				db := tool.DB_connect()
				_ = tool.DB_transaction(db, func(tx *sql.Tx) error {
					_, e := tx.Exec("insert into data (title) values (?)", fmt.Sprintf("w%d-%d", i, j))
					return e
				})
				tool.DB_close(db)
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)
	t.Logf("keeper read parallelism readers=%d writers=%d iters=%d elapsed=%s readOK=%d panic=%d",
		readers, writers, iters, elapsed, readOK, panicCount)
	if panicCount != 0 {
		t.Errorf("keeper read parallelism panicked: %d", panicCount)
	}
	if elapsed > 60*time.Second {
		t.Errorf("keeper read parallelism hung: %s (want < 60s)", elapsed)
	}
}
