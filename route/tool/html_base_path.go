package tool

import (
	"io"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

var base_path_url_attributes = map[string]bool{
	"action":     true,
	"background": true,
	"cite":       true,
	"formaction": true,
	"href":       true,
	"longdesc":   true,
	"manifest":   true,
	"poster":     true,
	"profile":    true,
	"src":        true,
	"xlink:href": true,
}

func Rewrite_html_base_path(data string) string {
	if data == "" || Get_base_path() == "" {
		return data
	}

	tokenizer := html.NewTokenizer(strings.NewReader(data))
	var builder strings.Builder
	builder.Grow(len(data))

	for {
		token_type := tokenizer.Next()
		if token_type == html.ErrorToken {
			if tokenizer.Err() == io.EOF {
				return builder.String()
			}
			return data
		}

		raw := tokenizer.Raw()
		if token_type == html.StartTagToken || token_type == html.SelfClosingTagToken {
			builder.Write(Rewrite_html_base_path_start_tag(raw))
			continue
		}
		builder.Write(raw)
	}
}

func Rewrite_html_base_path_start_tag(raw []byte) []byte {
	if len(raw) < 2 || raw[0] != '<' {
		return raw
	}

	index := 1
	for index < len(raw) && !is_html_space(raw[index]) && raw[index] != '>' && raw[index] != '/' {
		index++
	}
	tag_name := strings.ToLower(string(raw[1:index]))
	var output []byte
	last := 0

	for index < len(raw) {
		for index < len(raw) && (is_html_space(raw[index]) || raw[index] == '/') {
			index++
		}
		if index >= len(raw) || raw[index] == '>' {
			break
		}

		attribute_start := index
		for index < len(raw) && !is_html_space(raw[index]) && raw[index] != '=' && raw[index] != '>' {
			index++
		}
		if attribute_start == index {
			index++
			continue
		}
		attribute_name := strings.ToLower(string(raw[attribute_start:index]))
		for index < len(raw) && is_html_space(raw[index]) {
			index++
		}
		if index >= len(raw) || raw[index] != '=' {
			continue
		}
		index++
		for index < len(raw) && is_html_space(raw[index]) {
			index++
		}
		if index >= len(raw) {
			break
		}

		value_start := index
		value_end := index
		span_start := index
		span_end := index
		value := ""
		if raw[index] == '"' || raw[index] == '\'' {
			quote := raw[index]
			span_start = index
			index++
			value_start = index
			for index < len(raw) && raw[index] != quote {
				index++
			}
			if index >= len(raw) {
				break
			}
			value_end = index
			span_end = index + 1
			index = span_end
			value = HTML_unescape(string(raw[value_start:value_end]))
		} else {
			span_start = index
			for index < len(raw) && !is_html_space(raw[index]) && raw[index] != '>' {
				index++
			}
			value_end = index
			span_end = index
			value = HTML_unescape(string(raw[value_start:value_end]))
		}

		rewritten, changed := Rewrite_html_base_path_attribute_value(attribute_name, value, tag_name)
		if !changed {
			continue
		}

		replacement := []byte(`"` + HTML_escape(rewritten) + `"`)
		output = append(output, raw[last:span_start]...)
		output = append(output, replacement...)
		last = span_end
	}

	if last == 0 {
		return raw
	}
	output = append(output, raw[last:]...)
	return output
}

func Rewrite_html_base_path_attribute_value(attribute_name string, value string, tag_name string) (string, bool) {
	if attribute_name == "srcset" || attribute_name == "imagesrcset" {
		rewritten := Rewrite_html_base_path_srcset(value)
		return rewritten, rewritten != value
	}
	if attribute_name == "data" {
		if tag_name != "object" {
			return value, false
		}
	} else if !base_path_url_attributes[attribute_name] {
		return value, false
	}

	rewritten := Url_with_base_path(value)
	return rewritten, rewritten != value
}

func Rewrite_html_base_path_srcset(value string) string {
	parts := strings.Split(value, ",")
	changed := false
	for index, part := range parts {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) == 0 {
			continue
		}
		rewritten := Url_with_base_path(fields[0])
		if rewritten == fields[0] {
			continue
		}
		fields[0] = rewritten
		parts[index] = strings.Join(fields, " ")
		changed = true
	}
	if !changed {
		return value
	}
	return strings.Join(parts, ", ")
}

func is_html_space(value byte) bool {
	return value == ' ' || value == '\t' || value == '\n' || value == '\r' || value == '\f'
}

func Base_path_helper_script() string {
	base_path := Get_base_path()
	if base_path == "" {
		return ""
	}

	base_path_js := strconv.Quote(base_path)
	return `<script>window.OpenNAMUBasePath=` + base_path_js + `;window.opennamu_url=function(path){if(typeof path!=="string"||path===""||path.charAt(0)!=="/"||path.charAt(1)==="/"){return path;}var base=window.OpenNAMUBasePath;if(base===""||base==="/"||path===base||path.indexOf(base+"/")===0||path.indexOf(base+"?")===0||path.indexOf(base+"#")===0){return path;}if(path==="/"){return base+"/";}return base+path;};</script>`
}

func Inject_html_base_path_helper(data string) string {
	helper_script := Base_path_helper_script()
	if helper_script == "" || data == "" {
		return data
	}

	tokenizer := html.NewTokenizer(strings.NewReader(data))
	offset := 0
	for {
		token_type := tokenizer.Next()
		raw := tokenizer.Raw()
		if token_type == html.ErrorToken {
			return helper_script + data
		}
		tag_name, _ := tokenizer.TagName()
		if token_type == html.StartTagToken && string(tag_name) == "head" {
			insert_at := offset + len(raw)
			return data[:insert_at] + helper_script + data[insert_at:]
		}
		offset += len(raw)
	}
}
