package macro

import (
	"regexp"
	"strconv"
	"strings"
)

const markdown_block_nesting_limit = 128

func Markdown_line_indentation(line string) (int, int) {
	indent := 0
	byte_index := 0
	for byte_index < len(line) {
		switch line[byte_index] {
		case ' ':
			indent++
		case '\t':
			indent += 4 - indent%4
		default:
			return indent, byte_index
		}
		byte_index++
	}
	return indent, byte_index
}

func Markdown_strip_indentation(line string, columns int) string {
	if columns <= 0 {
		return line
	}
	indent := 0
	byte_index := 0
	for byte_index < len(line) && indent < columns {
		switch line[byte_index] {
		case ' ':
			indent++
		case '\t':
			next_indent := indent + 4 - indent%4
			if next_indent > columns {
				return strings.Repeat(" ", next_indent-columns) + line[byte_index+1:]
			}
			indent = next_indent
		default:
			return line[byte_index:]
		}
		byte_index++
	}
	return line[byte_index:]
}

func Markdown_parse_list_marker(line string) (markdown_list_marker, bool) {
	indent, marker_start := Markdown_line_indentation(line)
	if indent > 3 || marker_start >= len(line) {
		return markdown_list_marker{}, false
	}

	marker_end := marker_start
	list_type := ""
	start := 1
	switch line[marker_start] {
	case '-', '+', '*':
		list_type = "ul"
		marker_end++
	default:
		digit_end := marker_start
		for digit_end < len(line) && line[digit_end] >= '0' && line[digit_end] <= '9' {
			digit_end++
		}
		if digit_end == marker_start || digit_end >= len(line) || (line[digit_end] != '.' && line[digit_end] != ')') {
			return markdown_list_marker{}, false
		}
		list_type = "ol"
		if parsed_start, err := strconv.Atoi(line[marker_start:digit_end]); err == nil && parsed_start >= 0 {
			start = parsed_start
		}
		marker_end = digit_end + 1
	}

	if marker_end < len(line) && line[marker_end] != ' ' && line[marker_end] != '\t' {
		return markdown_list_marker{}, false
	}

	content_indent := indent + marker_end - marker_start
	content_start := marker_end
	for content_start < len(line) {
		switch line[content_start] {
		case ' ':
			content_indent++
		case '\t':
			content_indent += 4 - content_indent%4
		default:
			return markdown_list_marker{
				indent:         indent,
				content_indent: content_indent,
				list_type:      list_type,
				start:          start,
				content:        line[content_start:],
			}, true
		}
		content_start++
	}

	return markdown_list_marker{
		indent:         indent,
		content_indent: content_indent,
		list_type:      list_type,
		start:          start,
		content:        "",
	}, true
}

func Markdown_strip_task_marker(data string) string {
	if len(data) < 3 || data[0] != '[' || data[2] != ']' {
		return data
	}
	if data[1] != ' ' && data[1] != 'x' && data[1] != 'X' {
		return data
	}
	if len(data) > 3 && data[3] != ' ' && data[3] != '\t' {
		return data
	}
	return strings.TrimLeft(data[3:], " \t")
}

type markdown_code_container struct {
	quote_count          int
	list_content_indents []int
}

func Markdown_parse_code_container(line string) (int, string, markdown_code_container) {
	prefix_length := 0
	remaining := line
	container := markdown_code_container{}

	for {
		indent, marker_index := Markdown_line_indentation(remaining)
		if indent <= 3 && marker_index < len(remaining) && remaining[marker_index] == '>' {
			prefix_length += marker_index + 1
			remaining = remaining[marker_index+1:]
			if strings.HasPrefix(remaining, " ") || strings.HasPrefix(remaining, "\t") {
				prefix_length++
				remaining = remaining[1:]
			}
			container.quote_count++
			continue
		}

		list_marker, is_list := Markdown_parse_list_marker(remaining)
		if !is_list || list_marker.content == "" {
			break
		}
		content_start := len(remaining) - len(list_marker.content)
		prefix_length += content_start
		remaining = list_marker.content
		container.list_content_indents = append(container.list_content_indents, list_marker.content_indent)
	}

	return prefix_length, remaining, container
}

