package namumark

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"opennamu/route/tool"
	"opennamu/route/tool/markup/macro"
	"opennamu/route/tool/markup/shared"
)

type namu_inline_parser struct {
	darkmode         string
	link_scan_budget int
	link_scan_active bool
}

var namu_ast_heading_regex = regexp.MustCompile(`^(={1,6})\s*(.*?)\s*(={1,6})\s*$`)
var namu_ast_rule_regex = regexp.MustCompile(`^\s*-{4,9}\s*$`)

func Namu_ast_category_line(line string) ([]namu_category_name, string, bool) {
	rest := strings.TrimSpace(line)
	names := []namu_category_name{}
	gap := ""
	for strings.HasPrefix(rest, "[[") {
		end := strings.Index(rest, "]]")
		if end < 0 {
			return nil, "", false
		}
		inner := strings.TrimSpace(rest[2:end])
		lower := strings.ToLower(inner)
		prefix := ""
		if strings.HasPrefix(lower, "분류:") {
			prefix = inner[:len("분류:")]
		} else if strings.HasPrefix(lower, "category:") {
			prefix = inner[:len("category:")]
		} else {
			return nil, "", false
		}
		for _, name := range strings.Split(inner[len(prefix):], "|") {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			entry := namu_category_name{name: name}

			if strings.HasSuffix(strings.ToLower(entry.name), "#blur") {
				entry.name = entry.name[:len(entry.name)-len("#blur")]
				entry.blur = true
			}
			names = append(names, entry)
		}
		rest = rest[end+2:]
		trimmed := strings.TrimSpace(rest)
		if trimmed == "" {
			break
		}

		if strings.HasPrefix(trimmed, "[[") {
			gap += rest[:len(rest)-len(trimmed)]
		}
		rest = trimmed
	}
	if len(names) == 0 || strings.TrimSpace(rest) != "" {
		return nil, "", false
	}
	return names, gap, true
}

var namu_ast_quote_regex = regexp.MustCompile(`^\s*(>+)\s?(.*)$`)
var namu_ast_number_regex = regexp.MustCompile(`^[0-9]+$`)

func (class *namu_ast) Parse_inlines(data string) []namu_inline {
	class.inlines.darkmode = class.Get_render_setting("main_css_darkmode")
	return class.inlines.Parse(data)
}

