package test

import (
	"database/sql"
	stdjson "encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

func New_edit_server(t *testing.T, adminIP string) *httptest.Server {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	r.POST("/w/:doc_name/edit", func(c *gin.Context) {
		config := tool.Config{IP: adminIP, Session: &emptySession{}}
		api_err := route.Api_edit_post(
			config,
			c.Param("doc_name"),
			c.PostForm("content"),
			c.PostForm("send"),
			c.PostForm("copyright_agreement"),
			c.PostForm("ver"),
		)
		c.Header("Content-Type", "application/json")
		c.JSON(http.StatusOK, api_err.To_response())
	})
	r.POST("/setting/backlink_reset", func(c *gin.Context) {
		config := tool.Config{IP: adminIP, Session: &emptySession{}}
		load := c.PostForm("backlink_reset_load")
		if load == "" {
			load = "normal"
		}
		api, api_err := route.Api_setting_backlink_reset_post_internal(config, load)
		c.Header("Content-Type", "application/json")
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, api)
	})
	return httptest.NewServer(r)
}

func Post_edit(client *http.Client, base, docName string, content, send, agree, ver string) (map[string]any, error) {
	body := fmt.Sprintf("content=%s&send=%s&copyright_agreement=%s&ver=%s", content, send, agree, ver)
	resp, err := client.Post(base+"/w/"+docName+"/edit", "application/x-www-form-urlencoded", strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out := make(map[string]any)
	if err := stdjson.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func Post_rebuild(client *http.Client, base string, load string) (map[string]any, error) {
	resp, err := http.Post(base+"/setting/backlink_reset", "application/x-www-form-urlencoded",
		strings.NewReader("backlink_reset_load="+load))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out := make(map[string]any)
	_ = stdjson.NewDecoder(resp.Body).Decode(&out)
	return out, nil
}

func Count_backlinks_filtered(db *sql.DB, link, title, typ string) int {
	var n int
	q := "select count(*) from back where link = ? and title = ?"
	args := []any{link, title}
	if typ != "" {
		q += " and type = ?"
		args = append(args, typ)
	}
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		return -1
	}
	return n
}

func Backlink_total(db *sql.DB, link string) int {
	var n int
	if err := db.QueryRow("select count(*) from back where link = ?", link).Scan(&n); err != nil {
		return -1
	}
	return n
}

func Test_http_edit_different_docs_concurrent(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}
	exec("insert into data (title, data) values ('DocA','alpha initial')")
	exec("insert into data (title, data) values ('DocB','beta initial')")

	server := New_edit_server(t, "admin_ip")
	defer server.Close()
	client := &http.Client{}

	var wg sync.WaitGroup
	var panicCount int64
	var aOut, bOut map[string]any
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				atomic.AddInt64(&panicCount, 1)
			}
		}()
		out, err := Post_edit(client, server.URL, "DocA", "[[https://alpha.example.com/a2|a2]]", "ok", "yes", "")
		if err != nil {
			panic(fmt.Sprintf("edit request failed: %v", err))
		}
		aOut = out
	}()
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				atomic.AddInt64(&panicCount, 1)
			}
		}()
		out, err := Post_edit(client, server.URL, "DocB", "[[https://beta.example.com/b2|b2]]", "ok", "yes", "")
		if err != nil {
			panic(fmt.Sprintf("edit request failed: %v", err))
		}
		bOut = out
	}()
	wg.Wait()
	t.Logf("A: %q  B: %q", aOut["response"], bOut["response"])
	if panicCount != 0 {
		t.Fatalf("panic under concurrency: %d", panicCount)
	}
	if aOut["response"] != "ok" || bOut["response"] != "ok" {
		t.Fatalf("edits not ok: A=%q B=%q Afull=%v Bfull=%v", aOut["response"], bOut["response"], aOut, bOut)
	}

	if n := Count_backlinks_filtered(db, "DocA", "alpha.example.com", "external"); n != 1 {
		t.Errorf("DocA external backlink alpha.example.com count=%d, want 1", n)
	}
	if n := Count_backlinks_filtered(db, "DocA", "beta.example.com", "external"); n != 0 {
		t.Errorf("DocA cross-contamination beta.example.com count=%d, want 0", n)
	}
	if n := Count_backlinks_filtered(db, "DocB", "beta.example.com", "external"); n != 1 {
		t.Errorf("DocB external backlink beta.example.com count=%d, want 1", n)
	}
	if n := Count_backlinks_filtered(db, "DocB", "alpha.example.com", "external"); n != 0 {
		t.Errorf("DocB cross-contamination alpha.example.com count=%d, want 0", n)
	}
}

