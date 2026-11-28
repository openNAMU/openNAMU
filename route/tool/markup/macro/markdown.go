package macro

import (
	"database/sql"
	"regexp"
	"strconv"
	"strings"

	backlink_parser "opennamu/route/tool/markup/backlink"

	"github.com/dlclark/regexp2"
)

type markdown struct {
	db   *sql.DB
	data map[string]string

	render_data string

	parameter       map[string]any
	temp_data       [][]string
	temp_data_count int
	block_temp_data map[string]bool
}

func Markdown_new(db *sql.DB, data map[string]string) *markdown {
	data_string := data["data"]
	data_string = "\n" + strings.ReplaceAll(data_string, "\r", "") + "\n"

	return &markdown{
		db,
		data,
		data_string,
		map[string]any{},
		[][]string{},
		0,
		map[string]bool{},
	}
}

var (
	markdown_autolink_regex = regexp2.MustCompile("(?i)<(https?://[^<>\\s]+)>", 0)
	markdown_link_regex     = regexp2.MustCompile(`\[([^\]\r\n]*)\]\(((?:[^()\r\n]+|\([^()\r\n]*\))+?)\)`, 0)

	markdown_strong_em_regex   = regexp2.MustCompile(`\*\*\*([^*]+)\*\*\*`, 0)
	markdown_strong_regex      = regexp2.MustCompile(`\*\*([^*]+)\*\*`, 0)
	markdown_strong_underscore = regexp2.MustCompile(`__([^_]+)__`, 0)
	markdown_strike_regex      = regexp2.MustCompile(`~~([^~]+)~~`, 0)
	markdown_em_regex          = regexp2.MustCompile(`\*([^*]+)\*`, 0)
	markdown_em_underscore     = regexp2.MustCompile(`_([^_]+)_`, 0)

	markdown_heading_regex             = regexp.MustCompile(`(?m)^ {0,3}(#{1,6})[ \t]+([^\n]+?)[ \t]*(?:\n|$)`)
	markdown_setext_regex              = regexp.MustCompile(`(?m)^([^\n]+)\n[ \t]*(=+|-+)[ \t]*(?:\n|$)`)
	markdown_horizontal_regex          = regexp.MustCompile(`(?m)^[ \t]{0,3}(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,})[ \t]*(?:\n|$)`)
	markdown_table_separator           = regexp.MustCompile(`^[ \t]*\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)
	markdown_footnote_definition_regex = regexp.MustCompile(`^ {0,3}\[\^([^\[\]\r\n]+)\]:[ \t]*(.*)$`)
)

type markdown_replacer struct {
	regex      *regexp2.Regexp
	macro_name string
}

type markdown_list_marker struct {
	indent         int
	content_indent int
	list_type      string
	start          int
	content        string
}

type markdown_inline_link struct {
	label             string
	destination       string
	destination_start int
	end               int
	image             bool
}

func (class *markdown) Func_temp_save(data string) string {
	name := "OpenNamuMarkdownTemp" + strconv.Itoa(class.temp_data_count)
	class.temp_data = append(class.temp_data, []string{name, data})
	class.temp_data_count++

	return name
}

func (class *markdown) Markdown_temp_save_block(data string) string {
	placeholder := class.Func_temp_save(data)
	class.block_temp_data[placeholder] = true
	return placeholder
}

func (class *markdown) Func_temp_restore(data string) string {
	string_data := data
	for for_a := len(class.temp_data) - 1; for_a >= 0; for_a-- {
		string_data = strings.ReplaceAll(string_data, class.temp_data[for_a][0], class.temp_data[for_a][1])
	}

	return string_data
}

func Markdown_replace(regex *regexp2.Regexp, data string, fn func(regexp2.Match) string) string {
	data, _ = regex.ReplaceFunc(data, fn, -1, -1)
	return data
}

func Markdown_group(match regexp2.Match, number int) string {
	return match.GroupByNumber(number).String()
}

func Markdown_destination(data string) string {
	destination, _ := Markdown_destination_and_title(data)
	return destination
}

func Markdown_destination_and_title(data string) (string, string) {
	data = strings.TrimSpace(data)
	destination := ""
	remainder := ""
	if strings.HasPrefix(data, "<") {
		if closing_index := strings.Index(data, ">"); closing_index >= 0 {
			destination = data[1:closing_index]
			remainder = data[closing_index+1:]
		}
	}
	if destination == "" {
		destination = data
		if index := strings.IndexAny(data, " \t\r\n"); index >= 0 {
			destination = data[:index]
			remainder = data[index:]
		}
	}

	remainder = strings.TrimSpace(remainder)
	if len(remainder) >= 2 && (remainder[0] == '"' || remainder[0] == '\'') && remainder[len(remainder)-1] == remainder[0] {
		title := remainder[1 : len(remainder)-1]
		title = strings.ReplaceAll(title, "\\\\", "\\")
		title = strings.ReplaceAll(title, "\\\"", "\"")
		return destination, title
	}
	return destination, ""
}

func Markdown_macro_argument(data string) string {
	return Macromark_escape_argument(data)
}

func Markdown_is_external_link(data string) bool {
	data = strings.ToLower(strings.TrimSpace(data))
	return strings.HasPrefix(data, "http://") || strings.HasPrefix(data, "https://")
}

func Markdown_normalize_footnote_label(label string) string {
	return strings.ToLower(strings.Join(strings.Fields(label), " "))
}

func Markdown_parse_footnote_reference(data string, start int) (string, int, bool) {
	if start < 0 || start+2 >= len(data) || data[start] != '[' || data[start+1] != '^' || Macromark_is_escaped(data, start) {
		return "", start, false
	}

	for index := start + 2; index < len(data); index++ {
		if data[index] == '\n' || data[index] == '\r' || data[index] == '[' {
			return "", start, false
		}
		if data[index] == ']' && !Macromark_is_escaped(data, index) {
			label := Markdown_normalize_footnote_label(data[start+2 : index])
			if label == "" {
				return "", start, false
			}
			return label, index + 1, true
		}
	}
	return "", start, false
}

func (class *markdown) Markdown_convert_footnote_body(data string) string {
	converter := Markdown_new(nil, map[string]string{"data": data})
	// Keep child placeholders distinct from parent placeholders embedded in a footnote body.
	converter.temp_data_count = class.temp_data_count
	converter.Render_code()
	converter.Render_escape()
	converter.Render_image()
	converter.Render_link()
	converter.Render_table()
	converter.Render_blocks()
	converter.Render_heading()
	converter.render_data = markdown_horizontal_regex.ReplaceAllString(converter.render_data, "[hr()]\n")
	return strings.Trim(converter.Func_temp_restore(converter.render_data), "\n ")
}

func Markdown_macro_body_argument(data string) string {
	var result strings.Builder
	result.Grow(len(data))
	for index := 0; index < len(data); {
		if data[index] == '\\' && index+1 < len(data) && strings.ContainsRune(macromark_escaped_characters, rune(data[index+1])) {
			result.WriteString(data[index : index+2])
			index += 2
			continue
		}
		if call := Macromark_parse_call_at(data, index); call != nil {
			result.WriteString(call.raw)
			index = call.end
			continue
		}
		result.WriteString(Macromark_escape_argument(data[index : index+1]))
		index++
	}
	return result.String()
}

func (class *markdown) Markdown_replace_footnote_references(data string, definitions map[string]string, body_cache map[string]string) string {
	var result strings.Builder
	result.Grow(len(data))
	for index := 0; index < len(data); {
		if data[index] == '<' {
			close_offset := strings.IndexByte(data[index+1:], '>')
			if close_offset >= 0 && !strings.ContainsAny(data[index+1:index+1+close_offset], "\r\n") {
				end := index + close_offset + 2
				result.WriteString(data[index:end])
				index = end
				continue
			}
		}
		if data[index] == '[' || data[index] == '!' {
			link, matched := Markdown_parse_inline_link(data, index)
			if matched {
				if link.image {
					result.WriteString(data[index:link.end])
					index = link.end
					continue
				}

				label_end := link.destination_start - 2
				result.WriteByte(data[index])
				result.WriteString(class.Markdown_replace_footnote_references(data[index+1:label_end], definitions, body_cache))
				result.WriteString(data[label_end:link.end])
				index = link.end
				continue
			}
		}

		label, end, matched := Markdown_parse_footnote_reference(data, index)
		if !matched {
			result.WriteByte(data[index])
			index++
			continue
		}

		if _, exists := definitions[label]; !exists {
			result.WriteString(data[index:end])
			index = end
			continue
		}

		body, cached := body_cache[label]
		if !cached {
			body = Markdown_macro_body_argument(class.Markdown_convert_footnote_body(definitions[label]))
			body_cache[label] = body
		}
		result.WriteString(class.Func_temp_save("[ref(" + body + ")]"))
		index = end
	}
	return result.String()
}

func (class *markdown) Render_footnotes() {
	definitions := map[string]string{}
	retained_lines := []string{}
	lines := strings.Split(class.render_data, "\n")
	for line_index := 0; line_index < len(lines); {
		match := markdown_footnote_definition_regex.FindStringSubmatch(lines[line_index])
		if len(match) == 0 {
			retained_lines = append(retained_lines, lines[line_index])
			line_index++
			continue
		}

		label := Markdown_normalize_footnote_label(match[1])
		if label == "" {
			retained_lines = append(retained_lines, lines[line_index])
			line_index++
			continue
		}

		body_lines := []string{strings.TrimSpace(match[2])}
		continuation_index := line_index + 1
		for continuation_index < len(lines) {
			if strings.TrimSpace(lines[continuation_index]) == "" {
				blank_end := continuation_index
				for blank_end < len(lines) && strings.TrimSpace(lines[blank_end]) == "" {
					blank_end++
				}
				if blank_end >= len(lines) {
					break
				}
				indent, _ := Markdown_line_indentation(lines[blank_end])
				if indent < 4 {
					break
				}
				for blank_index := continuation_index; blank_index < blank_end; blank_index++ {
					body_lines = append(body_lines, "")
				}
				continuation_index = blank_end
				continue
			}

			indent, _ := Markdown_line_indentation(lines[continuation_index])
			if indent < 4 {
				break
			}
			body_lines = append(body_lines, Markdown_strip_indentation(lines[continuation_index], 4))
			continuation_index++
		}

		body := strings.Trim(strings.Join(body_lines, "\n"), "\n")
		if body == "" {
			retained_lines = append(retained_lines, lines[line_index])
			line_index++
			continue
		}
		if _, exists := definitions[label]; !exists {
			definitions[label] = body
		}
		line_index = continuation_index
	}

	class.render_data = strings.Join(retained_lines, "\n")
	if len(definitions) == 0 {
		return
	}
	class.render_data = class.Markdown_replace_footnote_references(class.render_data, definitions, map[string]string{})
}

func Markdown_inline_code_end(data string, start int, delimiter_length int) (int, int, bool) {
	for index := start; index < len(data); {
		if data[index] != '`' {
			index++
			continue
		}

		end := index + 1
		for end < len(data) && data[end] == '`' {
			end++
		}
		if end-index == delimiter_length {
			return index, end, true
		}
		index = end
	}
	return 0, 0, false
}

