package macro

import (
	"strconv"
	"strings"
	"unicode"
)

const macromark_escaped_characters = `\,()[]`

type macromark_call struct {
	start int
	end   int
	name  string
	data  string
	raw   string
}

type macromark_arguments struct {
	positional []string
	attributes map[string]string
	valid      bool
}

func Macromark_escape_argument(data string) string {
	var result strings.Builder
	result.Grow(len(data))
	for index := 0; index < len(data); index++ {
		if strings.ContainsRune(macromark_escaped_characters, rune(data[index])) {
			result.WriteByte('\\')
		}
		result.WriteByte(data[index])
	}
	return result.String()
}

func Macromark_unescape_argument(data string) string {
	var result strings.Builder
	result.Grow(len(data))
	for index := 0; index < len(data); index++ {
		if data[index] == '\\' && index+1 < len(data) && strings.ContainsRune(macromark_escaped_characters, rune(data[index+1])) {
			index++
			result.WriteByte(data[index])
			continue
		}
		result.WriteByte(data[index])
	}
	return result.String()
}

func Macromark_is_escaped(data string, index int) bool {
	return Macromark_is_escaped_source(data, index)
}

func Macromark_is_escaped_source[T ~string | ~[]byte](data T, index int) bool {
	backslash_count := 0
	for index > 0 && data[index-1] == '\\' {
		backslash_count++
		index--
	}
	return backslash_count%2 == 1
}

// Macromark_call_end reports the end offset of a macro call that starts at
// index, or -1 when the text there is not a call.
func Macromark_call_end(data string, index int) int {
	call := Macromark_parse_call_at(data, index)
	if call == nil {
		return -1
	}
	return call.end
}

func Macromark_parse_call_at(data string, start int) *macromark_call {
	return Macromark_parse_call_at_source(data, start)
}

func Macromark_parse_call_at_source[T ~string | ~[]byte](data T, start int) *macromark_call {
	if start < 0 || start >= len(data) || data[start] != '[' || Macromark_is_escaped_source(data, start) {
		return nil
	}

	open := start + 1
	for open < len(data) && !strings.ContainsRune("[]() \t\r\n", rune(data[open])) {
		open++
	}
	if open == start+1 || open >= len(data) || data[open] != '(' {
		return nil
	}

	depth := 1
	for index := open + 1; index < len(data); index++ {
		if data[index] == '\\' && index+1 < len(data) && strings.ContainsRune(macromark_escaped_characters, rune(data[index+1])) {
			index++
			continue
		}
		switch data[index] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				if index+1 >= len(data) || data[index+1] != ']' {
					return nil
				}
				return &macromark_call{
					start: start,
					end:   index + 2,
					name:  string(data[start+1 : open]),
					data:  string(data[open+1 : index]),
					raw:   string(data[start : index+2]),
				}
			}
		}
	}
	return nil
}

