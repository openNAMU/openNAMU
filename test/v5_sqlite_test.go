package test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_v5_sqlite_read_during_write(t *testing.T) {
	db := Setup_query_api_db(t)
	defer tool.DB_close(db)

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}
	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")

	anon := tool.Config{}
	admin := tool.Config{IP: "admin_ip"}
	hold := 2 * time.Second

	var wg sync.WaitGroup
	var panicCount int64
	start := time.Now()

	wg.Add(1)
	go func() {
		defer wg.Done()
		tx, err := db.Begin()
		if err != nil {
			t.Errorf("writer begin: %v", err)
			return
		}
		defer tx.Rollback()
		_, _ = tx.Exec(`update data set data = data || 'w' where title = 'Alpha'`)
		time.Sleep(hold)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				atomic.AddInt64(&panicCount, 1)
			}
		}()

		r := route.Api_external_docs_for_host(anon, "1", "https://example.com/Page")
		if r.Response != tool.Api_status_ok {
			t.Errorf("docs_for_host response=%v (want ok)", r)
		}
		r = route.Api_external_docs_for_host(anon, "1", "https://EXAMPL.eCom/page")
		if r.Response != tool.Api_status_ok {
			t.Errorf("docs_for_host case response=%v (want ok)", r.Response)
		}

		r = route.Api_external_all_hosts(admin, "1")
		if r.Response != tool.Api_status_ok {
			t.Errorf("all_hosts response=%v (want ok)", r.Response)
		}
	}()

	wg.Wait()
	elapsed := time.Since(start)
	t.Logf("elapsed=%s panics=%d", elapsed, panicCount)

	if panicCount != 0 {
		t.Fatalf("V5 read panicked during write: %d", panicCount)
	}
	if elapsed > 12*time.Second {
		t.Fatalf("V5 read hung during write: elapsed=%s", elapsed)
	}
}