func (class *markdown) Markdown_mask_inline_code(data string) string {
	var result strings.Builder
	result.Grow(len(data))

	render_code_run := func(tick_start int, tick_end int) int {
		close_start, close_end, found := Markdown_inline_code_end(data, tick_end, tick_end-tick_start)
		if !found {
			result.WriteString(data[tick_start:tick_end])
			return tick_end
		}

		code_data := Macromark_escape_argument(data[tick_end:close_start])
		result.WriteString(class.Func_temp_save("[code(" + code_data + ")]"))
		return close_end
	}

	for index := 0; index < len(data); {
		if data[index] == '\\' {
			backslash_start := index
			for index < len(data) && data[index] == '\\' {
				index++
			}
			backtick_start := index
			if index < len(data) && data[index] == '`' {
				for index < len(data) && data[index] == '`' {
					index++
				}
				backtick_count := index - backtick_start
				if (backtick_start-backslash_start)%2 == 1 {
					result.WriteString(data[backslash_start : backtick_start-1])
					result.WriteString(class.Func_temp_save(strings.Repeat("`", backtick_count)))
					continue
				}
				result.WriteString(data[backslash_start:backtick_start])
				index = render_code_run(backtick_start, index)
				continue
			}
			result.WriteString(data[backslash_start:backtick_start])
			continue
		}

		if data[index] == '`' {
			tick_start := index
			for index < len(data) && data[index] == '`' {
				index++
			}
			index = render_code_run(tick_start, index)
			continue
		}

		result.WriteByte(data[index])
		index++
	}

	return result.String()
}