func (parser *namu_inline_parser) Parse(data string) []namu_inline {
	budget_owner := !parser.link_scan_active
	if budget_owner {
		parser.link_scan_active = true
		parser.link_scan_budget = len(data)*32 + 64*1024
		defer func() {
			parser.link_scan_budget = 0
			parser.link_scan_active = false
		}()
	}
	result := []namu_inline{}
	text := strings.Builder{}
	flush := func() {
		if text.Len() > 0 {
			result = append(result, &namu_text{value: text.String()})
			text.Reset()
		}
	}
	for index := 0; index < len(data); {
		rest := data[index:]
		if strings.HasPrefix(rest, "\x02") {
			if end := Namu_ast_raw_html_end(rest, 0); end >= 0 {
				flush()

				source := strings.ReplaceAll(rest[1:end], "\x04", "\n")
				result = append(result, &namu_inline_html{source: source})
				index += end + 1
				continue
			}
		}
		if data[index] == '\\' && index+1 < len(data) {

			if data[index+1] == '\\' {
				text.WriteString(`\`)
				index += 2
				continue
			}
			_, size := utf8.DecodeRuneInString(data[index+1:])
			text.WriteString(data[index+1 : index+1+size])
			index += 1 + size
			continue
		}
		if rest[0] == '{' {

			brace_run := 0
			for brace_run < len(rest) && rest[brace_run] == '{' {
				brace_run++
			}
			if brace_run == 4 || brace_run == 5 {
				text.WriteString(rest[:brace_run-3])
				index += brace_run - 3
				continue
			}
		}
		if strings.HasPrefix(rest, "{{{") {
			end := Namu_middle_end(rest[3:])
			if Namu_middle_style_header(rest[3:]) {
				if escaped_end := Namu_middle_end_escaped(rest[3:]); escaped_end != end {
					end = escaped_end
				}
			}

			if end >= 0 && (!strings.Contains(rest[3:3+end], "\n") || Namu_inline_multiline_shebang(rest[3:3+end])) {
				inner := rest[3 : 3+end]
				name := inner
				body := ""
				if space := strings.IndexAny(inner, " \t"); space >= 0 {
					name = inner[:space]
					body = strings.TrimPrefix(inner[space+1:], " ")
				}
				if style, style_body, ok := Namumark_middle_size_style(strings.ToLower(strings.TrimSpace(name)), body); ok {
					flush()
					result = append(result, &namu_inline_style{style: style, inlines: parser.Parse(style_body)})
					index += 3 + end + 3
					continue
				}
				if style, style_body, ok := Namumark_middle_color_style(strings.ToLower(strings.TrimSpace(name)), body, parser.darkmode); ok {
					flush()
					result = append(result, &namu_inline_style{style: style, inlines: parser.Parse(style_body)})
					index += 3 + end + 3
					continue
				}
				flush()
				if strings.HasPrefix(inner, "\\") && len(inner) > 1 {

					result = append(result, &namu_text{value: inner})
					index += 3 + end + 3
					continue
				}
				if strings.Contains(inner, "{{{") && !(strings.HasPrefix(inner, "#!") && strings.Contains(inner, "\n")) {

					result = append(result, &namu_text{value: inner})
				} else if strings.HasPrefix(inner, "#!") {
					kind, attrs := Parse_namu_middle_header("{{{" + inner)
					switch {
					case kind == "html":

						result = append(result, &namu_inline_literal{kind: kind, attrs: attrs, raw: attrs})
					case kind == "if" || kind == "dark" || kind == "white" || kind == "folding":

						raw_header := rest[3 : 3+end]
						header_line := raw_header
						body_raw := ""
						if newline := strings.IndexByte(raw_header, '\n'); newline >= 0 {
							header_line = raw_header[:newline]
							body_raw = raw_header[newline+1:]
						}
						inline_kind, inline_attrs := Parse_namu_middle_header("{{{" + header_line)
						result = append(result, &namu_inline_literal{kind: inline_kind, attrs: inline_attrs, raw: body_raw})
					case kind == "wiki":

						raw_header := rest[3 : 3+end]
						header_line := raw_header
						body_raw := ""
						if newline := strings.IndexByte(raw_header, '\n'); newline >= 0 {
							header_line = raw_header[:newline]
							body_raw = raw_header[newline+1:]
						}
						if body_raw != "" {
							_, wiki_attrs := Parse_namu_middle_header("{{{" + header_line)
							result = append(result, &namu_inline_literal{kind: "wiki", attrs: wiki_attrs, raw: body_raw})
							break
						}

						style, class_value, tag_value, rest := Namu_ast_split_style(attrs, parser.darkmode)
						tag := "div"
						if tag_value != "" && shared.Namumark_wiki_tag_allowed(tag_value) {
							tag = tag_value
						}
						class_attribute := ""
						if class_value != "" {
							class_attribute = ` class="` + shared.Namumark_html_escape(class_value) + `"`
						}
						result = append(result, &namu_inline_html{source: "<" + tag + class_attribute + ` style="` + shared.Namumark_html_escape(shared.Namumark_middle_style(style)) + `">`})
						result = append(result, parser.Parse(rest)...)
						result = append(result, &namu_inline_html{source: "</" + tag + ">"})
					default:

						result = append(result, &namu_inline_code{value: inner})
					}
				} else {
					result = append(result, &namu_inline_code{value: inner})
				}
				index += 3 + end + 3
				continue
			}
			if end >= 0 && strings.Contains(rest[3:3+end], "\n") && !strings.HasPrefix(rest[3:3+end], "#!") {
				inner := rest[3 : 3+end]
				name := inner
				body := ""

				cut := strings.IndexAny(inner, " \t\n")
				if cut >= 0 {
					name = inner[:cut]
					if inner[cut] == '\n' {
						body = inner[cut+1:]
					} else {
						body = strings.TrimPrefix(inner[cut+1:], " ")
					}
				}
				if style, style_body, ok := Namumark_middle_size_style(strings.ToLower(strings.TrimSpace(name)), body); ok {
					flush()
					result = append(result, &namu_inline_style{style: style, raw: style_body})
					index += 3 + end + 3
					continue
				}
				if style, style_body, ok := Namumark_middle_color_style(strings.ToLower(strings.TrimSpace(name)), body, parser.darkmode); ok {
					flush()
					result = append(result, &namu_inline_style{style: style, raw: style_body})
					index += 3 + end + 3
					continue
				}
			}
			if end >= 0 && strings.HasPrefix(rest[3:3+end], "#!") {
				inner := rest[3 : 3+end]
				if line_end := strings.IndexByte(inner, '\n'); line_end >= 0 {
					kind, attrs := Parse_namu_middle_header("{{{" + inner[:line_end])
					flush()
					result = append(result, &namu_inline_literal{kind: kind, attrs: attrs, raw: inner[line_end+1:]})
					index += 3 + end + 3
					continue
				}
			}
		}
		if parser.link_scan_budget > 0 && strings.HasPrefix(rest, "[[") {
			if node, length := parser.Parse_link(rest); node != nil {
				flush()
				result = append(result, node)
				index += length
				continue
			}
		}
		if strings.HasPrefix(rest, "[*") {

			if end := Namu_footnote_end_with_budget(rest, &parser.link_scan_budget); end >= 2 && (end == 2 || strings.TrimSpace(rest[2:end]) != "") {
				flush()

				raw_body := rest[2:end]
				name := ""
				body := raw_body
				if strings.HasPrefix(raw_body, " ") {
					body = strings.TrimPrefix(raw_body, " ")
				} else if space := strings.IndexByte(raw_body, ' '); space > 0 {
					name = strings.TrimSpace(raw_body[:space])
					body = raw_body[space+1:]
				} else {
					name = strings.TrimSpace(raw_body)
					body = ""
				}
				result = append(result, &namu_footnote{name: name, body: body, source: rest[:end+1]})
				index += end + 1
				continue
			}
		}
		if strings.HasPrefix(rest, "'''") {

			if end := Namu_ast_closing_quote_run_with_budget(rest[3:], 3, &parser.link_scan_budget); end > 0 {
				flush()
				inner := rest[3 : 3+end]
				result = append(result, &namu_emphasis{kind: "bold", inlines: parser.Parse(inner)})
				index += 3 + end + 3
				continue
			}
		}
		if strings.HasPrefix(rest, "''") {
			if end := Namu_ast_closing_italic_with_budget(rest[2:], &parser.link_scan_budget); end > 0 {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "italic", inlines: parser.Parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, "--") {

			if end := Namu_ast_closing_marker_with_budget(rest[2:], "--", &parser.link_scan_budget); end > 0 {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "strike", inlines: parser.Parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, "~~") {
			if end := Namu_ast_closing_marker_with_budget(rest[2:], "~~", &parser.link_scan_budget); end >= 0 {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "strike", inlines: parser.Parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, "__") {
			if end := Namu_ast_closing_marker_with_budget(rest[2:], "__", &parser.link_scan_budget); end >= 0 {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "underline", inlines: parser.Parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, "^^^") {
			if end := Namu_ast_closing_marker_with_budget(rest[3:], "^^^", &parser.link_scan_budget); end >= 0 && !strings.HasPrefix(rest[3:], "^") {
				flush()
				inner := rest[3 : 3+end]
				result = append(result, &namu_emphasis{kind: "sup", inlines: parser.Parse(inner)})
				index += 3 + end + 3
				continue
			}
		}
		if strings.HasPrefix(rest, "^^") {
			if end := Namu_ast_closing_marker(rest[2:], "^^"); end >= 0 && !strings.HasPrefix(rest[2:], "^") {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "sup", inlines: parser.Parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, ",,,") {
			if end := Namu_ast_closing_marker(rest[3:], ",,,"); end >= 0 && !strings.HasPrefix(rest[3:], ",") {
				flush()
				inner := rest[3 : 3+end]
				result = append(result, &namu_emphasis{kind: "sub", inlines: parser.Parse(inner)})
				index += 3 + end + 3
				continue
			}
		}
		if strings.HasPrefix(rest, ",,") {
			if end := Namu_ast_closing_marker(rest[2:], ",,"); end >= 0 && !strings.HasPrefix(rest[2:], ",") {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "sub", inlines: parser.Parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, "<math>") {
			if end := strings.Index(rest[len("<math>"):], "</math>"); end >= 0 && strings.TrimSpace(rest[len("<math>"):len("<math>")+end]) != "" {
				flush()
				expression := strings.TrimSpace(strings.ReplaceAll(rest[len("<math>"):len("<math>")+end], "\n", " "))
				result = append(result, &namu_inline_macro{source: "[math(" + macro.Macromark_escape_argument(tool.HTML_escape(expression)) + ")]"})
				index += len("<math>") + end + len("</math>")
				continue
			}
		}
		if parser.link_scan_budget > 0 && data[index] == '[' {
			if end := parser.Find_macro_end(rest); end > 0 && Namu_ast_is_macro(rest[:end]) {
				flush()
				result = append(result, &namu_inline_macro{source: rest[:end]})
				index += end
				continue
			}
		}
		text.WriteByte(data[index])
		index++
	}
	flush()
	return result
}

func Namu_middle_end(data string) int {
	return Namu_middle_end_with_budget(data, nil)
}

func Namu_middle_end_with_budget(data string, budget *int) int {
	depth := 0
	for index := 0; index+2 < len(data)+2; index++ {
		if budget != nil {
			if *budget <= 0 {
				return -1
			}
			*budget--
		}
		if index+3 <= len(data) && strings.HasPrefix(data[index:], "{{{") {
			depth++
			index += 2
			continue
		}
		if index+3 <= len(data) && strings.HasPrefix(data[index:], "}}}") {
			if depth == 0 {
				return index
			}
			depth--
			index += 2
		}
	}
	return -1
}

func Namu_ast_is_literal_block(line string) bool {
	if !strings.HasPrefix(line, "{{{") || strings.HasPrefix(line, "{{{#!") {
		return false
	}
	return Namu_middle_end(line[3:]) < 0
}

func Namu_ast_is_style_middle(line string) bool {
	if !strings.HasPrefix(line, "{{{") {
		return false
	}
	rest := line[3:]
	name := rest
	if space := strings.IndexAny(rest, " \t\n"); space >= 0 {
		name = rest[:space]
	}
	lower_name := strings.ToLower(name)
	if _, ok := map[string]bool{
		"+5": true, "+4": true, "+3": true, "+2": true, "+1": true,
		"-1": true, "-2": true, "-3": true, "-4": true, "-5": true,
	}[lower_name]; ok {
		return true
	}
	return strings.HasPrefix(lower_name, "#") || strings.HasPrefix(lower_name, "@")
}

func Namu_literal_line_split(line string, depth int) (string, string, int, bool) {
	for index := 0; index < len(line); index++ {
		if strings.HasPrefix(line[index:], "{{{") {
			depth++
			index += 2
			continue
		}
		if strings.HasPrefix(line[index:], "}}}") {
			depth--
			if depth <= 0 {
				return line[:index], line[index+3:], 0, true
			}
			index += 2
		}
	}
	return line, "", depth, false
}

func Namu_footnote_end(data string) int {
	return Namu_footnote_end_with_budget(data, nil)
}

func Namu_footnote_end_with_budget(data string, budget *int) int {
	spend := func() bool {
		if budget == nil {
			return true
		}
		if *budget <= 0 {
			return false
		}
		*budget--
		return true
	}
	for index := 2; index < len(data); index++ {
		if !spend() {
			return -1
		}
		if strings.HasPrefix(data[index:], "[[") {
			if end := Namu_ast_link_end_with_budget(data[index:], budget); end >= 0 {
				index += end + 1
				continue
			}

			index++
			continue
		}
		if data[index] == '[' {
			depth := 0
			for ; index < len(data); index++ {
				if !spend() {
					return -1
				}
				if data[index] == '[' {
					depth++
				}
				if data[index] == ']' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
			continue
		}
		if data[index] == ']' {
			return index
		}
	}
	return -1
}

func Namu_ast_is_macro(raw string) bool {
	if len(raw) < 3 || raw[0] != '[' || raw[len(raw)-1] != ']' {
		return false
	}
	inner := strings.TrimSpace(raw[1 : len(raw)-1])
	if inner == "" {
		return false
	}
	lower := strings.ToLower(inner)
	name := lower
	if open := strings.IndexByte(lower, '('); open >= 0 {
		name = strings.TrimSpace(lower[:open])
	}
	return namu_ast_known_macro[name]
}

var namu_ast_known_macro = map[string]bool{
	"br": true, "clearfix": true, "date": true, "datetime": true,
	"pagecount": true, "toc": true, "목차": true, "tableofcontents": true,
	"각주": true, "footnote": true,
	"youtube": true, "nicovideo": true, "navertv": true, "kakaotv": true,
	"vimeo": true, "instagram": true, "twitter": true, "x": true, "tiktok": true,
	"facebook": true, "audio": true, "video": true, "joke": true,
	"anchor": true, "comment": true, "age": true, "dday": true,
	"dmonth": true, "dyear": true, "timeif": true, "ruby": true, "username": true,
	"category_count": true, "lastedit": true, "math": true, "include": true,
	"vote": true,
}

func (parser *namu_inline_parser) Find_macro_end(data string) int {
	if !strings.HasPrefix(data, "[") {
		return 0
	}
	depth := 0
	for index := 0; index < len(data); index++ {
		if parser.link_scan_budget <= 0 {
			return 0
		}
		parser.link_scan_budget--
		switch data[index] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return index + 1
			}
		}
	}
	return 0
}

func (parser *namu_inline_parser) Parse_link(data string) (namu_inline, int) {
	end := Namu_ast_link_end_with_budget(data, &parser.link_scan_budget)
	if end < 0 {
		return nil, 0
	}
	body := data[2:end]
	target := body
	label := ""
	has_label := false
	if pipe := Namu_ast_label_pipe(body); pipe >= 0 {
		target = body[:pipe]
		label = body[pipe+1:]
		has_label = true
	}

	target = strings.TrimSpace(target)
	if target == "" {
		return nil, 0
	}
	trimmed_body := strings.TrimSpace(body)
	lower_body := strings.ToLower(trimmed_body)
	if strings.HasPrefix(lower_body, "분류:") || strings.HasPrefix(lower_body, "category:") {
		name := strings.TrimPrefix(trimmed_body, ":")
		ascii := strings.HasPrefix(strings.ToLower(name), "category:")
		name = strings.TrimPrefix(name, "분류:")
		if len(name) >= len("category:") && strings.EqualFold(name[:len("category:")], "category:") {
			name = name[len("category:"):]
		}
		name = strings.TrimSpace(name)
		entry := namu_inline_category{name: name, ascii: ascii}
		if strings.HasSuffix(strings.ToLower(entry.name), "#blur") {
			entry.name = entry.name[:len(entry.name)-len("#blur")]
			entry.blur = true
		}
		return &entry, end + 2
	}
	label = Namu_ast_trim_label_colon(label)
	if lower := strings.ToLower(target); strings.HasPrefix(lower, "파일:") || strings.HasPrefix(lower, "file:") ||
		strings.HasPrefix(lower, "out:") || strings.HasPrefix(lower, "외부:") {
		node := &namu_file{target: Namu_ast_unescape_backslashes(target), hasLab: has_label}
		if has_label {
			node.label = parser.Parse(label)
		}
		return node, end + 2
	}

	escaped_target := target
	if strings.HasPrefix(escaped_target, "#") {
		anchor_target := Namu_ast_unescape_backslashes(escaped_target)
		return &namu_link{anchorLink: true, target: anchor_target, rawTarget: anchor_target, hasLabel: has_label, label: parser.Parse(label)}, end + 2
	}
	main_target, anchor := Namu_ast_split_anchor_escaped(escaped_target)
	target = Namu_ast_unescape_backslashes(main_target)
	raw_target := Namu_ast_unescape_backslashes(escaped_target)
	node := &namu_link{target: target, rawTarget: raw_target, anchor: anchor, hasLabel: has_label}
	node.external = shared.Namumark_is_external_link(main_target)
	if has_label {
		node.label = parser.Parse(label)
	}
	return node, end + 2
}

func (class *namu_ast) Parse_document(data string) *namu_document {
	document := &namu_document{}
	lines := strings.Split(data, "\n")
	index := 0

	pending_join := false
	append_blocks := func(blocks []namu_node) {
		if pending_join && len(blocks) > 0 {
			blocks[0] = &namu_joined{block: blocks[0]}
			pending_join = false
		}
		document.blocks = append(document.blocks, blocks...)
	}
	for index < len(lines) {
		line := lines[index]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {

			document.blocks = append(document.blocks, &namu_raw_block{source: strings.TrimSuffix(line, "\r")})
			index++
			continue
		}
		if Namu_ast_is_literal_block(trimmed) && !Namu_ast_is_style_middle(trimmed) {

			suffix := ""
			join_next := false
			body, tail, depth, closed := Namu_literal_line_split(strings.TrimPrefix(trimmed, "{{{"), 1)
			index++
			for !closed && index < len(lines) {
				text, next_tail, next_depth, line_closed := Namu_literal_line_split(lines[index], depth)
				depth = next_depth
				if line_closed {
					body += "\n" + text
					tail = next_tail
					closed = true
					if tail == "" {
						index++
					} else if strings.TrimSpace(tail) == "" {

						suffix = tail
						index++
					} else {
						lines[index] = tail
						join_next = true
					}
					break
				}
				body += "\n" + text
				index++
			}
			append_blocks([]namu_node{&namu_literal{kind: "plain", raw: body, suffix: suffix}})
			if join_next {
				pending_join = true
			}
			continue
		}

		inline_shebang := false
		if strings.HasPrefix(trimmed, "{{{#!") {
			if _, tail, _, closed := Namu_literal_line_split(strings.TrimPrefix(trimmed, "{{{"), 1); closed && strings.TrimSpace(tail) != "" {
				inline_shebang = true
			}
		}
		if strings.HasPrefix(trimmed, "{{{#!") && !inline_shebang {
			header, header_tail, depth, closed := Namu_literal_line_split(strings.TrimPrefix(trimmed, "{{{"), 1)
			kind, attrs := Parse_namu_middle_header("{{{" + header)
			suffix := ""
			join_next := false
			body := ""

			body_same_line := closed
			if closed && header_tail != "" {
				body = header_tail
			}
			index++
			for !closed && index < len(lines) {
				text, next_tail, next_depth, line_closed := Namu_literal_line_split(lines[index], depth)
				depth = next_depth
				if line_closed {
					body += text
					closed = true
					if next_tail == "" {
						index++
					} else if strings.TrimSpace(next_tail) == "" {
						suffix = next_tail
						index++
					} else {
						lines[index] = next_tail
						join_next = true
					}
					break
				}
				body += text + "\n"
				index++
			}
			node := &namu_literal{kind: kind, attrs: strings.TrimSpace(attrs), raw: body, suffix: suffix}
			node.source = "{{{" + header
			if body != "" {
				node.source += "\n" + strings.TrimSuffix(body, "\n")
			}
			node.source += "}}}"
			switch kind {
			case "if", "dark", "white":

				class.folding_depth++
				node.blocks = class.Parse_document(node.raw).blocks
				class.folding_depth--
			case "syntax":

			case "wiki", "folding":

				if kind == "wiki" {
					style, class_value, tag_value, remainder := Namu_ast_split_style(node.attrs, class.Get_render_setting("main_css_darkmode"))
					node.attrs = style

					node.class, node.tag = class_value, tag_value
					if remainder != "" {
						node.raw = remainder + "\n" + node.raw
					}
				}
				class.folding_depth++
				node.blocks = class.Parse_document(node.raw).blocks
				class.folding_depth--
			default:
				if node.attrs != "" {
					if body_same_line {
						node.raw = node.attrs + node.raw
					} else if node.raw != "" || !closed {
						node.raw = node.attrs + "\n" + node.raw
					} else {
						node.raw = node.attrs
					}
					node.attrs = ""
				}
			}
			append_blocks([]namu_node{node})
			if join_next {
				pending_join = true
			}
			continue
		}
		if strings.HasPrefix(line, "##") && len(line) > 2 {

			index++
			continue
		}
		if heading, ok := Parse_namu_ast_heading(line); ok && class.quote_depth == 0 {
			heading.inline = class.Parse_inlines(heading.raw)
			append_blocks([]namu_node{heading})
			index++
			continue
		}
		if namu_ast_rule_regex.MatchString(line) {
			append_blocks([]namu_node{&namu_rule{}})
			index++
			continue
		}
		if names, gap, ok := Namu_ast_category_line(line); ok {
			append_blocks([]namu_node{&namu_category{names: names, gap: gap}})
			index++
			continue
		}
		if match := namu_ast_quote_regex.FindStringSubmatch(line); len(match) == 3 {
			quote := &namu_quote{}
			quote_lines := []string{}
			for index < len(lines) {
				if len(namu_ast_quote_regex.FindStringSubmatch(lines[index])) != 3 {
					break
				}

				quote_line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[index]), ">"))
				index++
				quote_lines = append(quote_lines, quote_line)

				depth := Namu_ast_brace_delta(quote_line)
				for depth > 0 && index < len(lines) {
					continuation := strings.TrimSuffix(lines[index], "\r")
					depth += Namu_ast_brace_delta(continuation)
					quote_lines = append(quote_lines, continuation)
					index++
				}
			}

			class.quote_depth++
			quote.blocks = class.Parse_document(strings.Join(quote_lines, "\n")).blocks
			class.quote_depth--

			if index < len(lines) && strings.TrimSpace(lines[index]) == "" {
				next_content := index + 1
				for next_content < len(lines) && strings.TrimSpace(lines[next_content]) == "" {
					next_content++
				}
				if next_content >= len(lines) || !namumark_list_regex.MatchString(lines[next_content]) {

					quote.suffix = "<br>"
					index++
				}
			}
			append_blocks([]namu_node{quote})
			continue
		}
		caption_only_table := false
		if caption, ok := Namu_ast_table_caption_only(trimmed); ok && caption != "" && index+1 < len(lines) {
			next_line := strings.TrimLeft(strings.TrimSuffix(lines[index+1], "\r"), " \t")
			caption_only_table = strings.HasPrefix(next_line, "||")
		}
		if Namu_ast_is_table_start(trimmed) || caption_only_table {
			table := &namu_table{}
			first_row := true
			for index < len(lines) {

				row_line := strings.TrimLeft(strings.TrimSuffix(lines[index], "\r"), " \t")
				if first_row {
					if caption, rest, ok := Namu_ast_table_caption(row_line); ok {
						table.caption = caption
						if strings.TrimSpace(rest) == "" {
							index++
							continue
						}
						row_line = rest
					} else if caption, ok := Namu_ast_table_caption_only(row_line); ok {
						table.caption = caption
						index++
						continue
					}
				}
				if !strings.HasPrefix(row_line, "||") {
					break
				}

				row_open := !Namu_ast_row_closed(row_line)
				if strings.TrimSpace(row_line) == "||" && index+1 < len(lines) &&
					!strings.HasPrefix(strings.TrimSpace(lines[index+1]), "||") {

					row_open = true
				}
				for row_open && index+1 < len(lines) {
					index++
					row_line += "\n" + strings.TrimSuffix(lines[index], "\r")
					row_open = !Namu_ast_row_closed(row_line)
				}
				table.rows = append(table.rows, class.Parse_table_row(row_line))

				class.Apply_table_options(table, row_line)
				first_row = false
				index++
			}
			append_blocks([]namu_node{table})
			continue
		}
		list_allowed := namumark_list_regex.MatchString(line)

		list_text_line := false
		if list_allowed {
			list_start := index
			list := &namu_list{ordered: false}
			for index < len(lines) {
				match := namumark_list_regex.FindStringSubmatch(lines[index])
				if len(match) != 4 {
					break
				}
				line_ordered := !strings.HasPrefix(match[2], "*")
				if len(list.items) > 0 && line_ordered != list.ordered {
					break
				}
				list.ordered = line_ordered
				if list.kind == "" {
					marker := strings.TrimSuffix(match[2], ".")
					if hash := strings.IndexByte(marker, '#'); hash >= 0 {
						marker = marker[:hash]
					}
					if marker != "" {
						list.kind = marker[:1]
					}
				}
				body := match[3]
				index++
				start := 0
				marker_value := strings.TrimSuffix(match[2], ".")
				if hash := strings.IndexByte(marker_value, '#'); hash >= 0 {
					start = Namu_ast_int(marker_value[hash+1:])
				}
				if start < 1 {
					start = 1
				}
				list.items = append(list.items, namu_list_item{
					depth:   len(match[1]),
					kind:    marker_value[:1],
					start:   start,
					inlines: class.Parse_list_item_body(body, lines, &index),
				})
			}

			if !list.ordered || len(list.items) >= 2 {
				append_blocks([]namu_node{list})
				continue
			}
			index = list_start
			list_text_line = true
		}

		paragraph := []string{}
		paragraph_depth := 0
		for index < len(lines) {
			text_line := lines[index]
			text_trimmed := strings.TrimSpace(text_line)
			if text_trimmed == "" && paragraph_depth <= 0 {
				break
			}
			if paragraph_depth <= 0 {
				first_inline_shebang := inline_shebang && len(paragraph) == 0
				if (strings.HasPrefix(text_trimmed, "{{{#!") && !first_inline_shebang) ||
					(Namu_ast_is_literal_block(text_trimmed) && !Namu_ast_is_style_middle(text_trimmed)) || strings.HasPrefix(text_trimmed, "||") ||
					(namu_ast_heading_regex.MatchString(text_line) && class.quote_depth == 0) || namu_ast_rule_regex.MatchString(text_line) ||
					strings.HasPrefix(text_trimmed, ">") || (strings.HasPrefix(text_line, "##") && len(text_line) > 2) {
					break
				}
				if namumark_list_regex.MatchString(text_line) && !(list_text_line && len(paragraph) == 0) {
					break
				}
			}
			if len(paragraph) > 0 {
				paragraph_depth += Namu_ast_brace_delta(text_line)
				if paragraph_depth < 0 {
					paragraph_depth = 0
				}
			} else {
				paragraph_depth = Namu_ast_brace_delta(text_line)
				if paragraph_depth < 0 {
					paragraph_depth = 0
				}
			}
			paragraph = append(paragraph, text_line)
			index++
		}
		if len(paragraph) == 0 {
			index++
			continue
		}
		append_blocks([]namu_node{&namu_paragraph{
			inlines: class.Parse_inlines(strings.Join(paragraph, "\n")),
			raw:     strings.Join(paragraph, "\n"),
		}})
	}
	return document
}

func Namu_ast_split_style(data string, darkmode string) (string, string, string, string) {
	style := ""
	class_value := ""
	tag_value := ""
	for {
		trimmed := strings.TrimLeft(data, " \t")
		if trimmed == data && style != "" {

			data = trimmed
			break
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "class=") || strings.HasPrefix(lower, "tag=") {
			key := "class"
			if strings.HasPrefix(lower, "tag=") {
				key = "tag"
			}
			value, rest, ok := Namu_ast_take_quoted_value(trimmed[len(key)+1:])
			if !ok {
				break
			}
			if key == "class" {
				class_value = value
			} else {
				tag_value = value
			}
			data = rest
			continue
		}
		name := ""
		if strings.HasPrefix(lower, "dark-style") {
			name = "dark-style"
		} else if strings.HasPrefix(lower, "style") {
			name = "style"
		}
		if name == "" {
			data = trimmed
			break
		}
		rest := trimmed[len(name):]
		rest = strings.TrimLeft(rest, " \t")
		if !strings.HasPrefix(rest, "=") {
			data = trimmed
			break
		}
		rest = strings.TrimLeft(rest[1:], " \t")
		if rest == "" {
			data = ""
			break
		}
		value := ""
		switch rest[0] {
		case '"', '\'':
			quote := rest[0]
			end := strings.IndexByte(rest[1:], quote)
			if end < 0 {
				return style, class_value, tag_value, trimmed
			}
			value = rest[1 : 1+end]
			rest = rest[end+2:]
		default:
			end := strings.IndexAny(rest, " \t\n")
			if end < 0 {
				value = rest
				rest = ""
			} else {
				value = rest[:end]
				rest = rest[end:]
			}
		}
		if name == "style" || darkmode == "1" {
			style += shared.Namumark_middle_style(tool.HTML_unescape(value))
		}
		data = rest
	}
	return style, class_value, tag_value, strings.TrimSpace(data)
}

func Namu_ast_take_quoted_value(rest string) (string, string, bool) {
	rest = strings.TrimLeft(rest, " \t")
	if rest == "" {
		return "", "", false
	}
	if rest[0] == '"' || rest[0] == '\'' {
		quote := rest[0]
		end := strings.IndexByte(rest[1:], quote)
		if end < 0 {
			return "", "", false
		}
		return rest[1 : 1+end], rest[end+2:], true
	}
	end := strings.IndexAny(rest, " \t")
	if end < 0 {
		return rest, "", true
	}
	return rest[:end], rest[end:], true
}

func Namu_ast_label_pipe(body string) int {
	for index := 0; index < len(body); index++ {
		if body[index] == '\\' {
			index++
			continue
		}
		if body[index] == '|' {
			return index
		}
	}
	return -1
}

func (class *namu_ast) Parse_list_item_body(body string, lines []string, index *int) []namu_inline {
	open_index := strings.Index(body, "{{{")
	if open_index < 0 || Namu_ast_brace_delta(body) <= 0 {
		return class.Parse_inlines(body)
	}

	prefix := body[:open_index]
	block := body[open_index:]
	depth := Namu_ast_brace_delta(block)
	for depth > 0 && *index < len(lines) {
		block += "\n" + lines[*index]
		depth += Namu_ast_brace_delta(lines[*index])
		*index++
	}
	if depth > 0 {

		return class.Parse_inlines(body)
	}

	block_lines := strings.Split(block, "\n")
	kind, attrs := Parse_namu_middle_header(block_lines[0])

	raw := ""
	tail := ""
	_, header_tail, header_depth, header_closed := Namu_literal_line_split(strings.TrimPrefix(block_lines[0], "{{{"), 1)
	if header_closed {
		raw = header_tail
	} else {
		line_depth := header_depth
		for _, line := range block_lines[1:] {
			text, next_tail, next_depth, line_closed := Namu_literal_line_split(line, line_depth)
			line_depth = next_depth
			if line_closed {
				raw += text
				tail = next_tail
				break
			}
			raw += text + "\n"
		}
	}

	inlines := class.Parse_inlines(prefix)
	inlines = append(inlines, &namu_inline_literal{kind: kind, attrs: attrs, raw: raw})
	if strings.TrimSpace(tail) != "" {
		inlines = append(inlines, class.Parse_inlines(tail)...)
	}

	return inlines
}

func Namu_ast_brace_delta(line string) int {
	delta := 0
	for index := 0; index < len(line); index++ {
		if strings.HasPrefix(line[index:], "{{{") {
			delta++
			index += 2
			continue
		}
		if strings.HasPrefix(line[index:], "}}}") {
			delta--
			index += 2
		}
	}
	return delta
}

func Namu_ast_macro_end(data string, index int) int {
	if index >= len(data) || data[index] != '[' {
		return -1
	}
	return macro.Macromark_call_end(data, index)
}

func Namu_ast_row_closed(row_line string) bool {
	depth := 0
	outer_start := 0
	for index := 0; index < len(row_line); index++ {
		if macro_end := Namu_ast_macro_end(row_line, index); macro_end > index {
			index = macro_end - 1
			continue
		}
		if row_line[index] == '\x02' {
			if close := Namu_ast_raw_html_end(row_line, index); close > index {
				index = close
				continue
			}
		}
		if strings.HasPrefix(row_line[index:], "{{{") {
			depth++
			index += 2
			continue
		}
		if strings.HasPrefix(row_line[index:], "}}}") {
			depth--
			if depth <= 0 {
				depth = 0
				outer_start = index + 3
			}
			index += 2
		}
	}
	if depth > 0 {
		return false
	}
	return strings.HasSuffix(strings.TrimSpace(row_line[outer_start:]), "||")
}

func Namu_ast_is_table_start(line string) bool {
	if strings.HasPrefix(line, "||") {
		return true
	}
	_, _, ok := Namu_ast_table_caption(line)
	return ok
}

func Namu_ast_table_caption(line string) (string, string, bool) {
	if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "||") {
		return "", line, false
	}
	caption_end := Namu_ast_table_caption_end(line)
	if caption_end < 0 {
		return "", line, false
	}
	rest := line[caption_end+1:]
	if !strings.Contains(rest, "||") {
		return "", line, false
	}
	return strings.TrimSpace(line[1:caption_end]), "||" + rest, true
}

func Namu_ast_table_caption_end(line string) int {
	for index := 1; index < len(line); index++ {
		if line[index] == '\\' && index+1 < len(line) {
			index++
			continue
		}
		if line[index] == '|' {
			return index
		}
	}

	return -1
}

func Namu_ast_table_caption_only(line string) (string, bool) {
	if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "||") {
		return "", false
	}
	caption_end := Namu_ast_table_caption_end(line)
	if caption_end < 0 || strings.TrimSpace(line[caption_end+1:]) != "" {
		return "", false
	}
	caption := strings.TrimSpace(line[1:caption_end])

	return caption, caption != ""
}

func Namu_ast_unescape_backslashes(data string) string {
	var builder strings.Builder
	builder.Grow(len(data))
	for index := 0; index < len(data); index++ {
		if data[index] == '\\' && index+1 < len(data) {
			_, size := utf8.DecodeRuneInString(data[index+1:])
			builder.WriteString(data[index+1 : index+1+size])
			index += size
			continue
		}
		builder.WriteByte(data[index])
	}
	return builder.String()
}

func Namu_ast_raw_html_end(data string, start int) int {
	depth := 0
	for index := start; index < len(data); index++ {
		switch data[index] {
		case 2:
			depth++
		case 3:
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}

func Namu_ast_split_anchor_escaped(target string) (string, string) {
	hash_index := -1
	for index := 0; index < len(target); index++ {
		if target[index] == '\\' && index+1 < len(target) {
			index++
			continue
		}
		if target[index] == '#' {
			hash_index = index
		}
	}
	if hash_index < 0 || hash_index == len(target)-1 {
		return target, ""
	}
	main_target := target[:hash_index]
	anchor_text := strings.TrimSpace(target[hash_index+1:])
	if anchor_text == "" {
		return main_target, ""
	}
	return main_target, "#" + shared.Namumark_url_parser(Namu_ast_unescape_backslashes(anchor_text))
}

func Namu_ast_closing_italic(data string) int {
	return Namu_ast_closing_italic_with_budget(data, nil)
}

func Namu_ast_closing_italic_with_budget(data string, budget *int) int {

	bold_depth := 0
	for offset := 0; offset+1 < len(data); offset++ {
		if budget != nil {
			if *budget <= 0 {
				return -1
			}
			*budget--
		}
		if data[offset] == '\\' {

			offset++
			continue
		}
		if skipped, ok := Namu_ast_skip_inline_atom_with_budget(data, offset, budget); ok {
			offset += skipped - 1
			continue
		}
		if data[offset] != '\'' {
			continue
		}

		run_end := offset
		for run_end < len(data) && data[run_end] == '\'' {
			run_end++
		}
		run := run_end - offset
		if run < 2 {
			continue
		}
		if run == 2 {
			return offset
		}
		if bold_depth > 0 {

			bold_depth = 0
			offset = run_end - 1
			continue
		}
		if strings.Contains(data[run_end:], "'''") {
			bold_depth = 1
			offset = run_end - 1
			continue
		}
		return offset
	}
	return -1
}

func Namu_ast_link_end(data string) int {
	return Namu_ast_link_end_with_budget(data, nil)
}

func Namu_ast_link_end_with_budget(data string, budget *int) int {
	spend := func() bool {
		if budget == nil {
			return true
		}
		if *budget <= 0 {
			return false
		}
		*budget--
		return true
	}
	pipe := -1
	for index := 2; index+1 < len(data); index++ {
		if !spend() {
			return -1
		}
		if data[index] == '\\' {
			index++
			continue
		}
		if strings.HasPrefix(data[index:], "]]") {
			return index
		}
		if data[index] == '|' {
			pipe = index
			break
		}
	}
	if pipe < 0 {
		return -1
	}

	depth := 1
	for index := pipe + 1; index+1 < len(data); index++ {
		if !spend() {
			return -1
		}
		if data[index] == '\\' {
			index++
			continue
		}
		if strings.HasPrefix(data[index:], "[[") {
			depth++
			index++
			continue
		}
		if strings.HasPrefix(data[index:], "]]") {
			depth--
			if depth == 0 {
				return index
			}
			index++
			continue
		}
		if data[index] == '[' {

			nested := 0
			for ; index < len(data); index++ {
				if !spend() {
					return -1
				}
				if data[index] == '[' {
					nested++
				}
				if data[index] == ']' {
					nested--
					if nested == 0 {
						break
					}
				}
			}
		}
	}
	return -1
}

func Namu_ast_trim_label_colon(label string) string {
	trimmed := strings.TrimSpace(label)
	lower := strings.ToLower(trimmed)
	for _, prefix := range []string{":분류:", ":category:", ":파일:", ":file:"} {
		if strings.HasPrefix(lower, prefix) {
			return trimmed[1:]
		}
	}
	return label
}

func Namu_ast_int(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return parsed
}

func Parse_namu_ast_heading(line string) (*namu_heading, bool) {
	trimmed := strings.TrimSpace(line)
	level := 0
	for level < len(trimmed) && level < 6 && trimmed[level] == '=' {
		level++
	}
	if level == 0 || level == len(trimmed) {
		return nil, false
	}
	heading_data := strings.TrimSpace(trimmed[level:])
	folded := strings.HasPrefix(heading_data, "#")
	if folded {
		heading_data = strings.TrimSpace(heading_data[1:])
	}
	trailing := 0
	for trailing < len(heading_data) && trailing < 6 && heading_data[len(heading_data)-trailing-1] == '=' {
		trailing++
	}
	if trailing > 0 {
		heading_data = strings.TrimSpace(heading_data[:len(heading_data)-trailing])
	}
	trailing_folded := strings.HasSuffix(heading_data, "#")
	if folded != trailing_folded {
		return nil, false
	}
	if trailing_folded {
		heading_data = strings.TrimSpace(strings.TrimSuffix(heading_data, "#"))
	}
	if heading_data == "" {
		return nil, false
	}
	return &namu_heading{level: level, raw: heading_data, folded: folded, source: strings.TrimSpace(line)}, true
}

func Parse_namu_middle_header(line string) (string, string) {
	body := strings.TrimPrefix(line, "{{{")
	body = strings.TrimPrefix(body, "!")
	body = strings.TrimPrefix(body, "#!")

	if space := strings.IndexAny(body, " \t\n<"); space >= 0 {
		return strings.ToLower(body[:space]), strings.TrimSpace(body[space:])
	}
	return strings.ToLower(strings.TrimSuffix(body, "}}}")), ""
}

func (class *namu_ast) Apply_table_options(table *namu_table, line string) {
	body := strings.TrimPrefix(strings.TrimSpace(line), "||")
	for _, cell_part := range Split_namu_table_cells(body) {
		cell_body := strings.TrimLeft(cell_part, "\n ")
		for strings.HasPrefix(cell_body, "<") {
			end := strings.Index(cell_body, ">")
			if end < 0 {
				break
			}
			attribute := cell_body[1:end]
			cell_body = cell_body[end+1:]
			for _, item := range strings.Split(attribute, "|") {
				parts := strings.SplitN(strings.TrimSpace(item), "=", 2)
				if len(parts) != 2 {
					continue
				}
				name := strings.ToLower(strings.ReplaceAll(parts[0], " ", ""))
				value := strings.TrimSpace(parts[1])
				switch name {
				case "tablewidth":
					table.wrapper += "width:" + shared.Namumark_file_px(value) + ";"
					table.style += "width:100%;"
				case "tableheight":
					table.style += "height:" + shared.Namumark_file_px(value) + ";"
				case "tablealign":
					if value == "right" {
						table.wrapper += "float:right;"
					} else if value == "center" {
						table.wrapper += "margin:auto;"
						table.style += "margin:auto;"
					}
				case "tableclass":
					table.class = value
				case "tabletextalign":
					table.style += "text-align:" + shared.Namumark_middle_style(value) + ";"
				case "tablebgcolor":

					if color := Namu_ast_color_value(value, class.Get_render_setting("main_css_darkmode")); color != "" {
						table.style += "background:" + color + ";"
					}
				case "tablecolor":
					if color := Namu_ast_color_value(value, class.Get_render_setting("main_css_darkmode")); color != "" {
						table.style += "color:" + color + ";"
					}
				case "tablebordercolor":

					if color := Namu_ast_color_value(value, class.Get_render_setting("main_css_darkmode")); color != "" {
						table.style += "border:2px solid " + color + ";"
					}
				}
			}
		}
	}
}

func Namu_ast_color_value(value string, darkmode string) string {
	value = shared.Namumark_middle_style(value)
	if value == "" {
		return ""
	}
	parts := strings.Split(value, ",")
	if darkmode == "1" && len(parts) > 1 {
		return parts[1]
	}
	return parts[0]
}

var namu_ast_table_color_regex = regexp.MustCompile(`^(?:#?[0-9a-fA-F]{3,8}|[a-zA-Z][a-zA-Z0-9_-]*)$`)

var namu_ast_html_tag_names = map[string]bool{
	"a": true, "b": true, "br": true, "code": true, "del": true, "div": true, "em": true,
	"i": true, "mark": true, "p": true, "pre": true, "s": true, "small": true, "span": true,
	"strong": true, "sub": true, "sup": true, "u": true,
}

func Namu_ast_table_parameter(parameter string, row_style *string, cell_style *string, col_style *string, colspan *string, rowspan *string, align *string, row_condition *string, darkmode string) bool {
	recognized := false

	for _, item := range []string{parameter} {
		item = strings.TrimSuffix(strings.TrimSpace(item), ">")
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "=", 2)
		name := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(parts[0]), " ", ""))
		option := ""
		if len(parts) == 2 {
			option = strings.TrimSpace(parts[1])
		}
		switch name {
		case "bgcolor", "color":
			property := "background"
			if name == "color" {
				property = "color"
			}
			if color := Namu_ast_color_value(option, darkmode); color != "" {
				*cell_style += property + ":" + color + ";"
			}
			recognized = true
		case "colbgcolor", "colcolor":
			property := "background"
			if name == "colcolor" {
				property = "color"
			}
			if color := Namu_ast_color_value(option, darkmode); color != "" {
				*col_style += property + ":" + color + ";"
			}
			recognized = true
		case "rowbgcolor", "rowcolor":
			property := "background"
			if name == "rowcolor" {
				property = "color"
			}
			if color := Namu_ast_color_value(option, darkmode); color != "" {
				*row_style += property + ":" + color + ";"
			}
			recognized = true
		case "width":
			if option != "" {
				*cell_style += "width:" + shared.Namumark_file_px(option) + ";"
			}
			recognized = true
		case "height":
			if option != "" {
				*cell_style += "height:" + shared.Namumark_file_px(option) + ";"
			}
			recognized = true
		case "nopad":
			*cell_style += "padding:0 !important;"
			recognized = true
		case "keepall":
			*cell_style += "word-break:keep-all !important;"
			recognized = true
		case "rowif":

			if row_condition != nil && option != "" {
				*row_condition = option
			}
			recognized = true
		case "rowkeepall":
			*row_style += "word-break:keep-all !important;"
			recognized = true
		case "colkeepall":
			*col_style += "word-break:keep-all !important;"
			recognized = true
		case "coltextalign":
			if value := shared.Namumark_middle_style(option); value != "" {
				*col_style += "text-align:" + value + ";"
			}
			recognized = true
		case "rowtextalign":
			if value := shared.Namumark_middle_style(option); value != "" {
				*row_style += "text-align:" + value + ";"
			}
			recognized = true
		default:
			if strings.HasPrefix(name, "table") {
				recognized = true
				continue
			}
			if len(parts) == 2 {
				continue
			}
			switch {
			case strings.HasPrefix(name, "-") && namu_ast_number_regex.MatchString(strings.TrimPrefix(name, "-")):
				*colspan = strings.TrimPrefix(name, "-")
				recognized = true
			case strings.HasPrefix(name, "^") || strings.HasPrefix(name, "v") || strings.HasPrefix(name, "|"):
				*rowspan = strings.TrimLeft(name, "^v|")
				if strings.HasPrefix(name, "^") {
					*cell_style += "vertical-align:top;"
				} else if strings.HasPrefix(name, "v") {
					*cell_style += "vertical-align:bottom;"
				}
				recognized = true
			case name == "(" || name == ":" || name == ")":
				*align = map[string]string{"(": "left", ":": "center", ")": "right"}[name]
				*cell_style += "text-align:" + *align + " !important;"
				recognized = true
			case !namu_ast_html_tag_names[name] && len(name) > 2 && namu_ast_table_color_regex.MatchString(name):
				if color := Namu_ast_color_value(name, darkmode); color != "" {
					*cell_style += "background:" + color + ";"
				}
				recognized = true
			}
		}
	}
	return recognized
}

func (class *namu_ast) Parse_table_row(line string) namu_table_row {
	row := namu_table_row{}
	body := strings.TrimPrefix(line, "||")
	body = strings.TrimSuffix(body, "||")
	parts := Split_namu_table_cells(body)
	pending_colspan := 0
	for _, part := range parts {
		if part == "" {
			pending_colspan++
			continue
		}
		cell_text := part
		colspan := "1"
		rowspan := ""
		align := "left"
		cell_style := ""
		col_style := ""
		trimmed := strings.TrimLeft(cell_text, "\n")
		for strings.HasPrefix(trimmed, "<") {
			end := strings.Index(trimmed, ">")
			if end < 0 {
				break
			}
			attribute := trimmed[1:end]

			trimmed = trimmed[end+1:]
			if !Namu_ast_table_parameter(attribute, &row.style, &cell_style, &col_style, &colspan, &rowspan, &align, &row.condition, class.Get_render_setting("main_css_darkmode")) {
				trimmed = "<" + attribute + ">" + trimmed
				break
			}
		}
		leading_space := strings.HasPrefix(trimmed, " ")
		if leading_space {
			trimmed = trimmed[1:]
		}
		trailing_space := strings.HasSuffix(trimmed, " ") || (leading_space && trimmed == "")
		if strings.HasSuffix(trimmed, " ") {
			trimmed = trimmed[:len(trimmed)-1]
		}
		if align == "left" {
			switch {
			case leading_space && trailing_space:
				align = "center"
			case leading_space:
				align = "right"
			}
		}
		trailing_br := len(trimmed) - len(strings.TrimRight(trimmed, "\n"))
		if pending_colspan > 0 {
			base := 1
			if parsed, err := strconv.Atoi(colspan); err == nil && parsed > 0 {
				base = parsed
			}
			colspan = strconv.Itoa(base + pending_colspan)
			pending_colspan = 0
		}
		cell := namu_table_cell{colspan: colspan, rowspan: rowspan, align: align, raw: trimmed, style: cell_style, col_style: col_style, trailing_br: trailing_br}
		cell.blocks = class.Parse_document(strings.Trim(trimmed, "\n")).blocks
		row.cells = append(row.cells, cell)
	}
	return row
}

func Split_namu_table_cells(data string) []string {
	parts := []string{}
	current := strings.Builder{}
	depth := 0
	for index := 0; index < len(data); index++ {

		if data[index] == '\\' && index+1 < len(data) {
			current.WriteString(data[index : index+2])
			index++
			continue
		}

		if macro_end := Namu_ast_macro_end(data, index); macro_end > index {
			current.WriteString(data[index:macro_end])
			index = macro_end - 1
			continue
		}

		if data[index] == '\x02' {
			if close := Namu_ast_raw_html_end(data, index); close > index {
				current.WriteString(data[index : close+1])
				index = close
				continue
			}
		}
		if strings.HasPrefix(data[index:], "{{{") {
			depth++
			current.WriteString("{{{")
			index += 2
			continue
		}
		if depth > 0 && strings.HasPrefix(data[index:], "}}}") {
			depth--
			current.WriteString("}}}")
			index += 2
			continue
		}
		if depth == 0 && strings.HasPrefix(data[index:], "||") {
			parts = append(parts, current.String())
			current.Reset()
			index++
			continue
		}
		current.WriteByte(data[index])
	}
	parts = append(parts, current.String())
	return parts
}

func Namu_inline_multiline_shebang(header string) bool {
	lower := strings.ToLower(strings.TrimSpace(header))

	for _, prefix := range []string{"#!if", "#!dark", "#!white", "#!folding", "#!wiki"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}

	return false
}

func Namu_ast_closing_quote_run(data string, size int) int {
	return Namu_ast_closing_quote_run_with_budget(data, size, nil)
}

func Namu_ast_closing_quote_run_with_budget(data string, size int, budget *int) int {
	closing := strings.Repeat("'", size)
	for offset := 0; offset+size <= len(data); offset++ {
		if budget != nil {
			if *budget <= 0 {
				return -1
			}
			*budget--
		}
		if data[offset] == '\\' {
			offset++
			continue
		}
		if skipped, ok := Namu_ast_skip_inline_atom_with_budget(data, offset, budget); ok {

			offset += skipped - 1
			continue
		}
		if strings.HasPrefix(data[offset:], closing) {
			return offset
		}
	}
	return -1
}

func Namu_ast_skip_inline_atom(data string, offset int) (int, bool) {
	return Namu_ast_skip_inline_atom_with_budget(data, offset, nil)
}

func Namu_ast_skip_inline_atom_with_budget(data string, offset int, budget *int) (int, bool) {
	if offset < 0 || offset >= len(data) {
		return 0, false
	}
	rest := data[offset:]
	switch {
	case strings.HasPrefix(rest, "[["):
		if end := Namu_ast_link_end_with_budget(rest, budget); end >= 0 {
			return end + 1, true
		}
	case strings.HasPrefix(rest, "[*"):
		if end := Namu_footnote_end_with_budget(rest, budget); end > 2 {
			return end + 1, true
		}
	case strings.HasPrefix(rest, "{{{"):
		if end := Namu_middle_end_with_budget(rest[3:], budget); end >= 0 {
			return 3 + end + 3, true
		}
	}
	return 0, false
}

func Namu_middle_end_escaped(data string) int {
	depth := 0
	for index := 0; index < len(data); index++ {
		if data[index] == '\\' {
			index++
			continue
		}
		if strings.HasPrefix(data[index:], "{{{") {
			depth++
			index += 2
			continue
		}
		if strings.HasPrefix(data[index:], "}}}") {
			if depth == 0 {
				return index
			}
			depth--
			index += 2
		}
	}
	return -1
}

func Namu_middle_style_header(data string) bool {
	trimmed := strings.TrimLeft(data, " \t")
	if trimmed == "" {
		return false
	}

	return strings.ContainsRune("#+-.,", rune(trimmed[0]))
}

func Namu_ast_closing_marker(data string, marker string) int {
	return Namu_ast_closing_marker_with_budget(data, marker, nil)
}

func Namu_ast_closing_marker_with_budget(data string, marker string, budget *int) int {
	for offset := 0; offset+len(marker) <= len(data); offset++ {
		if budget != nil {
			if *budget <= 0 {
				return -1
			}
			*budget--
		}
		if data[offset] == '\\' {
			offset++
			continue
		}
		if data[offset] == '\n' {
			return -1
		}
		if skipped, ok := Namu_ast_skip_inline_atom_with_budget(data, offset, budget); ok {
			offset += skipped - 1
			continue
		}
		if strings.HasPrefix(data[offset:], marker) {
			return offset
		}
	}
	return -1
}
