package test

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Setup_api_w_down_db(t *testing.T) *sql.DB {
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
			t.Fatalf("seed %q: %v", q, err)
		}
	}

	exec("insert into alist (name, acl) values ('owner','owner')")
	exec("insert into alist (name, acl) values ('regular','view')")
	exec("insert into user_set (name, id, data) values ('acl','admin_ip','owner')")
	exec("insert into user_set (name, id, data) values ('acl','regular_ip','regular')")

	docs := []string{
		"Test",
		"Test/Child",
		"Test/Child/Deep",
		"Testing/Child",
		"Te_st",
		"Te_st/RealChild",
		"TeXst/FakeChild",
		"Te%st",
		"Te%st/RealChild",
		"TeAst/FakeChild",
		"Empty",
		"AclTest",
		"AclTest/PublicChild",
		"AclTest/RestrictedChild",
		"NoParent/Child",
	}
	for _, d := range docs {
		exec("insert into data (title, data) values (?, '')", d)
	}

	exec("insert into acl (title, data, type) values ('AclTest/RestrictedChild','owner','view')")

	return db
}

func Test_api_w_down(t *testing.T) {
	db := Setup_api_w_down_db(t)
	defer tool.DB_close(db)

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	regular := tool.Config{IP: "regular_ip", Session: &emptySession{}}
	anon := tool.Config{IP: "anon_ip", Session: &emptySession{}}

	setEq := func(name string, got route.Api_w_down_result, want []string) {
		if got.Response != tool.Api_status_ok {
			t.Fatalf("%s: response = %v, want ok", name, got.Response)
		}
		if !reflect.DeepEqual(got.Data, want) {
			t.Errorf("%s: data = %v, want %v", name, got.Data, want)
		}
	}

	setEq("descendants", route.Api_w_down(admin, "Test"), []string{
		"Test/Child",
		"Test/Child/Deep",
	})

	setEq("no parent", route.Api_w_down(admin, "NoParent"), []string{
		"NoParent/Child",
	})

	setEq("nested", route.Api_w_down(admin, "Test/Child"), []string{
		"Test/Child/Deep",
	})

	setEq("escape underscore", route.Api_w_down(admin, "Te_st"), []string{
		"Te_st/RealChild",
	})
	setEq("escape percent", route.Api_w_down(admin, "Te%st"), []string{
		"Te%st/RealChild",
	})

	setEq("no children", route.Api_w_down(admin, "Empty"), []string{})

	setEq("admin restricted", route.Api_w_down(admin, "AclTest"), []string{
		"AclTest/PublicChild",
		"AclTest/RestrictedChild",
	})

	setEq("regular restricted", route.Api_w_down(regular, "AclTest"), []string{
		"AclTest/PublicChild",
	})

	out := route.Api_w_down(anon, "Test")
	if out.Response != tool.Api_status_require_auth {
		t.Fatalf("anonymous: response = %v, want require auth", out.Response)
	}
	if len(out.Data) != 0 {
		t.Fatalf("anonymous: data should be empty, got %v", out.Data)
	}
}