func Markdown_parse_inline_link(data string, start int) (markdown_inline_link, bool) {
	link := markdown_inline_link{end: start}
	if start < 0 || start >= len(data) {
		return link, false
	}

	bracket_start := start
	if data[start] == '!' {
		if Macromark_is_escaped(data, start) || start+1 >= len(data) || data[start+1] != '[' {
			return link, false
		}
		link.image = true
		bracket_start++
	} else if data[start] != '[' {
		return link, false
	}
	if Macromark_is_escaped(data, bracket_start) {
		return link, false
	}

	label_start := bracket_start + 1
	label_end := -1
	for index := label_start; index < len(data); index++ {
		if data[index] == '\n' || data[index] == '\r' {
			return link, false
		}
		if data[index] == ']' && !Macromark_is_escaped(data, index) {
			label_end = index
			break
		}
	}
	if label_end < 0 || label_end+1 >= len(data) || data[label_end+1] != '(' || Macromark_is_escaped(data, label_end+1) {
		return link, false
	}

	open_parenthesis := label_end + 1
	nesting_depth := 1
	quote := byte(0)
	for index := open_parenthesis + 1; index < len(data); index++ {
		if data[index] == '\n' || data[index] == '\r' {
			return link, false
		}
		if quote != 0 {
			if data[index] == quote && !Macromark_is_escaped(data, index) {
				quote = 0
			}
			continue
		}
		if (data[index] == '\'' || data[index] == '"') && index > open_parenthesis+1 && (data[index-1] == ' ' || data[index-1] == '\t') && !Macromark_is_escaped(data, index) {
			quote = data[index]
			continue
		}
		if (data[index] != '(' && data[index] != ')') || Macromark_is_escaped(data, index) {
			continue
		}
		switch data[index] {
		case '(':
			nesting_depth++
		case ')':
			nesting_depth--
			if nesting_depth == 0 {
				link.label = data[label_start:label_end]
				link.destination = data[open_parenthesis+1 : index]
				link.destination_start = open_parenthesis + 1
				link.end = index + 1
				return link, true
			}
		}
	}
	return link, false
}