func Test_http_edit_same_doc_conflict(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}
	exec("insert into data (title, data) values ('TestDoc','TestDoc v0 [[https://zeta.example.com/v0|v0]]')")

	server := New_edit_server(t, "admin_ip")
	defer server.Close()
	client := &http.Client{}

	out, err := Post_edit(client, server.URL, "TestDoc", "TestDoc v1 [[https://zeta.example.com/v1|v1]]", "ok", "yes", "")
	if err != nil {
		t.Fatalf("first edit request failed: %v", err)
	}
	if out["response"] != "ok" {
		t.Fatalf("first edit not ok: %v", out)
	}
	var rev string
	if err := db.QueryRow("select id from history where title = 'TestDoc' order by id desc limit 1").Scan(&rev); err != nil || rev == "" {
		t.Fatalf("no revision after first edit: %v", err)
	}
	t.Logf("revision after v1 = %q", rev)

	out, err = Post_edit(client, server.URL, "TestDoc", "TestDoc v2 [[https://zeta.example.com/v2|v2]]", "ok", "yes", rev)
	if err != nil {
		t.Fatalf("v2 edit request failed: %v", err)
	}
	if out["response"] != "ok" {
		t.Fatalf("v2 edit (matching revision) not ok: %v", out)
	}
	var rev2 string
	if err := db.QueryRow("select id from history where title = 'TestDoc' order by id desc limit 1").Scan(&rev2); err != nil {
		t.Fatalf("read rev2: %v", err)
	}
	if rev2 == rev {
		t.Errorf("revision did not advance after v2: rev=%q rev2=%q", rev, rev2)
	}

	out, err = Post_edit(client, server.URL, "TestDoc", "TestDoc v3 CORRUPT [[https://zeta.example.com/v3|v3]]", "ok", "yes", rev)
	if err != nil {
		t.Fatalf("stale edit request failed: %v", err)
	}
	if out["response"] != "error" {
		t.Fatalf("stale edit not rejected: %v", out)
	}
	if d, ok := out["data"].(string); ok && d != "edit conflict" {
		t.Errorf("stale edit data=%q, want 'edit conflict'", d)
	}

	var data string
	if err := db.QueryRow("select data from data where title = 'TestDoc'").Scan(&data); err != nil || !strings.HasPrefix(data, "TestDoc v2") {
		t.Errorf("content after rejected stale edit: %q (want v2)", data)
	}

	if n := Count_backlinks_filtered(db, "TestDoc", "zeta.example.com", "external"); n != 1 {
		t.Errorf("TestDoc external backlink count=%d, want 1", n)
	}
}

func Test_http_edit_same_doc_concurrent(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}
	exec("insert into data (title, data) values ('RaceDoc','RaceDoc v0')")

	server := New_edit_server(t, "admin_ip")
	defer server.Close()
	client := &http.Client{}

	n := 12
	contents := make([]string, n)
	for i := 0; i < n; i++ {

		contents[i] = fmt.Sprintf("RaceDoc v%d [[https://host%03d.example.com/doc|v%d]]", i, i, i)
	}
	var wg sync.WaitGroup
	var okCount, panicCount int64
	start := time.Now()
	for i := 0; i < n; i++ {
		wg.Add(1)
		i := i
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					atomic.AddInt64(&panicCount, 1)
				}
			}()
			out, err := Post_edit(client, server.URL, "RaceDoc", contents[i], "ok", "yes", "")
			if err != nil {
				panic(fmt.Sprintf("edit request failed: %v", err))
			}
			if out["response"] == "ok" {
				atomic.AddInt64(&okCount, 1)
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)
	t.Logf("same-doc concurrent: n=%d ok=%d panic=%d elapsed=%s", n, okCount, panicCount, elapsed)
	if panicCount != 0 {
		t.Fatalf("panic under same-doc concurrency: %d", panicCount)
	}
	if okCount == 0 {
		t.Fatalf("no edit succeeded: n=%d ok=0", n)
	}

	var data string
	if err := db.QueryRow("select data from data where title = 'RaceDoc'").Scan(&data); err != nil {
		t.Fatalf("read final content: %v", err)
	}
	win := -1
	for i, c := range contents {
		if data == c {
			win = i
		}
	}
	if win < 0 {
		t.Fatalf("final content %q is not one of the submitted contents (possible corruption)", data)
	}
	wantHost := fmt.Sprintf("host%03d.example.com", win)
	if n := Count_backlinks_filtered(db, "RaceDoc", wantHost, "external"); n != 1 {
		t.Errorf("RaceDoc backlink must match the winning content (win=%d) but host %q count=%d", win, wantHost, n)
	}
	for i := range contents {
		if i == win {
			continue
		}
		other := fmt.Sprintf("host%03d.example.com", i)
		if n := Count_backlinks_filtered(db, "RaceDoc", other, "external"); n != 0 {
			t.Errorf("stale RaceDoc backlink to non-winning host %q (win=%d): count=%d", other, win, n)
		}
	}
}

