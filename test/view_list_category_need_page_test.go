package test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Setup_need_category_db(t *testing.T, n int) *sql.DB {
	t.Helper()
	db_dir := filepath.Join(t.TempDir(), "db")
	os.MkdirAll(db_dir, 0755)
	os.Setenv("NAMU_DB", db_dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")
	tool.DB_init()
	db := tool.DB_connect()

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %v: %v", q, err)
		}
	}

	exec("insert into alist (name, acl) values ('owner','owner')")
	exec("insert into alist (name, acl) values ('admin','admin')")
	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")

	for r := 1; r <= n; r++ {
		count := n - r + 1
		for l := 1; l <= count; l++ {
			exec(`insert into back (title, link, type, data) values (?, ?, 'cat', '')`,
				fmt.Sprintf("category:cat-%d", r), fmt.Sprintf("c%d_l%d", r, l))
		}
	}
	return db
}

func Render_need_category(t *testing.T, n int, page int) string {
	t.Helper()
	db := Setup_need_category_db(t, n)
	defer tool.DB_close(db)
	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	return route.View_list_category_need_page(config, strconv.Itoa(page))
}

func Category_link_count(s string) int {
	return strings.Count(s, `href="/w/category`)
}

func Has_page_link(s string, page int) bool {
	return strings.Contains(s, fmt.Sprintf(`href="/list/category/need/%d"`, page))
}

func Test_view_list_category_need_page(t *testing.T) {
	cases := []struct {
		name     string
		page     int
		n        int
		wantCnt  int
		wantNext bool
		wantPrev bool
	}{
		{"no cats: no next/prev", 1, 0, 0, false, false},
		{"49 cats: no next page", 1, 49, 49, false, false},
		{"50 cats: no next page (exact multiple, previously buggy)", 1, 50, 50, false, false},
		{"51 cats: page 2 exists", 1, 51, 50, true, false},
		{"100 cats page1: 50 shown, page 2 exists", 1, 100, 50, true, false},
		{"100 cats page2: 50 shown, no page 3, prev exists", 2, 100, 50, false, true},
		{"101 cats page1: 50 shown, page 2 exists", 1, 101, 50, true, false},
		{"101 cats page3: 1 shown, prev exists", 3, 101, 1, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := Render_need_category(t, c.n, c.page)
			if got := Category_link_count(out); got != c.wantCnt {
				t.Fatalf("want %d cats on page %d, got %d", c.wantCnt, c.page, got)
			}
			if Has_page_link(out, c.page+1) != c.wantNext {
				t.Fatalf("want next page %d, got %v (have=%v)", c.page+1, c.wantNext, Has_page_link(out, c.page+1))
			}
			if Has_page_link(out, c.page-1) != c.wantPrev {
				t.Fatalf("want prev page %d, got %v (have=%v)", c.page-1, c.wantPrev, Has_page_link(out, c.page-1))
			}
		})
	}

	p1 := Render_need_category(t, 51, 1)
	p2 := Render_need_category(t, 51, 2)
	if !strings.Contains(p1, `href="/w/category:cat-1">`) {
		t.Fatalf("page1 missing cat-1 link")
	}
	if !strings.Contains(p1, `href="/w/category:cat-50">`) {
		t.Fatalf("page1 missing cat-50 link")
	}
	if strings.Contains(p1, `href="/w/category:cat-51">`) {
		t.Fatalf("page1 must not include cat-51")
	}

	if strings.Index(p1, "cat-1") > strings.Index(p1, "cat-50") {
		t.Fatalf("cat-1 (count 51) should come before cat-50 (count 2)")
	}

	if !strings.Contains(p1, ": 51") {
		t.Fatalf("page1 should show cat-1 link count 51")
	}
	if !strings.Contains(p1, ": 2") {
		t.Fatalf("page1 should show cat-50 link count 2")
	}

	if !strings.Contains(p2, `href="/w/category:cat-51">`) {
		t.Fatalf("page2 of 51 should show cat-51")
	}
	if !strings.Contains(p2, ": 1") {
		t.Fatalf("page2 of 51 should show cat-51 link count 1")
	}
}