func (class *markdown) Render_code() {
	class.render_data = class.Markdown_mask_fenced_code(class.render_data)
	class.render_data = class.Markdown_mask_indented_code(class.render_data)
	class.render_data = class.Markdown_mask_inline_code(class.render_data)
}

func (class *markdown) Render_escape() {
	string_data := class.render_data
	escape_characters := "\\`*_{}[]()#+-.!<>~|"

	for index := 0; index < len(string_data)-1; index++ {
		if string_data[index] != '\\' || !strings.ContainsRune(escape_characters, rune(string_data[index+1])) {
			continue
		}

		string_data = string_data[:index] + class.Func_temp_save(Macromark_escape_argument(string(string_data[index+1]))) + string_data[index+2:]
	}

	class.render_data = string_data
}

func (class *markdown) Markdown_mask_link_parentheses(data string) string {
	var result strings.Builder
	result.Grow(len(data))

	for index := 0; index < len(data); {
		link, matched := Markdown_parse_inline_link(data, index)
		if !matched {
			result.WriteByte(data[index])
			index++
			continue
		}

		destination_end := link.end - 1
		result.WriteString(data[index:link.destination_start])
		for destination_index := link.destination_start; destination_index < destination_end; destination_index++ {
			character := data[destination_index]
			if (character == '(' || character == ')') && !Macromark_is_escaped(data, destination_index) {
				result.WriteString(class.Func_temp_save(Macromark_escape_argument(string(character))))
				continue
			}
			result.WriteByte(character)
		}
		result.WriteByte(data[destination_end])
		index = link.end
	}
	return result.String()
}

func (class *markdown) Render_image() {
	class.render_data = class.Markdown_mask_link_parentheses(class.render_data)
	data := class.render_data
	var result strings.Builder
	result.Grow(len(data))

	for index := 0; index < len(data); {
		link, matched := Markdown_parse_inline_link(data, index)
		if !matched || !link.image {
			result.WriteByte(data[index])
			index++
			continue
		}

		source, title := Markdown_destination_and_title(link.destination)
		call := "[img(" + Markdown_macro_argument(link.label) + ",src=" + Markdown_macro_argument(source)
		if title != "" {
			call += ",title=" + Markdown_macro_argument(title)
		}
		result.WriteString(class.Func_temp_save(call + ")]"))
		index = link.end
	}
	class.render_data = result.String()
}