func Macromark_parse_argument_list(data string, macro_name string) macromark_arguments {
	result := macromark_arguments{
		positional: []string{},
		attributes: map[string]string{},
		valid:      true,
	}
	if data == "" {
		return result
	}

	parts := []string{}
	start := 0
	depth := 0
	for index := 0; index < len(data); index++ {
		if data[index] == '\\' && index+1 < len(data) && strings.ContainsRune(macromark_escaped_characters, rune(data[index+1])) {
			index++
			continue
		}
		if data[index] == ',' && index+1 < len(data) && data[index+1] == ',' {
			index++
			continue
		}
		switch data[index] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, data[start:index])
				start = index + 1
			}
		}
	}
	parts = append(parts, data[start:])

	supported_attributes := map[string]bool{}
	primary_attributes := map[string]bool{}
	switch macro_name {
	case "a":
		supported_attributes = map[string]bool{"target": true, "hash": true, "title": true, "label": true}
		primary_attributes = map[string]bool{"target": true, "hash": true, "title": true, "label": true}
	case "ex", "in", "an":
		supported_attributes = map[string]bool{"target": true, "href": true, "title": true, "hash": true, "label": true}
		primary_attributes = map[string]bool{"target": true, "href": true, "title": true, "hash": true, "label": true}
	case "img":
		supported_attributes = map[string]bool{"src": true, "title": true}
		primary_attributes = map[string]bool{"src": true}
	case "th", "td":
		supported_attributes = map[string]bool{"align": true, "colspan": true, "rowspan": true, "style": true}
		primary_attributes = map[string]bool{"align": true, "colspan": true, "rowspan": true, "style": true}
	case "tr":
		supported_attributes = map[string]bool{"style": true}
		primary_attributes = map[string]bool{"style": true}
	case "table":
		supported_attributes = map[string]bool{"class": true, "style": true, "wrapper_style": true, "caption": true}
		primary_attributes = map[string]bool{"class": true, "style": true, "wrapper_style": true, "caption": true}
	case "ol":
		supported_attributes = map[string]bool{"start": true, "prenumbered": true}
		primary_attributes = map[string]bool{"start": true, "prenumbered": true}
	case "code":
		supported_attributes = map[string]bool{"lang": true, "block": true}
		primary_attributes = map[string]bool{"lang": true, "block": true}
	case "math":
		supported_attributes = map[string]bool{"display": true}
		primary_attributes = map[string]bool{"display": true}
	case "ref":
		supported_attributes = map[string]bool{"name": true}
		primary_attributes = map[string]bool{"name": true}
	case "file", "video", "audio":
		supported_attributes = map[string]bool{"label": true}
		primary_attributes = map[string]bool{"label": true}
	case "inter", "iw":
		supported_attributes = map[string]bool{"label": true}
		primary_attributes = map[string]bool{"label": true}
	case "folding", "fold":
		supported_attributes = map[string]bool{"title": true}
		primary_attributes = map[string]bool{"title": true}
	case "div":
		supported_attributes = map[string]bool{"style": true, "class": true, "tag": true}
		primary_attributes = map[string]bool{"style": true, "class": true, "tag": true}
	case "ruby":
		supported_attributes = map[string]bool{"ruby": true, "color": true}
		primary_attributes = map[string]bool{"ruby": true, "color": true}
	case "color", "bgcolor":
		supported_attributes = map[string]bool{"color": true, "dark": true}
		primary_attributes = map[string]bool{"color": true}
	case "size":
		supported_attributes = map[string]bool{"level": true}
		primary_attributes = map[string]bool{"level": true}
	case "h1", "h2", "h3", "h4", "h5", "h6":
		supported_attributes = map[string]bool{"folded": true}
		primary_attributes = map[string]bool{"folded": true}
	}

	is_named_arguments := false
	for _, raw_part := range parts[1:] {
		key, value, has_attribute := Macromark_split_attribute(Macromark_unescape_legacy_commas(raw_part))
		if !has_attribute || !supported_attributes[key] || !primary_attributes[key] {
			continue
		}
		if (macro_name == "th" || macro_name == "td") && key == "align" {
			if value != "left" && value != "center" && value != "right" {
				continue
			}
		}
		if macro_name == "ol" && key == "start" {
			start_value, err := strconv.Atoi(value)
			if err != nil || start_value < 0 {
				continue
			}
		}
		is_named_arguments = true
		break
	}

	for part_index, raw_part := range parts {
		part := Macromark_unescape_argument(Macromark_unescape_legacy_commas(raw_part))
		if part_index == 0 || !is_named_arguments {
			result.positional = append(result.positional, part)
			continue
		}
		key, value, has_attribute := Macromark_split_attribute(strings.TrimSpace(part))
		if !has_attribute || !supported_attributes[key] {
			result.positional = append(result.positional, part)
			continue
		}
		if (macro_name == "th" || macro_name == "td") && key == "align" {
			if value != "left" && value != "center" && value != "right" {
				result.positional = append(result.positional, part)
				continue
			}
		}
		if macro_name == "ol" && key == "start" {
			start_value, err := strconv.Atoi(value)
			if err != nil || start_value < 0 {
				result.positional = append(result.positional, part)
				continue
			}
		}
		if _, exists := result.attributes[key]; exists {
			result.valid = false
			continue
		}
		result.attributes[key] = value
	}
	return result
}

