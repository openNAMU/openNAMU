package tool

import (
	"os"
	"path/filepath"
	"strings"
)

func Tls_set_path() string {
	return filepath.Join("data", "set.json")
}

func Tls_read_set_value(key string) (string, bool) {
	path := Tls_set_path()
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return "", false
	}

	tmp := map[string]string{}
	if json.Unmarshal(raw, &tmp) != nil {
		return "", false
	}

	v, ok := tmp[key]
	return strings.TrimSpace(v), ok
}

func TLS_setting(key string, default_value string) string {
	env_v := os.Getenv(strings.ToUpper("NAMU_TLS_" + strings.ToLower(key)))
	if strings.TrimSpace(env_v) == "" {
		set_v, set_ok := Tls_read_set_value(key)
		if set_ok && set_v != "" {
			return Choose(set_v, default_value)
		}
	}

	return Choose(env_v, default_value)
}

func TLS_mode() string {
	m := TLS_setting("mode", "off")
	return strings.ToLower(strings.TrimSpace(m))
}

func Is_valid_tls_mode(mode string) bool {
	switch mode {
	case "", "off", "file", "auto":
		return true
	default:
		return false
	}
}

func TLS_has_positional_override(arg string) bool {
	return arg != "--localhost" && arg != "dev"
}

func TLS_bind_addr(mode string, host string, cliArgs []string) string {
	var port string
	switch mode {
	case "off":
		port = "3000"
	case "file":
		port = "443"
	}

	for _, arg := range cliArgs {
		if TLS_has_positional_override(arg) {
			return host + ":" + arg
		}
	}

	return host + ":" + port
}

func Split_tls_domain(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))

	for _, p := range parts {
		if d := strings.TrimSpace(p); d != "" {
			out = append(out, d)
		}
	}

	return out
}

func TLS_cache_dir() string {
	return filepath.Join("data", "tls")
}