func Markdown_strip_code_container(line string, container markdown_code_container) (string, bool) {
	if strings.TrimSpace(line) == "" {
		return "", true
	}
	remaining := line
	for quote_index := 0; quote_index < container.quote_count; quote_index++ {
		indent, marker_index := Markdown_line_indentation(remaining)
		if indent > 3 || marker_index >= len(remaining) || remaining[marker_index] != '>' {
			return "", false
		}
		remaining = remaining[marker_index+1:]
		if strings.HasPrefix(remaining, " ") || strings.HasPrefix(remaining, "\t") {
			remaining = remaining[1:]
		}
	}
	for _, content_indent := range container.list_content_indents {
		indent, _ := Markdown_line_indentation(remaining)
		if indent < content_indent {
			return "", false
		}
		remaining = Markdown_strip_indentation(remaining, content_indent)
	}
	return remaining, true
}

func Markdown_parse_fence(line string) (byte, int, string, bool) {
	indent, marker_index := Markdown_line_indentation(line)
	if indent > 3 || marker_index >= len(line) {
		return 0, 0, "", false
	}
	fence_character := line[marker_index]
	if fence_character != '`' && fence_character != '~' {
		return 0, 0, "", false
	}
	fence_end := marker_index
	for fence_end < len(line) && line[fence_end] == fence_character {
		fence_end++
	}
	fence_length := fence_end - marker_index
	if fence_length < 3 {
		return 0, 0, "", false
	}
	info := strings.TrimSpace(line[fence_end:])
	if fence_character == '`' && strings.Contains(info, "`") {
		return 0, 0, "", false
	}
	return fence_character, fence_length, info, true
}

func Markdown_is_closing_fence(line string, container markdown_code_container, fence_character byte, fence_length int) bool {
	remaining, in_container := Markdown_strip_code_container(line, container)
	if !in_container {
		return false
	}
	indent, marker_index := Markdown_line_indentation(remaining)
	if indent > 3 || marker_index >= len(remaining) || remaining[marker_index] != fence_character {
		return false
	}
	fence_end := marker_index
	for fence_end < len(remaining) && remaining[fence_end] == fence_character {
		fence_end++
	}
	return fence_end-marker_index >= fence_length && strings.TrimSpace(remaining[fence_end:]) == ""
}

func (class *markdown) Markdown_code_block_placeholder(code_data string, info string) string {
	language := ""
	if fields := strings.Fields(info); len(fields) > 0 {
		language = fields[0]
	}
	macro_data := Macromark_escape_argument(code_data)
	if language != "" {
		macro_data += ",lang=" + Macromark_escape_argument(language)
	}
	macro_data += ",block=true"
	return class.Markdown_temp_save_block("[code(" + macro_data + ")]")
}

func Markdown_is_footnote_continuation(lines []string, line_index int) bool {
	if line_index < 0 || line_index >= len(lines) {
		return false
	}
	indent, _ := Markdown_line_indentation(lines[line_index])
	if indent < 4 {
		return false
	}

	for previous_index := line_index - 1; previous_index >= 0; previous_index-- {
		if strings.TrimSpace(lines[previous_index]) == "" {
			continue
		}
		previous_indent, _ := Markdown_line_indentation(lines[previous_index])
		if previous_indent >= 4 {
			continue
		}
		match := markdown_footnote_definition_regex.FindStringSubmatch(lines[previous_index])
		return len(match) > 0 && Markdown_normalize_footnote_label(match[1]) != ""
	}
	return false
}