func Macromark_unescape_legacy_commas(data string) string {
	return strings.ReplaceAll(data, ",,", ",")
}

func Macromark_join_positional(arguments macromark_arguments) string {
	return strings.Join(arguments.positional, ",")
}

func Macromark_split_attribute(data string) (string, string, bool) {
	separator := strings.IndexByte(data, '=')
	if separator <= 0 {
		return "", "", false
	}
	key := strings.TrimSpace(data[:separator])
	if key == "" {
		return "", "", false
	}
	for index, character := range key {
		if index == 0 {
			if !unicode.IsLetter(character) && character != '_' {
				return "", "", false
			}
			continue
		}
		if !unicode.IsLetter(character) && !unicode.IsDigit(character) && character != '_' && character != '-' {
			return "", "", false
		}
	}
	return key, strings.TrimSpace(data[separator+1:]), true
}

func (class *macromark) Macromark_parse_arguments(macro_name string, data string) macromark_arguments {
	arguments := Macromark_parse_argument_list(data, macro_name)
	for index := range arguments.positional {
		arguments.positional[index] = class.Func_temp_restore(arguments.positional[index], false)
	}
	for key, value := range arguments.attributes {
		arguments.attributes[key] = class.Func_temp_restore(value, false)
	}
	return arguments
}

func Macromark_to_markdown_source(data string) string {
	return strings.TrimSpace(Macromark_to_markdown_fragment(data))
}

func Macromark_to_markdown_fragment(data string) string {
	var result strings.Builder
	for index := 0; index < len(data); {
		if data[index] == '\\' && index+1 < len(data) && strings.ContainsRune(macromark_escaped_characters, rune(data[index+1])) {
			result.WriteString(Markdown_escape_text(string(data[index+1])))
			index += 2
			continue
		}
		call := Macromark_parse_call_at(data, index)
		if call == nil {
			result.WriteString(Markdown_escape_text(string(data[index])))
			index++
			continue
		}
		converted := Macromark_call_to_markdown(*call)
		if Macromark_call_is_block(*call) && strings.HasPrefix(data[call.end:], "\n") {
			converted = strings.TrimSuffix(converted, "\n")
		}
		result.WriteString(converted)
		index = call.end
	}
	return result.String()
}

func Macromark_call_is_block(call macromark_call) bool {
	if target, ok := Macromark_macro_aliases[call.name]; ok {
		call.name = target
	}
	switch call.name {
	case "blockquote", "q", "p", "ul", "ol", "table", "hr", "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	case "code":
		return Macromark_parse_argument_list(call.data, "code").attributes["block"] == "true"
	case "math":
		return Macromark_parse_argument_list(call.data, "math").attributes["display"] == "true"
	default:
		return false
	}
}

