package test

import (
	"net/url"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_api_func_auth_requires_manager_for_other_target(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	anonymous := tool.Config{IP: "203.0.113.10", Session: &emptySession{}}
	owner := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	regular := tool.Config{IP: "regular_ip", Session: &emptySession{}}

	result := route.Api_func_auth(anonymous, "admin_ip")
	if result.Response != tool.Api_status_require_auth || result.Name != "" || len(result.Info) != 0 {
		t.Fatalf("anonymous auth lookup leaked target info: %+v", result)
	}

	result = route.Api_func_auth(regular, "admin_ip")
	if result.Response != tool.Api_status_require_auth || len(result.Info) != 0 {
		t.Fatalf("regular user auth lookup leaked target info: %+v", result)
	}

	result = route.Api_func_auth(anonymous, "")
	if result.Response != tool.Api_status_ok {
		t.Fatalf("self auth lookup failed: %+v", result)
	}

	result = route.Api_func_auth(owner, "regular_ip")
	if result.Response != tool.Api_status_ok || result.Name == "" {
		t.Fatalf("manager auth lookup failed: %+v", result)
	}
}

func Test_auth_group_owner_permission_requires_owner(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into alist (name, acl) values ('group_manager', 'auth_group_manage')"); err != nil {
		t.Fatalf("seed auth_group_manage group: %v", err)
	}
	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', 'manager_ip', 'group_manager')"); err != nil {
		t.Fatalf("seed manager: %v", err)
	}

	manager := tool.Config{IP: "manager_ip", Session: &emptySession{}}
	owner := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	if api_err := route.Api_auth_group_post(manager, "managed_owner_group", url.Values{"owner": {"1"}}); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("non-owner granted owner permission: %v", api_err)
	}
	var count int
	if err := db.QueryRow("select count(*) from alist where name = 'managed_owner_group' and acl = 'owner'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("owner permission was persisted by non-owner: count=%d err=%v", count, err)
	}

	if api_err := route.Api_auth_group_post(owner, "owner_sub_group", url.Values{"owner": {"1"}}); api_err != nil {
		t.Fatalf("owner create owner group failed: %v", api_err)
	}
	if api_err := route.Api_auth_group_delete_post(manager, "owner_sub_group"); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("non-owner deleted owner group: %v", api_err)
	}
	if err := db.QueryRow("select count(*) from alist where name = 'owner_sub_group' and acl = 'owner'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("owner group was removed by non-owner: count=%d err=%v", count, err)
	}
	if api_err := route.Api_auth_group_delete_post(owner, "owner_sub_group"); api_err != nil {
		t.Fatalf("owner delete owner group failed: %v", api_err)
	}
	var remaining int
	if err := db.QueryRow("select count(*) from alist where name = 'owner_sub_group'").Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("owner group remained after owner delete: count=%d err=%v", remaining, err)
	}
}
