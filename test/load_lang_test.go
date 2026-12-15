package test

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"opennamu/route/tool"
)

func load_lang_setup(t *testing.T, backend string) *sql.DB {
	t.Helper()
	db := audit_setup(t, backend)
	audit_seed_auth(db, t)
	return db
}

func set_other_language(db *sql.DB, language string) {
	if _, err := db.Exec(`delete from other where name = 'language'`); err != nil {
		panic(err)
	}
	if _, err := db.Exec(`insert into other (name, data, coverage) values ('language', ?, '')`, language); err != nil {
		panic(err)
	}
}

func Test_load_lang_language_switch_immediate(t *testing.T) {
	db := load_lang_setup(t, "sqlite")

	if got := tool.Get_language(tool.Get_lang_db(), "language_tag", false); got != "ko-KR" {
		t.Fatalf("default language = %q, want ko-KR", got)
	}

	set_other_language(db, "en-US")
	if got := tool.Get_language(tool.Get_lang_db(), "language_tag", false); got != "en-US" {
		t.Fatalf("after switch language = %q, want en-US (immediate reflection broken)", got)
	}

	rendered := tool.Get_template(db, tool.Config{IP: "admin_ip", Session: &emptySession{}},
		"lang_switch", "", nil, nil, map[string]string{})
	if !strings.Contains(rendered, `lang="en-US"`) {
		t.Fatalf("rendered page did not reflect en-US immediately")
	}

	set_other_language(db, "ko-KR")
	if got := tool.Get_language(tool.Get_lang_db(), "language_tag", false); got != "ko-KR" {
		t.Fatalf("after switch-back language = %q, want ko-KR", got)
	}
	rendered = tool.Get_template(db, tool.Config{IP: "admin_ip", Session: &emptySession{}},
		"lang_switch", "", nil, nil, map[string]string{})
	if !strings.Contains(rendered, `lang="ko-KR"`) {
		t.Fatalf("rendered page did not reflect ko-KR after switch-back")
	}
}

func Test_load_lang_db_switch_no_stale_language(t *testing.T) {
	db_a := load_lang_setup(t, "sqlite")

	set_other_language(db_a, "en-US")
	if got := tool.Get_language(tool.Get_lang_db(), "language_tag", false); got != "en-US" {
		t.Fatalf("DB A language = %q, want en-US", got)
	}

	t.Setenv("NAMU_DB", t.TempDir()+"/switched")
	tool.DB_init()

	if got := tool.Get_language(tool.Get_lang_db(), "language_tag", false); got != "ko-KR" {
		t.Fatalf("after DB switch language = %q, want ko-KR (stale pool returned previous DB language)", got)
	}
}

func Test_load_lang_missing_key_and_escape(t *testing.T) {
	load_lang_setup(t, "sqlite")
	shared := tool.Get_lang_db()

	got := tool.Get_language(shared, "definitely_missing_key_zzz", false)
	if !strings.Contains(got, "definitely_missing_key_zzz") || !strings.Contains(got, "(") {
		t.Fatalf("missing key fallback = %q, want the \"key (lang)\" format", got)
	}

	for _, key := range []string{"language_tag", "save", "key", "definitely_missing_key_zzz"} {
		raw := tool.Get_language(shared, key, true)
		escaped := tool.Get_language(shared, key, false)
		if escaped != tool.HTML_escape(raw) {
			t.Fatalf("escape mismatch for %q: escaped=%q want %q", key, escaped, tool.HTML_escape(raw))
		}

		if tool.Get_language(shared, key, false) != escaped {
			t.Fatalf("repeated Get_language for %q is not stable", key)
		}
	}
}

func Test_load_lang_concurrent_render_race(t *testing.T) {
	db := load_lang_setup(t, "sqlite")
	audit_seed_docs(db, t, 4)

	panic_cnt := atomic.Int64{}
	ts := audit_http_server(t, &panic_cnt)

	const clients = 16
	const iters = 5
	var wg sync.WaitGroup
	var mismatches atomic.Int64
	start := make(chan struct{})
	for c := 0; c < clients; c++ {
		wg.Add(1)
		go func(c int) {
			defer wg.Done()
			client := &http.Client{Timeout: 15 * time.Second}
			own := fmt.Sprintf("LANG_ISO_MARKER_%02d", c)
			doc := fmt.Sprintf("lang_doc_%02d", c)
			tool.Exec_DB(db, `insert into data (title, data) values (?, ?)`, doc, own)
			<-start
			for i := 0; i < iters; i++ {

				if got := tool.Get_language(tool.Get_lang_db(), "language_tag", false); got != "ko-KR" {
					mismatches.Add(1)
				}
				resp, err := client.Get(ts.URL + "/w/" + doc_label(doc))
				if err != nil {
					mismatches.Add(1)
					continue
				}
				full, ferr := io.ReadAll(resp.Body)
				resp.Body.Close()
				if ferr != nil || resp.StatusCode != http.StatusOK {
					mismatches.Add(1)
					continue
				}
				body := string(full)
				if !strings.Contains(body, own) {
					mismatches.Add(1)
				}
				for other := 0; other < clients; other++ {
					if other != c && strings.Contains(body, fmt.Sprintf("LANG_ISO_MARKER_%02d", other)) {
						mismatches.Add(1)
					}
				}
			}
		}(c)
	}
	close(start)
	wg.Wait()

	if mismatches.Load() != 0 {
		t.Errorf("language/render isolation mismatches=%d panics=%d", mismatches.Load(), panic_cnt.Load())
	}
	if panic_cnt.Load() != 0 {
		t.Errorf("handler panics=%d", panic_cnt.Load())
	}
}

func Test_load_lang_stress_optin(t *testing.T) {
	if os.Getenv("LOAD_LANG_STRESS") != "1" {
		t.Skip("stress: set LOAD_LANG_STRESS=1 to run")
	}

	db := load_lang_setup(t, "turso")
	audit_seed_docs(db, t, 8)

	panic_cnt := atomic.Int64{}
	ts := audit_http_server(t, &panic_cnt)

	var wg sync.WaitGroup
	var bad atomic.Int64
	start := make(chan struct{})
	for c := 0; c < 32; c++ {
		wg.Add(1)
		go func(c int) {
			defer wg.Done()
			client := &http.Client{Timeout: 30 * time.Second}
			own := fmt.Sprintf("LANG_STRESS_MARKER_%02d", c)
			doc := fmt.Sprintf("lang_stress_%02d", c)
			tool.Exec_DB(db, `insert into data (title, data) values (?, ?)`, doc, own)
			<-start
			for i := 0; i < 20; i++ {
				resp, err := client.Get(ts.URL + "/w/" + doc_label(doc))
				if err != nil {
					bad.Add(1)
					continue
				}
				full, ferr := io.ReadAll(resp.Body)
				resp.Body.Close()
				if ferr != nil || !strings.Contains(string(full), own) || resp.StatusCode != http.StatusOK {
					bad.Add(1)
				}
			}
		}(c)
	}
	close(start)
	wg.Wait()
	if bad.Load() != 0 || panic_cnt.Load() != 0 {
		t.Errorf("stress bad responses=%d panics=%d", bad.Load(), panic_cnt.Load())
	}
}