func (class *markdown) Markdown_mask_fenced_code(data string) string {
	lines := strings.Split(data, "\n")
	for line_index := 0; line_index < len(lines); {
		prefix_length, remaining, container := Markdown_parse_code_container(lines[line_index])
		fence_character, fence_length, info, is_fence := Markdown_parse_fence(remaining)
		if !is_fence && Markdown_is_footnote_continuation(lines, line_index) {
			deindented_line := Markdown_strip_indentation(lines[line_index], 4)
			prefix_length = len(lines[line_index]) - len(deindented_line)
			remaining = deindented_line
			container.list_content_indents = append(container.list_content_indents, 4)
			fence_character, fence_length, info, is_fence = Markdown_parse_fence(remaining)
		}
		if !is_fence {
			line_index++
			continue
		}

		code_lines := []string{}
		next_index := len(lines)
		for code_index := line_index + 1; code_index < len(lines); code_index++ {
			if Markdown_is_closing_fence(lines[code_index], container, fence_character, fence_length) {
				next_index = code_index + 1
				break
			}
			code_line, in_container := Markdown_strip_code_container(lines[code_index], container)
			if !in_container {
				next_index = code_index
				break
			}
			code_lines = append(code_lines, code_line)
		}
		code_data := strings.Join(code_lines, "\n")
		if len(code_lines) > 0 && (next_index > line_index+1) {
			code_data += "\n"
		}
		placeholder := class.Markdown_code_block_placeholder(code_data, info)
		lines[line_index] = lines[line_index][:prefix_length] + placeholder
		lines = append(lines[:line_index+1], lines[next_index:]...)
		line_index++
	}
	return strings.Join(lines, "\n")
}

func Markdown_indented_code_line(line string, container markdown_code_container) (string, bool) {
	remaining, in_container := Markdown_strip_code_container(line, container)
	if !in_container || strings.TrimSpace(remaining) == "" {
		return remaining, in_container
	}
	indent, _ := Markdown_line_indentation(remaining)
	if indent < 4 {
		return "", false
	}
	return Markdown_strip_indentation(remaining, 4), true
}

func Markdown_is_inside_list(lines []string, line_index int, indent int) bool {
	for previous_index := line_index - 1; previous_index >= 0; previous_index-- {
		if strings.TrimSpace(lines[previous_index]) == "" {
			break
		}
		previous_line := lines[previous_index]
		for {
			quote_content, is_quote := Markdown_quote_content(previous_line)
			if !is_quote {
				break
			}
			previous_line = quote_content
		}
		if marker, is_list := Markdown_parse_list_marker(previous_line); is_list && indent >= marker.content_indent {
			return true
		}
	}
	return false
}

func (class *markdown) Markdown_mask_indented_code(data string) string {
	lines := strings.Split(data, "\n")
	for line_index := 0; line_index < len(lines); {
		if Markdown_is_footnote_continuation(lines, line_index) {
			line_index++
			continue
		}
		prefix_length, remaining, container := Markdown_parse_code_container(lines[line_index])
		indent, code_start := Markdown_line_indentation(remaining)
		if indent < 4 {
			line_index++
			continue
		}
		if _, is_list := Markdown_parse_list_marker(Markdown_strip_indentation(remaining, 4)); is_list && Markdown_is_inside_list(lines, line_index, indent) {
			line_index++
			continue
		}

		code_lines := []string{Markdown_strip_indentation(remaining, 4)}
		next_index := line_index + 1
		for next_index < len(lines) {
			code_line, in_container := Markdown_indented_code_line(lines[next_index], container)
			if !in_container {
				break
			}
			if strings.TrimSpace(lines[next_index]) == "" {
				blank_end := next_index
				for blank_end < len(lines) && strings.TrimSpace(lines[blank_end]) == "" {
					blank_end++
				}
				if blank_end >= len(lines) {
					break
				}
				next_code_line, next_in_container := Markdown_indented_code_line(lines[blank_end], container)
				if !next_in_container || next_code_line == "" && strings.TrimSpace(lines[blank_end]) != "" {
					break
				}
				for blank_index := next_index; blank_index < blank_end; blank_index++ {
					code_lines = append(code_lines, "")
				}
				next_index = blank_end
				continue
			}
			if code_line == "" && strings.TrimSpace(lines[next_index]) != "" {
				break
			}
			code_lines = append(code_lines, code_line)
			next_index++
		}
		for len(code_lines) > 0 && code_lines[len(code_lines)-1] == "" {
			code_lines = code_lines[:len(code_lines)-1]
		}
		code_data := strings.Join(code_lines, "\n")
		if code_data != "" {
			code_data += "\n"
		}
		placeholder := class.Markdown_code_block_placeholder(code_data, "")
		lines[line_index] = lines[line_index][:prefix_length+code_start] + placeholder
		lines = append(lines[:line_index+1], lines[next_index:]...)
		line_index++
	}
	return strings.Join(lines, "\n")
}