func Test_http_edit_during_rebuild(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}

	exec("insert into data (title, data) values ('RaceTarget','[[https://alpha.example.com/1|one]]')")

	exec("insert into data (title, data) values ('zSentinel','[[https://sentry.example.com/doc|sentry]]')")
	exec("insert into back (link, title, type, data) values ('zSentinel','sentry.example.com','external','')")

	for i := 0; i < 30; i++ {
		exec(fmt.Sprintf("insert into data (title, data) values ('Pad%03d','pad content %d')", i, i))
	}

	server := New_edit_server(t, "admin_ip")
	defer server.Close()
	client := &http.Client{}

	var wg sync.WaitGroup
	var panicCount int64
	var rebuildOut map[string]any
	var rebuildErr error
	wg.Add(2)

	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				atomic.AddInt64(&panicCount, 1)
			}
		}()
		out, err := Post_rebuild(client, server.URL, "slow")
		rebuildOut = out
		rebuildErr = err
	}()

	for i := 0; i < 300; i++ {
		if Backlink_total(db, "zSentinel") == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				atomic.AddInt64(&panicCount, 1)
			}
		}()
		out, err := Post_edit(client, server.URL, "RaceTarget", "[[https://gamma.example.com/2|two]]", "ok", "yes", "")

		if err != nil {
			panic(fmt.Sprintf("edit request failed: %v", err))
		}
		_ = out
	}()
	wg.Wait()
	if panicCount != 0 {
		t.Fatalf("panic under rebuild-vs-edit: %d", panicCount)
	}
	if rebuildErr != nil {
		t.Fatalf("rebuild request failed: %v", rebuildErr)
	}
	if rebuildOut == nil {
		t.Fatalf("no rebuild response")
	}
	t.Logf("rebuild response=%q error_count=%v", rebuildOut["response"], rebuildOut["error_count"])

	if n := Count_backlinks_filtered(db, "RaceTarget", "gamma.example.com", "external"); n != 1 {
		t.Errorf("RaceTarget external backlink gamma.example.com count=%d, want 1 (stale index? alpha survived?)", n)
	}
	if n := Count_backlinks_filtered(db, "RaceTarget", "alpha.example.com", "external"); n != 0 {
		t.Errorf("RaceTarget stale external backlink alpha.example.com count=%d, want 0", n)
	}

	if n := Backlink_total(db, "RaceTarget"); n != 1 {
		t.Errorf("RaceTarget total backlinks=%d, want 1 (no duplicates)", n)
	}
}

func Test_http_rebuild_concurrent_reject(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	server := New_edit_server(t, "admin_ip")
	defer server.Close()
	client := &http.Client{}

	var wg sync.WaitGroup
	var panicCount int64
	var out1, out2 map[string]any
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				atomic.AddInt64(&panicCount, 1)
			}
		}()
		out1, _ = Post_rebuild(client, server.URL, "fast")
	}()
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				atomic.AddInt64(&panicCount, 1)
			}
		}()
		out2, _ = Post_rebuild(client, server.URL, "fast")
	}()
	wg.Wait()
	t.Logf("rebuild1=%q rebuild2=%q", out1["response"], out2["response"])
	if panicCount != 0 {
		t.Fatalf("panic under concurrent rebuild: %d", panicCount)
	}
	for _, out := range []map[string]any{out1, out2} {
		if out == nil || out["response"] == "" {
			t.Fatal("a rebuild did not reach a terminal response")
		}
	}

	if n := Count_backlinks_filtered(db, "Example", "example.com", "external"); n != 1 {
		t.Errorf("Example external backlink example.com count=%d, want 1 (no duplicate)", n)
	}
}

func Test_http_write_bounded_under_lock(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}
	exec("insert into data (title, data) values ('LockedDoc','[[https://locked.example.com/doc|locked]]')")

	server := New_edit_server(t, "admin_ip")
	defer server.Close()
	client := &http.Client{}

	var wg sync.WaitGroup
	var panicCount int64
	var elapsed time.Duration
	wg.Add(2)

	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				atomic.AddInt64(&panicCount, 1)
			}
		}()
		tx, err := db.Begin()
		if err != nil {
			return
		}
		defer tx.Rollback()
		_, _ = tx.Exec(`update data set data = data || 'lock' where title = 'LockedDoc'`)
		time.Sleep(3 * time.Second)
	}()

	var editErr error
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				atomic.AddInt64(&panicCount, 1)
			}
		}()
		start := time.Now()
		resp, err := http.Post(server.URL+"/w/LockedDoc/edit", "application/x-www-form-urlencoded",
			strings.NewReader("content=LockedDoc locked [[https://locked.example.com/doc|locked]]&send=ok&copyright_agreement=yes&ver="))
		if err != nil {
			editErr = err
			return
		}
		defer resp.Body.Close()
		elapsed = time.Since(start)
	}()
	wg.Wait()
	if editErr != nil {
		t.Fatalf("edit request under lock failed: %v", editErr)
	}
	t.Logf("edit under lock: panic=%d elapsed=%s", panicCount, elapsed)
	if panicCount != 0 {
		t.Fatalf("edit under lock panicked: %d", panicCount)
	}

	if elapsed > 15*time.Second {
		t.Errorf("edit under lock hung: elapsed=%s (want bounded)", elapsed)
	}
	_ = client
}