func (class *markdown) Render_link() {
	class.render_data = Markdown_replace(markdown_link_regex, class.render_data, func(match regexp2.Match) string {
		label := class.Markdown_render_text_segment(Markdown_group(match, 1))
		target, title := Markdown_destination_and_title(Markdown_group(match, 2))
		title_attribute := ""
		if title != "" {
			title_attribute = ",title=" + Markdown_macro_argument(title)
		}
		if label == "" {
			label = target
		}

		if strings.HasPrefix(strings.ToLower(target), "mailto:") {
			return label
		}
		macro_label := Markdown_macro_argument(label)
		if strings.HasPrefix(target, "#") {
			return class.Func_temp_save("[an(" + macro_label + ",target=" + Markdown_macro_argument(target) + title_attribute + ")]")
		}
		if strings.HasPrefix(target, "/") || strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") {
			return class.Func_temp_save("[in(" + macro_label + ",target=" + Markdown_macro_argument(target) + title_attribute + ")]")
		}
		if Markdown_is_external_link(target) {
			return class.Func_temp_save("[ex(" + macro_label + ",target=" + Markdown_macro_argument(target) + title_attribute + ")]")
		}

		link := target
		hash := ""
		if index := strings.Index(link, "#"); index >= 0 {
			hash = link[index:]
			link = link[:index]
		}

		call := "[a(" + macro_label + ",target=" + Markdown_macro_argument(link)
		if hash != "" {
			call += ",hash=" + Markdown_macro_argument(hash)
		}
		call += title_attribute
		return class.Func_temp_save(call + ")]")
	})

	class.render_data = Markdown_replace(markdown_autolink_regex, class.render_data, func(match regexp2.Match) string {
		link := Markdown_group(match, 1)
		call := "[ex(" + Markdown_macro_argument(link) + ",target=" + Markdown_macro_argument(link) + ")]"
		return class.Func_temp_save(call)
	})
}

func (class *markdown) Markdown_render_text_segment(data string) string {
	data = Markdown_replace(markdown_strong_em_regex, data, func(match regexp2.Match) string {
		content := Markdown_macro_argument(Markdown_group(match, 1))
		return class.Func_temp_save("[b([i(" + content + ")])]")
	})

	replacers := []markdown_replacer{
		{markdown_strong_regex, "b"},
		{markdown_strong_underscore, "b"},
		{markdown_strike_regex, "s"},
		{markdown_em_regex, "i"},
		{markdown_em_underscore, "i"},
	}

	for _, replacer := range replacers {
		data = Markdown_replace(replacer.regex, data, func(match regexp2.Match) string {
			content := Markdown_macro_argument(Markdown_group(match, 1))
			return class.Func_temp_save("[" + replacer.macro_name + "(" + content + ")]")
		})
	}
	return data
}

func (class *markdown) Render_text() {
	lines := strings.Split(class.render_data, "\n")
	for index := range lines {
		lines[index] = class.Markdown_render_text_segment(lines[index])
	}
	class.render_data = strings.Join(lines, "\n")
}

func (class *markdown) Render_heading() {
	string_data := markdown_heading_regex.ReplaceAllStringFunc(class.render_data, func(match string) string {
		data := markdown_heading_regex.FindStringSubmatch(match)
		heading := strings.TrimSpace(regexp.MustCompile(`[ \t]+#+[ \t]*$`).ReplaceAllString(data[2], ""))
		call := "[h" + strconv.Itoa(len(data[1])) + "(" + Markdown_macro_argument(heading) + ")]"
		return class.Func_temp_save(call) + "\n"
	})

	class.render_data = markdown_setext_regex.ReplaceAllStringFunc(string_data, func(match string) string {
		data := markdown_setext_regex.FindStringSubmatch(match)
		heading := 2
		if strings.HasPrefix(data[2], "=") {
			heading = 1
		}
		call := "[h" + strconv.Itoa(heading) + "(" + Markdown_macro_argument(strings.TrimSpace(data[1])) + ")]"
		return class.Func_temp_save(call) + "\n"
	})
}

func Markdown_table_cells(data string) []string {
	data = strings.TrimSpace(data)
	if strings.HasPrefix(data, "|") {
		data = data[1:]
	}
	if strings.HasSuffix(data, "|") {
		backslash_count := 0
		for index := len(data) - 2; index >= 0 && data[index] == '\\'; index-- {
			backslash_count++
		}
		if backslash_count%2 == 0 {
			data = data[:len(data)-1]
		}
	}

	cells := []string{}
	var cell strings.Builder
	for index := 0; index < len(data); index++ {
		if data[index] == '\\' && index+1 < len(data) && data[index+1] == '|' {
			cell.WriteByte('|')
			index++
			continue
		}
		if data[index] == '|' {
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
			continue
		}
		cell.WriteByte(data[index])
	}
	cells = append(cells, strings.TrimSpace(cell.String()))
	return cells
}