func (class *markdown) Markdown_heading_block(lines []string, index int) (string, int, bool) {
	if index < 0 || index >= len(lines) {
		return "", index, false
	}
	line := lines[index]
	if heading_match := markdown_heading_regex.FindStringSubmatch(line + "\n"); len(heading_match) > 0 {
		heading := strings.TrimSpace(regexp.MustCompile(`[ \t]+#+[ \t]*$`).ReplaceAllString(heading_match[2], ""))
		heading = class.Markdown_render_text_segment(heading)
		call := "[h" + strconv.Itoa(len(heading_match[1])) + "(" + Markdown_macro_argument(heading) + ")]"
		return class.Func_temp_save(call), index + 1, true
	}
	if index+1 < len(lines) && Markdown_is_setext_underline(lines[index+1]) {
		heading_level := 2
		if strings.HasPrefix(strings.TrimSpace(lines[index+1]), "=") {
			heading_level = 1
		}
		heading := class.Markdown_render_text_segment(strings.TrimSpace(line))
		call := "[h" + strconv.Itoa(heading_level) + "(" + Markdown_macro_argument(heading) + ")]"
		return class.Func_temp_save(call), index + 2, true
	}
	return "", index, false
}

func Markdown_is_setext_underline(line string) bool {
	line = strings.TrimSpace(line)
	return line != "" && (strings.Trim(line, "=") == "" || strings.Trim(line, "-") == "")
}

func (class *markdown) Markdown_is_block_placeholder(line string) bool {
	for placeholder := range class.block_temp_data {
		if strings.Contains(line, placeholder) {
			return true
		}
	}
	return false
}

func (class *markdown) Markdown_is_block_line(lines []string, index int) bool {
	if index < 0 || index >= len(lines) {
		return false
	}

	line := lines[index]
	if strings.TrimSpace(line) == "" {
		return true
	}
	if indentation, _ := Markdown_line_indentation(line); indentation >= 4 {
		return true
	}
	if _, is_quote := Markdown_quote_content(line); is_quote {
		return true
	}
	if _, is_list := Markdown_parse_list_marker(line); is_list {
		return true
	}
	if markdown_heading_regex.MatchString(line+"\n") || markdown_horizontal_regex.MatchString(line+"\n") {
		return true
	}
	if Markdown_is_setext_underline(line) || class.Markdown_is_block_placeholder(line) {
		return true
	}
	return index+1 < len(lines) && Markdown_is_setext_underline(lines[index+1])
}

func Markdown_quote_content(line string) (string, bool) {
	indent, marker_index := Markdown_line_indentation(line)
	if indent > 3 || marker_index >= len(line) || line[marker_index] != '>' {
		return "", false
	}
	content := line[marker_index+1:]
	if strings.HasPrefix(content, " ") || strings.HasPrefix(content, "\t") {
		content = content[1:]
	}
	return content, true
}

func (class *markdown) Markdown_parse_blocks(lines []string, inside_container bool) string {
	return class.Markdown_parse_blocks_at_depth(lines, inside_container, 0)
}

