package tool

import (
	"fmt"
	"strings"
	"sync"
)

var base_path_mutex sync.RWMutex
var base_path_value = ""

func Normalize_base_path(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") || strings.Contains(value, "//") {
		return "", fmt.Errorf("invalid base path: %q", value)
	}
	trimmed := strings.TrimRight(value, "/")
	if trimmed == "" {
		return "", nil
	}
	for _, character := range trimmed {
		if (character >= 'a' && character <= 'z') ||
			(character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') ||
			character == '/' || character == '-' || character == '_' || character == '.' || character == '~' {
			continue
		}
		return "", fmt.Errorf("invalid base path: %q", value)
	}
	for _, segment := range strings.Split(strings.TrimPrefix(trimmed, "/"), "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", fmt.Errorf("invalid base path: %q", value)
		}
	}
	return trimmed, nil
}

func Set_base_path(value string) error {
	normalized, err := Normalize_base_path(value)
	if err != nil {
		return err
	}
	base_path_mutex.Lock()
	base_path_value = normalized
	base_path_mutex.Unlock()
	return nil
}

func Get_base_path() string {
	base_path_mutex.RLock()
	defer base_path_mutex.RUnlock()
	return base_path_value
}

func Url_with_base_path(target string) string {
	base_path := Get_base_path()
	if base_path == "" || target == "" {
		return target
	}
	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		return target
	}
	if target == base_path || strings.HasPrefix(target, base_path+"/") || strings.HasPrefix(target, base_path+"?") || strings.HasPrefix(target, base_path+"#") {
		return target
	}
	if target == "/" {
		return base_path + "/"
	}
	return base_path + target
}

func Base_cookie_path() string {
	base_path := Get_base_path()
	if base_path == "" {
		return "/"
	}
	return base_path
}
