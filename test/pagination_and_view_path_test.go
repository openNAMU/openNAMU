package test

import (
	"errors"
	"io/fs"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Test_bbs_pagination_huge_page does not panic for overflowing page numbers.
func Test_bbs_pagination_huge_page(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Seed_bbs_identifier_board(t, db, "40", "Paging", "comment", 0)
	Seed_bbs_identifier_post(t, db, "40", "1", "other_ip")

	config := Identifier_config("admin_ip")
	// 어떤 페이지 값이 와도 패닉 없이 응답해야 한다(음수/0/오버플로 → 1페이지).
	for _, page := range []string{"999999999999999999999", "-1", "0", "abc"} {
		_ = route.Api_bbs_search(config, "identifier", "40", page)
		_ = route.Api_bbs_search(config, "identifier", "40", "1")
	}
}

// Test_view_file_long_path treats impossible paths as missing instead of 500.
func Test_view_file_long_path(t *testing.T) {
	long_name := ""
	for index := 0; index < 300; index++ {
		long_name += "a"
	}
	if _, err := tool.Read_view_file(long_name); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("long view path error = %v, want ErrNotExist", err)
	}
	if _, err := tool.Read_view_file("ringo/css/main.css"); err != nil {
		t.Fatalf("real view file failed: %v", err)
	}
}