func (class *markdown) Markdown_parse_blocks_at_depth(lines []string, inside_container bool, nesting_depth int) string {
	if nesting_depth >= markdown_block_nesting_limit {
		return strings.Join(lines, "\n")
	}
	result := []string{}
	append_block := func(block string) {
		if inside_container {
			for len(result) > 0 && strings.TrimSpace(result[len(result)-1]) == "" {
				result = result[:len(result)-1]
			}
			if len(result) > 0 {
				result[len(result)-1] += block
				return
			}
		}
		result = append(result, block)
	}
	for index := 0; index < len(lines); {
		if strings.TrimSpace(lines[index]) == "" {
			result = append(result, lines[index])
			index++
			continue
		}

		if _, is_quote := Markdown_quote_content(lines[index]); is_quote {
			quote_lines := []string{}
			for index < len(lines) {
				quote_line, is_quote := Markdown_quote_content(lines[index])
				if !is_quote {
					break
				}
				quote_lines = append(quote_lines, quote_line)
				index++
			}
			quote_body := class.Markdown_parse_blocks_at_depth(quote_lines, true, nesting_depth+1)
			quote_call := "[q(" + Markdown_macro_argument(quote_body) + ")]"
			quote_placeholder := class.Func_temp_save(quote_call)
			append_block(quote_placeholder)
			continue
		}

		list_marker, is_list := Markdown_parse_list_marker(lines[index])
		if is_list {
			list_placeholder, next_index := class.Markdown_parse_list(lines, index, list_marker, nesting_depth+1)
			append_block(list_placeholder)
			index = next_index
			continue
		}

		if heading_block, next_index, is_heading := class.Markdown_heading_block(lines, index); is_heading {
			result = append(result, heading_block)
			index = next_index
			continue
		}

		if class.Markdown_is_block_line(lines, index) {
			result = append(result, class.Markdown_render_text_segment(lines[index]))
			index++
			continue
		}

		paragraph_lines := []string{}
		for index < len(lines) && strings.TrimSpace(lines[index]) != "" && !class.Markdown_is_block_line(lines, index) {
			paragraph_lines = append(paragraph_lines, lines[index])
			index++
		}
		paragraph := class.Markdown_render_text_segment(strings.Join(paragraph_lines, "\n"))
		result = append(result, paragraph)
	}
	return strings.Join(result, "\n")
}

func (class *markdown) Markdown_parse_list(lines []string, start_index int, initial_marker markdown_list_marker, nesting_depth int) (string, int) {
	list_items := []string{}
	list_type := initial_marker.list_type
	list_indent := initial_marker.indent
	list_start := initial_marker.start
	index := start_index

	for index < len(lines) {
		if strings.TrimSpace(lines[index]) == "" {
			next_index := index + 1
			for next_index < len(lines) && strings.TrimSpace(lines[next_index]) == "" {
				next_index++
			}
			if next_index >= len(lines) {
				break
			}
			next_marker, is_next_item := Markdown_parse_list_marker(lines[next_index])
			if !is_next_item || next_marker.indent != list_indent || next_marker.list_type != list_type {
				break
			}
			index = next_index
		}

		item_marker, is_item := Markdown_parse_list_marker(lines[index])
		if !is_item || item_marker.indent != list_indent || item_marker.list_type != list_type {
			break
		}

		item_lines := []string{Markdown_strip_task_marker(item_marker.content)}
		index++
		for index < len(lines) {
			if strings.TrimSpace(lines[index]) == "" {
				next_index := index + 1
				for next_index < len(lines) && strings.TrimSpace(lines[next_index]) == "" {
					next_index++
				}
				if next_index >= len(lines) {
					break
				}
				next_marker, is_marker := Markdown_parse_list_marker(lines[next_index])
				if is_marker && next_marker.indent <= list_indent {
					break
				}
				next_indent, _ := Markdown_line_indentation(lines[next_index])
				if next_indent < item_marker.content_indent {
					break
				}
				for index < next_index {
					item_lines = append(item_lines, "")
					index++
				}
				continue
			}
			next_marker, is_marker := Markdown_parse_list_marker(lines[index])
			if is_marker && next_marker.indent <= list_indent {
				break
			}
			line_indent, _ := Markdown_line_indentation(lines[index])
			if line_indent < item_marker.content_indent {
				break
			}
			item_lines = append(item_lines, Markdown_strip_indentation(lines[index], item_marker.content_indent))
			index++
		}

		item_body := class.Markdown_parse_blocks_at_depth(item_lines, true, nesting_depth)
		list_items = append(list_items, class.Func_temp_save("[li("+Markdown_macro_argument(item_body)+")]"))
	}

	list_data := strings.Join(list_items, "")
	if list_type == "ol" && list_start != 1 {
		list_data += ",start=" + strconv.Itoa(list_start)
	}
	return class.Func_temp_save("[" + list_type + "(" + list_data + ")]"), index
}

func (class *markdown) Render_blocks() {
	class.render_data = class.Markdown_parse_blocks(strings.Split(class.render_data, "\n"), false)
}
