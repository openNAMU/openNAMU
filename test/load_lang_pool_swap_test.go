package test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"opennamu/route/tool"
)

func Test_load_lang_pool_swap_verified_handoff(t *testing.T) {
	db_a := Load_lang_setup(t, "sqlite")
	Set_other_language(db_a, "en-US")

	if got := tool.Get_language_shared("language_tag", false); got != "en-US" {
		t.Fatalf("DB A language = %q, want en-US", got)
	}

	const readers = 8
	var bad atomic.Int64
	var panics atomic.Int64
	var en_us_reads, ko_kr_reads atomic.Int64
	pause := make(chan struct{})
	var wg sync.WaitGroup

	for r := 0; r < readers; r++ {
		wg.Add(1)
		go func(r int) {
			defer wg.Done()
			defer func() {
				if rec := recover(); rec != nil {
					panics.Add(1)
				}
			}()
			for {
				select {
				case <-pause:
					return
				default:
				}
				got := tool.Get_language_shared("language_tag", false)
				switch got {
				case "en-US":
					en_us_reads.Add(1)
				case "ko-KR":
					ko_kr_reads.Add(1)
				default:
					bad.Add(1)
				}
			}
		}(r)
	}

	time.Sleep(100 * time.Millisecond)
	close(pause)
	wg.Wait()

	t.Setenv("NAMU_DB", t.TempDir()+"/swap_target")
	tool.DB_init()
	_ = tool.Get_lang_db()

	after := tool.Get_language_shared("language_tag", false)

	if bad.Load() != 0 {
		t.Errorf("unexpected language values during swap: %d", bad.Load())
	}
	if panics.Load() != 0 {
		t.Errorf("closed-pool panics during swap: %d", panics.Load())
	}
	if after != "ko-KR" {
		t.Errorf("language after swap = %q, want ko-KR (stale pool)", after)
	}
	if en_us_reads.Load() == 0 {
		t.Errorf("no pre-swap reads observed")
	}
	t.Logf("swap lease test en_us=%d ko_kr=%d bad=%d panics=%d",
		en_us_reads.Load(), ko_kr_reads.Load(), bad.Load(), panics.Load())
}

func Test_load_lang_shared_pool_reuse(t *testing.T) {
	db := Load_lang_setup(t, "sqlite")

	first := tool.Get_language_shared("language_tag", false)
	Set_other_language(db, "en-US")
	second := tool.Get_language_shared("language_tag", false)

	if first != "ko-KR" || second != "en-US" {
		t.Fatalf("shared pool reads = %q then %q, want ko-KR then en-US", first, second)
	}
}