func Macromark_call_to_markdown(call macromark_call) string {
	if target, ok := Macromark_macro_aliases[call.name]; ok {
		call.name = target
	}
	arguments := Macromark_parse_argument_list(call.data, call.name)
	if !arguments.valid {
		return Markdown_escape_text(call.raw)
	}
	body := Macromark_to_markdown_fragment(Macromark_join_positional(arguments))
	attribute := func(keys ...string) string {
		for _, key := range keys {
			if value, ok := arguments.attributes[key]; ok {
				return value
			}
		}
		return ""
	}

	switch call.name {
	case "b":
		return "**" + body + "**"
	case "i":
		return "*" + body + "*"
	case "s":
		return "~~" + body + "~~"
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return "\n" + strings.Repeat("#", int(call.name[1]-'0')) + " " + body + "\n"
	case "hr":
		return "\n---\n"
	case "p":
		return "\n\n" + body + "\n\n"
	case "br":
		return "  \n"
	case "blockquote", "q":
		return Macromark_quote_to_markdown(body)
	case "a", "ex", "in", "an":
		target, label, hash := Macromark_link_arguments(arguments, call.name)
		if target == "" {
			return Markdown_escape_text(call.raw)
		}
		if call.name == "an" && !strings.HasPrefix(target, "#") {
			target = "#" + target
		}
		destination := target + hash
		return "[" + label + "](<" + Markdown_escape_destination(destination) + ">" + Markdown_title_suffix(attribute("title")) + ")"
	case "img":
		source := attribute("src")
		alt := body
		if source == "" && len(arguments.positional) > 1 {
			source = arguments.positional[0]
			alt = strings.Join(arguments.positional[1:], ",")
		}
		if source == "" {
			return Markdown_escape_text(call.raw)
		}
		return "![" + Markdown_escape_text(alt) + "](<" + Markdown_escape_destination(source) + ">" + Markdown_title_suffix(attribute("title")) + ")"
	case "code":
		code_data := Macromark_join_positional(arguments)
		return Macromark_code_to_markdown(code_data, attribute("lang"), attribute("block") == "true")
	case "math":
		expression := strings.ReplaceAll(Macromark_join_positional(arguments), "$", `\$`)
		if attribute("display") == "true" {
			return "\n$$\n" + expression + "\n$$\n"
		}
		return "$" + expression + "$"
	case "ul", "ol":
		return Macromark_list_to_markdown(call.name, call.data, arguments)
	case "table":
		return Macromark_table_to_markdown(call.data)
	case "toc", "u", "sup", "sub", "nowiki":
		return call.raw
	default:
		return call.raw
	}
}

func Macromark_link_arguments(arguments macromark_arguments, macro_name string) (string, string, string) {
	target, has_target := arguments.attributes["target"]
	if !has_target {
		target, has_target = arguments.attributes["href"]
	}
	hash_attribute := arguments.attributes["hash"]
	if has_target {
		label := ""
		if len(arguments.positional) > 0 {
			label = Macromark_to_markdown_fragment(arguments.positional[0])
		}
		if label == "" {
			label = Macromark_to_markdown_fragment(arguments.attributes["label"])
		}
		if label == "" {
			label = Markdown_escape_text(target)
		}
		return target, label, hash_attribute
	}
	if len(arguments.positional) == 0 {
		return "", "", ""
	}
	target = arguments.positional[0]
	label := target
	if len(arguments.positional) > 1 {
		label = Macromark_to_markdown_fragment(arguments.positional[1])
	} else if attribute_label := arguments.attributes["label"]; attribute_label != "" {
		label = Macromark_to_markdown_fragment(attribute_label)
	}
	hash := hash_attribute
	if hash == "" && len(arguments.positional) > 2 {
		hash = strings.Join(arguments.positional[2:], ",")
	}
	if macro_name == "an" {
		label = target
		if len(arguments.positional) > 1 {
			label = Macromark_to_markdown_fragment(arguments.positional[1])
		}
	}
	return target, label, hash
}

func Macromark_table_to_markdown(data string) string {
	type table_cell struct {
		text  string
		align string
	}

	rows := [][]table_cell{}
	for index := 0; index < len(data); {
		row_call := Macromark_parse_call_at(data, index)
		if row_call == nil {
			index++
			continue
		}
		if row_call.name == "tr" {
			row := []table_cell{}
			for cell_index := 0; cell_index < len(row_call.data); {
				cell_call := Macromark_parse_call_at(row_call.data, cell_index)
				if cell_call == nil {
					cell_index++
					continue
				}
				if cell_call.name == "th" || cell_call.name == "td" {
					cell_arguments := Macromark_parse_argument_list(cell_call.data, cell_call.name)
					cell_text := Macromark_to_markdown_fragment(Macromark_join_positional(cell_arguments))
					row = append(row, table_cell{text: cell_text, align: cell_arguments.attributes["align"]})
				}
				cell_index = cell_call.end
			}
			if len(row) > 0 {
				rows = append(rows, row)
			}
		}
		index = row_call.end
	}
	if len(rows) == 0 {
		return ""
	}

	column_count := 0
	for _, row := range rows {
		if len(row) > column_count {
			column_count = len(row)
		}
	}
	var result strings.Builder
	result.WriteByte('\n')
	for row_index, row := range rows {
		result.WriteString("| ")
		for column_index := 0; column_index < column_count; column_index++ {
			if column_index > 0 {
				result.WriteString(" | ")
			}
			if column_index < len(row) {
				result.WriteString(row[column_index].text)
			}
		}
		result.WriteString(" |\n")
		if row_index == 0 {
			result.WriteString("| ")
			for column_index := 0; column_index < column_count; column_index++ {
				if column_index > 0 {
					result.WriteString(" | ")
				}
				align := ""
				if column_index < len(row) {
					align = row[column_index].align
				}
				switch align {
				case "left":
					result.WriteString(":---")
				case "center":
					result.WriteString(":---:")
				case "right":
					result.WriteString("---:")
				default:
					result.WriteString("---")
				}
			}
			result.WriteString(" |\n")
		}
	}
	return result.String()
}

