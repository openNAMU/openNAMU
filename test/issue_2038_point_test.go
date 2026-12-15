package test

import (
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Test_issue_2038_point_grant_and_recover covers the remaining item of
// issue #2038: admins may grant points and recover them with a negative
// amount, while the stored balance never drops below zero.
func Test_issue_2038_point_grant_and_recover(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into user_set (name,id,data) values ('pw','point_user','x')"); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	regular := tool.Config{IP: "regular_ip", Session: &emptySession{}}

	check := func(amount string, want_point int) {
		t.Helper()
		result, api_err := route.Api_point_give_post(admin, "point_user", amount)
		if api_err != nil {
			t.Fatalf("amount %q: api error %+v", amount, api_err)
		}
		if result.Response != tool.Api_status_ok {
			t.Fatalf("amount %q: response = %s, want ok", amount, result.Response)
		}
		if result.Data.User_name != "point_user" {
			t.Fatalf("amount %q: user = %q", amount, result.Data.User_name)
		}
		if result.Data.Point != want_point {
			t.Fatalf("amount %q: returned point = %d, want %d", amount, result.Data.Point, want_point)
		}
		if got := tool.Get_user_point(db, "point_user"); got != want_point {
			t.Fatalf("amount %q: stored point = %d, want %d", amount, got, want_point)
		}
	}

	check("100", 100)
	check("-30", 70)
	check("-1000", 0)
	check("5", 5)

	for _, amount := range []string{"0", "abc", ""} {
		if _, api_err := route.Api_point_give_post(admin, "point_user", amount); api_err == nil || api_err.Code != "invalid data" {
			t.Fatalf("amount %q: error = %+v, want invalid data", amount, api_err)
		}
	}
	if _, api_err := route.Api_point_give_post(admin, "", "10"); api_err == nil || api_err.Code != "invalid data" {
		t.Fatalf("empty user: error = %+v, want invalid data", api_err)
	}
	if _, api_err := route.Api_point_give_post(admin, "missing_user", "10"); api_err == nil || api_err.Code != "user not found" {
		t.Fatalf("missing user: error = %+v, want user not found", api_err)
	}
	if _, api_err := route.Api_point_give_post(regular, "point_user", "10"); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("non-admin: error = %+v, want require auth", api_err)
	}
	if got := tool.Get_user_point(db, "point_user"); got != 5 {
		t.Fatalf("rejected calls changed balance: got %d, want 5", got)
	}
}
