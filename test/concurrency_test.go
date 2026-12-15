package test

import (
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_long_write_lock_finish_or_clean_fail(t *testing.T) {
	cases := []struct {
		name string
		hold time.Duration
	}{
		{"short_hold", 250 * time.Millisecond},
		{"long_hold", 2 * time.Second},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := Setup_rebuild_db(t)
			defer tool.DB_close(db)

			admin := tool.Config{IP: "admin_ip"}

			var wg sync.WaitGroup
			var rebuildResponse string
			var rebuildPanic string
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
				_, _ = tx.Exec(`update data set data = data || 'lock' where title = 'Example'`)
				time.Sleep(c.hold)
			}()

			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() {
					if r := recover(); r != nil {
						rebuildPanic = fmt.Sprintf("%v", r)
					}
				}()
				out, api_err := route.Api_setting_backlink_reset_post_internal(admin, "fast")
				if api_err != nil {
					rebuildResponse = string(api_err.Status)
				} else {
					rebuildResponse = string(out.Response)
				}
			}()

			wg.Wait()
			elapsed := time.Since(start)
			t.Logf("response=%q elapsed=%s", rebuildResponse, elapsed)

			if rebuildPanic != "" {
				t.Fatalf("rebuild panicked: %s (elapsed=%s)", rebuildPanic, elapsed)
			}
			if rebuildResponse == "" || rebuildResponse == "require auth" {
				t.Fatalf("rebuild did not reach a terminal response (elapsed=%s)", elapsed)
			}

			if elapsed > 8*time.Second {
				t.Errorf("rebuild hung: elapsed=%s (want bounded)", elapsed)
			}
		})
	}
}

func Test_multi_write(t *testing.T) {
	for _, workers := range []int{10, 30, 50, 100} {
		t.Run("workers="+strconv.Itoa(workers), func(t *testing.T) {
			db := Setup_rebuild_db(t)
			defer tool.DB_close(db)

			admin := tool.Config{IP: "admin_ip"}

			var wg sync.WaitGroup
			var okCount, errCount, panicCount int64
			start := time.Now()
			for i := 0; i < workers; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer func() {
						if r := recover(); r != nil {
							atomic.AddInt64(&panicCount, 1)
						}
					}()
					out, api_err := route.Api_setting_backlink_reset_post_internal(admin, "fast")
					resp := out.Response
					if api_err != nil {
						resp = api_err.Status
					}
					switch resp {
					case "ok", "partial_failure", "failure":
						atomic.AddInt64(&okCount, 1)
					default:
						atomic.AddInt64(&errCount, 1)
					}
				}()
			}
			wg.Wait()
			elapsed := time.Since(start)
			t.Logf("workers=%d ok=%d err=%d panic=%d elapsed=%s",
				workers, okCount, errCount, panicCount, elapsed)
			if panicCount != 0 {
				t.Fatalf("rebuild panicked under %d workers: %d", workers, panicCount)
			}

			if elapsed > 60*time.Second {
				t.Fatalf("multi_write %d hung: elapsed=%s", workers, elapsed)
			}
			if okCount+errCount == 0 {
				t.Fatalf("multi_write %d: no worker reached a terminal state (ok=%d err=%d)", workers, okCount, errCount)
			}
		})
	}
}
