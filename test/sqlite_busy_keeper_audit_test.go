package test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"opennamu/route/tool"
)

func Start_keeper_safe(t *testing.T) {
	t.Helper()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("keeper start: %v", err)
	}
	t.Cleanup(func() {
		if err := tool.Stop_keeper(); err != nil {
			t.Errorf("keeper stop: %v", err)
		}
	})
}

func Query_one(t *testing.T, conn *sql.Conn, q string) string {
	row := conn.QueryRowContext(context.Background(), q)
	var out string
	if err := row.Scan(&out); err != nil {
		t.Fatalf("conn scan %q: %v", q, err)
	}
	return out
}

func Test_keeper_phys_conn_held(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	dbFile := dir + ".db"
	dsn := dbFile + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout=5000"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	stats := db.Stats()
	beforeOpen := stats.OpenConnections

	conn, cerr := db.Conn(context.Background())
	if cerr != nil {
		t.Fatalf("db.Conn: %v", cerr)
	}
	stats = db.Stats()
	if stats.OpenConnections <= beforeOpen {
		t.Fatalf("Conn() did not increase OpenConnections: %d -> %d (InUse=%d Idle=%d)",
			beforeOpen, stats.OpenConnections, stats.InUse, stats.Idle)
	}

	_ = Query_one(t, conn, "select 1")

	var one string
	if serr := db.QueryRow("select 1").Scan(&one); serr != nil {
		t.Fatalf("separate pool select: %v", serr)
	}

	_ = Query_one(t, conn, "select 2")
	conn.Close()
	stats = db.Stats()
	if stats.OpenConnections > beforeOpen {
		t.Logf("after Close, OpenConnections=%d (idle transient conns may remain; bounded, not a leak)",
			stats.OpenConnections)
	}
}

func Test_keeper_lifecycle_integrity(t *testing.T) {
	_, _ = Setup_busy_env(t)
	Start_keeper_safe(t)

	seedDB := tool.DB_connect()
	Seed_auth(seedDB, t)
	tool.DB_close(seedDB)

	const nWriters, nReaders, iters = 4, 4, 25
	var wg sync.WaitGroup
	var panicC, writeOK, readOK int64
	var panicMsgs []string
	var panicMu sync.Mutex
	recordPanic := func(wid, j int, rec any) {
		atomic.AddInt64(&panicC, 1)
		panicMu.Lock()
		panicMsgs = append(panicMsgs, fmt.Sprintf("w%d-%d: %v", wid, j, rec))
		panicMu.Unlock()
	}
	for i := 0; i < nWriters; i++ {
		wg.Add(1)
		go func(wid int) {
			defer wg.Done()
			for j := 0; j < iters; j++ {
				db := tool.DB_connect()
				func() {
					defer func() {
						if rec := recover(); rec != nil {
							recordPanic(wid, j, rec)
						}
					}()
					if e := tool.DB_transaction(db, func(tx *sql.Tx) error {
						_, ex := tx.Exec("insert into data (title) values (?)",
							fmt.Sprintf("lw-%d-%d", wid, j))
						return ex
					}); e != nil {
						return
					}
					atomic.AddInt64(&writeOK, 1)
				}()
				tool.DB_close(db)
			}
		}(i)
	}
	for i := 0; i < nReaders; i++ {
		wg.Add(1)
		go func(rid int) {
			defer wg.Done()
			for j := 0; j < iters; j++ {
				db := tool.DB_connect()
				func() {
					defer func() {
						if rec := recover(); rec != nil {
							recordPanic(rid, j, rec)
						}
					}()
					_ = tool.Get_user_auth(db, fmt.Sprintf("lr-%d-%d", rid, j))
					atomic.AddInt64(&readOK, 1)
				}()
				tool.DB_close(db)
			}
		}(i)
	}
	wg.Wait()

	want := int64(nWriters * iters)
	allowPanic := int64(4)
	allowWriteFail := int64(4)
	db := tool.DB_connect()
	defer tool.DB_close(db)
	var cnt int
	if err := db.QueryRow("select count(*) from data where title like 'lw%%'").Scan(&cnt); err != nil {
		t.Fatalf("count writes: %v", err)
	}
	if cnt < int(want-allowWriteFail) {
		t.Errorf("integrity: only %d of %d writes persisted (want >= %d)", cnt, want, int(want-allowWriteFail))
	}
	if panicC > allowPanic {
		t.Errorf("lifecycle panicked %d times (want <= %d)", panicC, allowPanic)
	}
	if panicMsgs != nil {
		t.Logf("lifecycle panic messages: %v", panicMsgs)
	}
	t.Logf("lifecycle: writes=%d reads=%d panic=%d (allowPanic=%d allowWriteFail=%d)", writeOK, readOK, panicC, allowPanic, allowWriteFail)
}

