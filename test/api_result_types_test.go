package test

import (
	"encoding/json"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// 기존 map 응답과 JSON 형태(키/값)가 같은지 확인한다. 키 순서는 의미가 없으므로
// map으로 다시 읽어 비교한다.
func assert_json_equal(t *testing.T, got any, want string) {
	t.Helper()

	got_bytes, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	got_map := map[string]any{}
	want_map := map[string]any{}
	if err := json.Unmarshal(got_bytes, &got_map); err != nil {
		t.Fatalf("unmarshal got: %v", err)
	}
	if err := json.Unmarshal([]byte(want), &want_map); err != nil {
		t.Fatalf("unmarshal want: %v", err)
	}

	if len(got_map) != len(want_map) {
		t.Fatalf("json = %s, want %s", got_bytes, want)
	}
	for key, want_value := range want_map {
		got_value, ok := got_map[key]
		if !ok || got_value != want_value {
			t.Fatalf("json = %s, want %s", got_bytes, want)
		}
	}
}

func Test_Api_file_result_json_shape(t *testing.T) {
	assert_json_equal(t,
		route.Api_file_upload_result{Response: tool.Api_status_ok, Doc_name: "file:Photo.png"},
		`{"response":"ok","data":"file:Photo.png"}`)

	assert_json_equal(t,
		route.Api_file_delete_result{Response: tool.Api_status_ok},
		`{"response":"ok"}`)

	assert_json_equal(t,
		route.Api_file_rename_result{Response: tool.Api_status_ok, Doc_name: "file:New.png"},
		`{"response":"ok","data":"file:New.png"}`)
}

func Test_Api_error_response_json_shape(t *testing.T) {
	assert_json_equal(t,
		tool.Api_error_require_auth("").To_response(),
		`{"response":"require auth"}`)

	assert_json_equal(t,
		tool.Api_error_general("invalid data").To_response(),
		`{"response":"error","data":"invalid data"}`)

	assert_json_equal(t,
		tool.Api_error_not_exist("").To_response(),
		`{"response":"not exist"}`)
}

func Test_Api_image_exist_json_shape(t *testing.T) {
	assert_json_equal(t, route.Api_image_exist_result{Exist: "1"}, `{"exist":"1"}`)
	assert_json_equal(t, route.Api_image_exist_result{}, `{}`)

	if !(route.Api_image_exist_result{Exist: "1"}).Exists() {
		t.Fatal("exist=1 must report true")
	}
	if (route.Api_image_exist_result{}).Exists() {
		t.Fatal("empty result must report false")
	}
}
