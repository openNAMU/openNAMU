package shared

import (
	"fmt"
	"regexp"
	"strings"

	"opennamu/route/tool"
)

var namumark_parameter_regex = regexp.MustCompile(`@([ㄱ-ㅣ가-힣a-zA-Z0-9_]+)(?:=([^@\n]+))?@`)
var namumark_color_regex = regexp.MustCompile(`^(?:#?[0-9a-fA-F]{3,8}|[\p{L}][\p{L}\p{N}_-]*)$`)
var namumark_hex_color_regex = regexp.MustCompile(`^[0-9a-fA-F]{3,8}$`)

const namumark_parameter_expansion_floor = 256 * 1024
const namumark_parameter_expansion_ratio = 4
const namumark_parameter_expansion_ceiling = 16 * 1024 * 1024

func Namumark_render_parameter_value(value any) string {
	if value == nil {
		return ""
	}
	if value_string, ok := value.(string); ok {
		return value_string
	}
	return fmt.Sprint(value)
}

func Namumark_render_parameter_data(data string, parameter map[string]any) string {

	real_parameters := map[string]any{}
	for key, value := range parameter {
		if strings.HasPrefix(key, "__opennamu_") {
			continue
		}
		real_parameters[key] = value
	}
	if len(real_parameters) == 0 {
		return data
	}
	max_added := len(data)*namumark_parameter_expansion_ratio + namumark_parameter_expansion_floor
	if max_added > namumark_parameter_expansion_ceiling {
		max_added = namumark_parameter_expansion_ceiling
	}
	remaining_added := max_added
	return namumark_parameter_regex.ReplaceAllStringFunc(data, func(value string) string {
		match := namumark_parameter_regex.FindStringSubmatch(value)
		parameter_value, ok := real_parameters[match[1]]
		if !ok {
			return match[2]
		}
		replacement := Namumark_render_parameter_value(parameter_value)
		if len(replacement) > len(value) {
			added := len(replacement) - len(value)
			if added > remaining_added {
				return value
			}
			remaining_added -= added
		}
		return replacement
	})
}

func Namumark_split_macro_args(data string) []string {
	data = strings.ReplaceAll(data, ",,", "\x00")
	parts := strings.Split(data, ",")
	for index := range parts {
		parts[index] = strings.ReplaceAll(parts[index], "\x00", ",")
		parts[index] = strings.TrimSpace(parts[index])
	}
	return parts
}

func Namumark_middle_style(value string) string {
	value = strings.TrimSpace(value)
	value = tool.HTML_unescape(value)
	lower_value := strings.ToLower(value)

	if Namumark_style_value_unsafe(lower_value, false) || strings.Contains(lower_value, "url(") ||
		strings.Contains(lower_value, "position") || strings.ContainsAny(value, "<>") {
		return ""
	}
	value = strings.NewReplacer("\"", "", "'", "", "\\", "").Replace(value)
	return value
}

func Namumark_dark_mode_value(values []string, darkmode string) string {
	if len(values) == 0 {
		return ""
	}
	if darkmode == "1" && len(values) > 1 {
		return values[1]
	}
	return values[0]
}

func Namumark_middle_color_parts(name string, body string) ([]string, bool, string, bool) {
	if !strings.HasPrefix(name, "#") && !strings.HasPrefix(name, "@") {
		return nil, false, body, false
	}
	background := strings.HasPrefix(name, "@")
	color_data := strings.TrimPrefix(strings.TrimPrefix(name, "@"), "#")
	color_parts := strings.Split(color_data, ",")
	for index := range color_parts {
		color_parts[index] = strings.TrimPrefix(color_parts[index], "@")
	}
	if len(color_parts) == 0 || color_parts[0] == "" {
		return nil, background, body, false
	}
	for index, color := range color_parts {
		if !namumark_color_regex.MatchString(color) {
			return nil, background, body, false
		}
		if namumark_hex_color_regex.MatchString(color) {
			color_parts[index] = "#" + color
		}
	}
	body = strings.TrimLeft(body, " \t\n")
	if body == "" {
		body = name
	}
	return color_parts, background, body, true
}

var Namumark_language_regex = regexp.MustCompile(`^[a-zA-Z0-9_+.-]+$`)

const (
	Macromark_literal_newline   = "<opennamu_literal_newline_9f3c>"
	Macromark_literal_backslash = "<opennamu_literal_backslash_1c7d>"
)

func Namumark_split_include_args(data string) []string {
	const comma_marker = "\x01"
	data = strings.ReplaceAll(data, `\,`, comma_marker)
	parts := Namumark_split_macro_args(data)
	for index := range parts {
		parts[index] = strings.ReplaceAll(parts[index], comma_marker, ",")
	}
	return parts
}
