package tool

func Get_api_result_response(result map[string]any) (string, bool) {
	return Get_api_result_string(result, "response")
}

func Get_api_result_string(result map[string]any, key string) (string, bool) {
	if result == nil {
		return "", false
	}

	value, ok := result[key].(string)
	return value, ok
}

func Get_api_result_int(result map[string]any, key string) (int, bool) {
	if result == nil {
		return 0, false
	}

	value, ok := result[key].(int)
	return value, ok
}

func Get_api_result_bool(result map[string]any, key string) (bool, bool) {
	if result == nil {
		return false, false
	}

	value, ok := result[key].(bool)
	return value, ok
}

func Get_api_result_string_map(result map[string]any, key string) (map[string]any, bool) {
	if result == nil {
		return nil, false
	}

	value, ok := result[key].(map[string]any)
	return value, ok
}

func Get_api_result_rows(result map[string]any, key string) ([]map[string]string, bool) {
	if result == nil {
		return nil, false
	}

	value, ok := result[key].([]map[string]string)
	return value, ok
}

func Get_api_result_string_string_map(result map[string]any, key string) (map[string]string, bool) {
	if result == nil {
		return nil, false
	}

	value, ok := result[key].(map[string]string)
	return value, ok
}