func Macromark_quote_to_markdown(data string) string {
	lines := strings.Split(strings.Trim(data, "\n"), "\n")
	for index := range lines {
		lines[index] = "> " + lines[index]
	}
	return "\n" + strings.Join(lines, "\n") + "\n"
}

func Macromark_code_to_markdown(data string, language string, block bool) string {
	if !block {
		fence := "`"
		for strings.Contains(data, fence) {
			fence += "`"
		}
		return fence + data + fence
	}
	fence := "```"
	for strings.Contains(data, fence) {
		fence += "`"
	}
	return "\n" + fence + language + "\n" + data + "\n" + fence + "\n"
}

func Macromark_list_item_to_markdown(data string) string {
	starts_with_block := strings.HasPrefix(data, "\n")
	data = strings.Trim(data, "\n")
	if data == "" {
		return ""
	}
	lines := strings.Split(data, "\n")
	if starts_with_block {
		for index := range lines {
			lines[index] = "  " + lines[index]
		}
		return "\n" + strings.Join(lines, "\n")
	}
	for index := 1; index < len(lines); index++ {
		if lines[index] != "" {
			lines[index] = "  " + lines[index]
		}
	}
	return strings.Join(lines, "\n")
}

func Macromark_list_to_markdown(macro_name string, raw_data string, arguments macromark_arguments) string {
	start := 1
	if macro_name == "ol" {
		if parsed_start, err := strconv.Atoi(arguments.attributes["start"]); err == nil && parsed_start >= 0 {
			start = parsed_start
		}
	}
	var result strings.Builder
	for index := 0; index < len(raw_data); {
		call := Macromark_parse_call_at(raw_data, index)
		if call == nil {
			index++
			continue
		}
		if call.name == "li" {
			item_arguments := Macromark_parse_argument_list(call.data, "li")
			item := Macromark_to_markdown_fragment(Macromark_join_positional(item_arguments))
			item = Macromark_list_item_to_markdown(item)
			if macro_name == "ol" {
				result.WriteString(strconv.Itoa(start) + ". ")
				start++
			} else {
				result.WriteString("- ")
			}
			result.WriteString(item)
			result.WriteByte('\n')
		}
		index = call.end
	}
	if result.Len() == 0 && len(arguments.positional) > 0 {
		return Macromark_to_markdown_fragment(Macromark_join_positional(arguments))
	}
	return "\n" + result.String()
}

func Markdown_escape_text(data string) string {
	var result strings.Builder
	result.Grow(len(data))
	for index := 0; index < len(data); index++ {
		character := data[index]
		if strings.ContainsRune("\\`*_{}[]()#+-.!<>~|", rune(character)) {
			result.WriteByte('\\')
		}
		result.WriteByte(character)
	}
	return result.String()
}

func Markdown_escape_destination(data string) string {
	return strings.ReplaceAll(data, ">", "%3E")
}

func Markdown_title_suffix(title string) string {
	if title == "" {
		return ""
	}
	return " \"" + Markdown_escape_title(title) + "\""
}

func Markdown_escape_title(data string) string {
	data = strings.ReplaceAll(data, "\\", "\\\\")
	return strings.ReplaceAll(data, "\"", "\\\"")
}