func Markdown_table_alignment(separator string) string {
	separator = strings.TrimSpace(separator)
	left_aligned := strings.HasPrefix(separator, ":")
	right_aligned := strings.HasSuffix(separator, ":")
	switch {
	case left_aligned && right_aligned:
		return "center"
	case right_aligned:
		return "right"
	case left_aligned:
		return "left"
	default:
		return ""
	}
}

func Markdown_table_cell_source(class *markdown, macro_name string, cell string, alignment string) string {
	macro_data := Markdown_macro_argument(class.Markdown_render_text_segment(cell))
	if alignment != "" {
		macro_data += ",align=" + alignment
	}
	return class.Func_temp_save("[" + macro_name + "(" + macro_data + ")]")
}

func (class *markdown) Render_table() {
	lines := strings.Split(class.render_data, "\n")
	result := []string{}

	for index := 0; index < len(lines); index++ {
		if index+1 >= len(lines) || !strings.Contains(lines[index], "|") || !markdown_table_separator.MatchString(lines[index+1]) {
			result = append(result, lines[index])
			continue
		}

		header_cells := Markdown_table_cells(lines[index])
		separator_cells := Markdown_table_cells(lines[index+1])
		alignments := make([]string, len(header_cells))
		for cell_index := range header_cells {
			if cell_index < len(separator_cells) {
				alignments[cell_index] = Markdown_table_alignment(separator_cells[cell_index])
			}
		}

		rows := []string{}
		for cell_index, cell := range header_cells {
			rows = append(rows, Markdown_table_cell_source(class, "th", cell, alignments[cell_index]))
		}
		table := []string{class.Func_temp_save("[tr(" + strings.Join(rows, "") + ")]")}
		index += 2

		for index < len(lines) && strings.Contains(lines[index], "|") && strings.TrimSpace(lines[index]) != "" {
			rows = []string{}
			for cell_index, cell := range Markdown_table_cells(lines[index]) {
				alignment := ""
				if cell_index < len(alignments) {
					alignment = alignments[cell_index]
				}
				rows = append(rows, Markdown_table_cell_source(class, "td", cell, alignment))
			}
			table = append(table, class.Func_temp_save("[tr("+strings.Join(rows, "")+")]"))
			index++
		}
		result = append(result, class.Markdown_temp_save_block("[table("+strings.Join(table, "")+")]"))
		index--
	}

	class.render_data = strings.Join(result, "\n")
}

func (class *markdown) Convert_to_macromark_source() string {
	return Markdown_ast_to_macromark_source(class.data["data"])
}

func Markdown_to_macromark_source(data string) string {
	return Markdown_new(nil, map[string]string{"data": data}).Convert_to_macromark_source()
}

func (class *markdown) Render_last() {
	macro_source := class.Convert_to_macromark_source()

	renderer := Macromark_new(class.db, map[string]string{
		"data":        macro_source,
		"doc_name":    class.data["doc_name"],
		"render_name": class.data["render_name"],
		"render_type": class.data["render_type"],
		"from":        class.data["from"],
		"include":     class.data["include"],
	}, "html", class.parameter)
	result := renderer.Main()
	class.render_data, _ = result["data"].(string)
}

func (class *markdown) Main() map[string]any {
	class.Render_last()

	backlink_list, link_count, _ := backlink_parser.Get_backlink(class.data["data"], "markdown")
	backlinks := [][]string{}
	for link, link_type_list := range backlink_list {
		for _, link_type := range link_type_list {
			backlinks = append(backlinks, []string{class.data["doc_name"], link, link_type, ""})
		}
	}

	return map[string]any{
		"data":       class.render_data,
		"js_data":    "",
		"backlink":   backlinks,
		"link_count": link_count,
	}
}

func Markdown(db *sql.DB, data map[string]string, parameters ...map[string]any) map[string]any {
	class := Markdown_new(db, data)
	if len(parameters) > 0 && parameters[0] != nil {
		class.parameter = parameters[0]
	}
	return class.Main()
}
