package test

import (
	"testing"

	"opennamu/route/tool"
)

func Test_Get_api_result_string(t *testing.T) {
	result := map[string]any{
		"response": "ok",
		"data":     "value",
		"number":   7,
	}

	if value, ok := tool.Get_api_result_string(result, "data"); !ok || value != "value" {
		t.Fatalf("string value = %q ok=%v", value, ok)
	}
	if value, ok := tool.Get_api_result_string(result, "number"); ok || value != "" {
		t.Fatalf("wrong type must fail: %q ok=%v", value, ok)
	}
	if value, ok := tool.Get_api_result_string(result, "missing"); ok || value != "" {
		t.Fatalf("missing key must fail: %q ok=%v", value, ok)
	}
	if value, ok := tool.Get_api_result_string(nil, "data"); ok || value != "" {
		t.Fatalf("nil map must fail: %q ok=%v", value, ok)
	}
	if response, ok := tool.Get_api_result_response(result); !ok || response != "ok" {
		t.Fatalf("response = %q ok=%v", response, ok)
	}
}

func Test_Get_api_result_int(t *testing.T) {
	result := map[string]any{"count": 7, "data": "7"}

	if value, ok := tool.Get_api_result_int(result, "count"); !ok || value != 7 {
		t.Fatalf("int value = %d ok=%v", value, ok)
	}
	if value, ok := tool.Get_api_result_int(result, "data"); ok || value != 0 {
		t.Fatalf("string value must fail as int: %d ok=%v", value, ok)
	}
	if _, ok := tool.Get_api_result_int(nil, "count"); ok {
		t.Fatal("nil map must fail")
	}
}

func Test_Get_api_result_bool(t *testing.T) {
	result := map[string]any{"has_next": true, "data": "true"}

	if value, ok := tool.Get_api_result_bool(result, "has_next"); !ok || !value {
		t.Fatalf("bool value = %v ok=%v", value, ok)
	}
	if value, ok := tool.Get_api_result_bool(result, "data"); ok || value {
		t.Fatalf("string value must fail as bool: %v ok=%v", value, ok)
	}
}

func Test_Get_api_result_string_map(t *testing.T) {
	inner := map[string]any{"key": "value"}
	result := map[string]any{"data": inner, "other": "value"}

	if value, ok := tool.Get_api_result_string_map(result, "data"); !ok || value["key"] != "value" {
		t.Fatalf("map value = %v ok=%v", value, ok)
	}
	if value, ok := tool.Get_api_result_string_map(result, "other"); ok || value != nil {
		t.Fatalf("string value must fail as map: %v ok=%v", value, ok)
	}
}

func Test_Get_api_result_rows(t *testing.T) {
	rows := []map[string]string{{"name": "row"}}
	result := map[string]any{"rows": rows, "data": "value"}

	if value, ok := tool.Get_api_result_rows(result, "rows"); !ok || len(value) != 1 || value[0]["name"] != "row" {
		t.Fatalf("rows value = %v ok=%v", value, ok)
	}
	if value, ok := tool.Get_api_result_rows(result, "data"); ok || value != nil {
		t.Fatalf("string value must fail as rows: %v ok=%v", value, ok)
	}
	if _, ok := tool.Get_api_result_rows(nil, "rows"); ok {
		t.Fatal("nil map must fail")
	}
}

func Test_Get_api_result_string_string_map(t *testing.T) {
	inner := map[string]string{"watched": "true"}
	result := map[string]any{"data": inner, "other": map[string]any{"watched": "true"}}

	if value, ok := tool.Get_api_result_string_string_map(result, "data"); !ok || value["watched"] != "true" {
		t.Fatalf("string map value = %v ok=%v", value, ok)
	}
	if value, ok := tool.Get_api_result_string_string_map(result, "other"); ok || value != nil {
		t.Fatalf("any map must fail as string map: %v ok=%v", value, ok)
	}
	if _, ok := tool.Get_api_result_string_string_map(nil, "data"); ok {
		t.Fatal("nil map must fail")
	}
}