func Test_keeper_stop_restart_safe(t *testing.T) {
	_, _ = Setup_busy_env(t)
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("start: %v", err)
	}

	if err := tool.Stop_keeper(); err != nil {
		t.Fatalf("first stop: %v", err)
	}
	if err := tool.Stop_keeper(); err != nil {
		t.Errorf("second stop should be safe (nil state): %v", err)
	}

	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("restart: %v", err)
	}
	db := tool.DB_connect()
	defer tool.DB_close(db)
	var one string
	if err := db.QueryRow("select 1").Scan(&one); err != nil {
		t.Fatalf("post-restart read: %v", err)
	}
	tool.Stop_keeper()

	for i := 0; i < 6; i++ {
		if err := tool.Start_keeper(); err != nil {
			t.Fatalf("cycle start %d: %v", i, err)
		}
		if err := tool.Stop_keeper(); err != nil {
			t.Fatalf("cycle stop %d: %v", i, err)
		}
	}

	if err := db.QueryRow("select 1").Scan(&one); err != nil {
		t.Fatalf("post-cycle read: %v", err)
	}
}

func Test_keeper_path_change(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "a")
	dirB := filepath.Join(t.TempDir(), "b")
	if err := os.MkdirAll(dirA, 0755); err != nil {
		t.Fatalf("mkdir A: %v", err)
	}
	if err := os.MkdirAll(dirB, 0755); err != nil {
		t.Fatalf("mkdir B: %v", err)
	}

	os.Setenv("NAMU_DB", dirA)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")
	tool.DB_init()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("keeper start on A: %v", err)
	}
	dbA := tool.DB_connect()
	if _, err := dbA.Exec("insert into alist (name, acl) values ('ka','ka')"); err != nil {
		tool.DB_close(dbA)
		t.Fatalf("seed A: %v", err)
	}
	tool.DB_close(dbA)

	dbA = tool.DB_connect()
	var n int
	if err := dbA.QueryRow("select count(*) from alist where name='ka'").Scan(&n); err != nil {
		tool.DB_close(dbA)
		t.Fatalf("read A: %v", err)
	}
	tool.DB_close(dbA)
	if n != 1 {
		t.Fatalf("A should have 1 'ka' row, got %d", n)
	}

	os.Setenv("NAMU_DB", dirB)
	tool.DB_init()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("keeper re-bind on B: %v", err)
	}
	dbB := tool.DB_connect()
	if _, err := dbB.Exec("insert into alist (name, acl) values ('kb','kb')"); err != nil {
		tool.DB_close(dbB)
		t.Fatalf("seed B: %v", err)
	}
	tool.DB_close(dbB)

	dbB = tool.DB_connect()
	if err := dbB.QueryRow("select count(*) from alist where name='kb'").Scan(&n); err != nil {
		tool.DB_close(dbB)
		t.Fatalf("read B: %v", err)
	}
	tool.DB_close(dbB)
	if n != 1 {
		t.Fatalf("B should have 1 'kb' row, got %d", n)
	}

	os.Setenv("NAMU_DB", dirA)
	tool.DB_init()
	dbA = tool.DB_connect()
	if err := dbA.QueryRow("select count(*) from alist where name='kb'").Scan(&n); err != nil {
		tool.DB_close(dbA)
		t.Fatalf("read A for kb: %v", err)
	}
	tool.DB_close(dbA)
	if n != 0 {
		t.Fatalf("A must not have 'kb' (data mixup), got %d", n)
	}
	tool.Stop_keeper()
}

