package test

import (
	"encoding/json"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Test_Api_user_rankup_result_shape locks the JSON shape of the rankup
// condition API: group keys are fixed (trust_a..trust_d) and only configured
// groups/conditions appear, preserving zero values.
func Test_Api_user_rankup_result_shape(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	for _, seed := range [][2]string{
		{"trust_a", "edit 50"},
		{"trust_c", "edit 50\ntime 30"},
		{"trust_d", "time 0"},
	} {
		if _, err := db.Exec(
			"insert into other (name, data, coverage) values ('rankup_condition', ?, ?)",
			seed[1],
			seed[0],
		); err != nil {
			t.Fatalf("seed rankup condition %s: %v", seed[0], err)
		}
	}

	result := route.Api_user_rankup(tool.Config{IP: "admin_ip", Session: &emptySession{}}, "")
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal rankup result: %v", err)
	}

	want := `{"response":"ok","trust_a":{"edit":50},"trust_c":{"edit":50,"time":30},"trust_d":{"time":0}}`
	if string(encoded) != want {
		t.Fatalf("rankup JSON = %s, want %s", encoded, want)
	}

	// Every group the write path accepts must have a result slot.
	for _, group := range tool.Rankup_group_list() {
		if route.Rankup_result_slot(&result, group) == nil {
			t.Fatalf("rankup group %q has no result slot", group)
		}
	}
}

// Test_Api_user_rankup_result_requires_login locks the unauthenticated shape.
func Test_Api_user_rankup_result_requires_login(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	result := route.Api_user_rankup(tool.Config{IP: "1.2.3.4", Session: &emptySession{}}, "")
	if result.Response != tool.Api_status_require_auth || result.Language == nil {
		t.Fatalf("rankup auth result = %+v, want require auth with language", result)
	}
	if result.Trust_a != nil || result.Trust_b != nil || result.Trust_c != nil || result.Trust_d != nil {
		t.Fatalf("auth result leaked group data: %+v", result)
	}
}