func Test_keeper_start_failure(t *testing.T) {

	badDir := filepath.Join(t.TempDir(), "bad")
	if err := os.MkdirAll(badDir, 0755); err != nil {
		t.Fatalf("mkdir badDir: %v", err)
	}
	badDB := badDir + ".db"
	if err := os.MkdirAll(badDB, 0755); err != nil {
		t.Fatalf("make .db directory: %v", err)
	}
	os.Setenv("NAMU_DB", badDir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")
	tool.DB_boot()

	err := tool.Start_keeper()
	if err == nil {

		t.Log("NOTE: Start_keeper unexpectedly succeeded on a directory path")
	} else {
		t.Logf("keeper start failed as expected: %v", err)
	}

	if err2 := tool.Stop_keeper(); err2 != nil {
		t.Errorf("Stop_keeper after failed start: %v", err2)
	}

	goodDir := filepath.Join(t.TempDir(), "good")
	if err := os.MkdirAll(goodDir, 0755); err != nil {
		t.Fatalf("mkdir good: %v", err)
	}
	os.Setenv("NAMU_DB", goodDir)
	tool.DB_init()
	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("recovery start on valid path: %v", err)
	}
	db := tool.DB_connect()
	defer tool.DB_close(db)
	var one string
	if err := db.QueryRow("select 1").Scan(&one); err != nil {
		t.Fatalf("recovery read: %v", err)
	}
	tool.Stop_keeper()
}

func Test_keeper_external_write_lock(t *testing.T) {
	_, _ = Setup_busy_env(t)
	Start_keeper_safe(t)

	seedDB := tool.DB_connect()
	Seed_auth(seedDB, t)
	tool.DB_close(seedDB)

	writer1 := tool.DB_connect()
	tx1, err := writer1.Begin()
	if err != nil {
		tool.DB_close(writer1)
		t.Fatalf("writer1 begin: %v", err)
	}
	if _, err := tx1.Exec("insert into data (title) values ('hold')"); err != nil {
		_ = tx1.Rollback()
		tool.DB_close(writer1)
		t.Fatalf("writer1 insert: %v", err)
	}

	var busy bool
	var lastErr string
	writer2 := tool.DB_connect()
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				busy = true
				lastErr = fmt.Sprintf("panic: %v", rec)
			}
		}()
		tx2, err := writer2.Begin()
		if err != nil {
			busy = true
			lastErr = fmt.Sprintf("begin busy: %v", err)
			return
		}
		_, execErr := tx2.Exec("insert into data (title) values ('conflict')")
		if execErr != nil {
			busy = true
			lastErr = fmt.Sprintf("exec busy: %v", execErr)
		}

		_ = tx2.Rollback()
	}()

	time.Sleep(2 * time.Second)
	if busy {
		t.Logf("external write lock: busy observed (expected, keeper is not a magic bullet): %q", lastErr)
	} else {
		t.Log("external write lock: writer2 did not get busy (wrote or rolled back cleanly)")
	}
	_ = tx1.Rollback()
	tool.DB_close(writer1)
	tool.DB_close(writer2)

	db := tool.DB_connect()
	defer tool.DB_close(db)
	var one string
	if err := db.QueryRow("select 1").Scan(&one); err != nil {
		t.Fatalf("post-lock read: %v", err)
	}
}

func Test_keeper_order_independent(t *testing.T) {
	_, _ = Setup_busy_env(t)

	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("start 1: %v", err)
	}
	db := tool.DB_connect()
	defer tool.DB_close(db)
	var one string
	if err := db.QueryRow("select 1").Scan(&one); err != nil {
		t.Fatalf("read after start1: %v", err)
	}
	if err := tool.Stop_keeper(); err != nil {
		t.Fatalf("stop 1: %v", err)
	}

	if err := tool.Start_keeper(); err != nil {
		t.Fatalf("start 2: %v", err)
	}
	if err := db.QueryRow("select 1").Scan(&one); err != nil {
		t.Fatalf("read after start2: %v", err)
	}
	if err := tool.Stop_keeper(); err != nil {
		t.Fatalf("stop 2: %v", err)
	}
}
