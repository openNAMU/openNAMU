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

// namu_inline_parser turns inline NamuMark text into AST nodes. Escapes are
// resolved here exactly once; sources produced later are final.
type namu_inline_parser struct {
	darkmode string
}

var namu_ast_heading_regex = regexp.MustCompile(`^(={1,6})\s*(.*?)\s*(={1,6})\s*$`)
var namu_ast_rule_regex = regexp.MustCompile(`^\s*-{4,9}\s*$`)

// namu_ast_category_line reads a line that consists only of category links,
// so "[[분류:a]] [[분류:b]]" declares two categories instead of a paragraph with
// two invisible links.
func namu_ast_category_line(line string) ([]namu_category_name, string, bool) {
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
			// #blur is a display option, not part of the category name.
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
		// The space between two category links stays visible, like the legacy
		// renderer that only removes the link text itself.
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
var namu_ast_footnote_marker_regex = regexp.MustCompile(`(?i)\[(?:각주|footnote)\]`)

func (class *namu_ast) parse_inlines(data string) []namu_inline {
	class.inlines.darkmode = class.get_render_setting("main_css_darkmode")
	return class.inlines.parse(data)
}

func (parser *namu_inline_parser) parse(data string) []namu_inline {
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
			if end := namu_ast_raw_html_end(rest, 0); end >= 0 {
				flush()
				// Newlines inside the region were hidden while the block parser
				// ran, so they come back here.
				source := strings.ReplaceAll(rest[1:end], "\x04", "\n")
				result = append(result, &namu_inline_html{source: source})
				index += end + 1
				continue
			}
		}
		if data[index] == '\\' && index+1 < len(data) {
			// Backslash escapes the next character literally. The escaped
			// character may be multi-byte, so consume a whole rune.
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
			// A run of four or five braces keeps the extra braces as text and opens
			// the literal with the last three: "{{{{{x}}}}}" -> "{{" + code + "}}".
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
			end := namu_middle_end(rest[3:])
			if namu_middle_style_header(rest[3:]) {
				if escaped_end := namu_middle_end_escaped(rest[3:]); escaped_end != end {
					end = escaped_end
				}
			}
			// A shebang group may span lines in the middle of a text line
			// (seed templates wrap an inline #!if across two lines).
			if end >= 0 && (!strings.Contains(rest[3:3+end], "\n") || namu_inline_multiline_shebang(rest[3:3+end])) {
				inner := rest[3 : 3+end]
				name := inner
				body := ""
				if space := strings.IndexAny(inner, " \t"); space >= 0 {
					name = inner[:space]
					body = strings.TrimPrefix(inner[space+1:], " ")
				}
				if style, style_body, ok := Namumark_middle_size_style(strings.ToLower(strings.TrimSpace(name)), body); ok {
					flush()
					result = append(result, &namu_inline_style{style: style, inlines: parser.parse(style_body)})
					index += 3 + end + 3
					continue
				}
				if style, style_body, ok := Namumark_middle_color_style(strings.ToLower(strings.TrimSpace(name)), body, parser.darkmode); ok {
					flush()
					result = append(result, &namu_inline_style{style: style, inlines: parser.parse(style_body)})
					index += 3 + end + 3
					continue
				}
				flush()
				if strings.HasPrefix(inner, "\\") && len(inner) > 1 {
					// A leading escaped backslash is restored as literal text by
					// the legacy renderer instead of becoming a code span.
					result = append(result, &namu_text{value: inner})
					index += 3 + end + 3
					continue
				}
				if strings.Contains(inner, "{{{") && !(strings.HasPrefix(inner, "#!") && strings.Contains(inner, "\n")) {
					// A nested literal is not a code span; the text stays literal.
					// A multi-line shebang group is content, not a nested code span.
					result = append(result, &namu_text{value: inner})
				} else if strings.HasPrefix(inner, "#!") {
					kind, attrs := parse_namu_middle_header("{{{" + inner)
					switch {
					case kind == "html":
						// An inline #!html group renders its raw HTML like the block
						// form does, so bold text around it keeps working.
						result = append(result, &namu_inline_literal{kind: kind, attrs: attrs, raw: attrs})
					case kind == "if" || kind == "dark" || kind == "white" || kind == "folding":
						// Inline shebang groups keep the header line (condition, style,
						// title) apart from the body that follows the first newline.
						raw_header := rest[3 : 3+end]
						header_line := raw_header
						body_raw := ""
						if newline := strings.IndexByte(raw_header, '\n'); newline >= 0 {
							header_line = raw_header[:newline]
							body_raw = raw_header[newline+1:]
						}
						inline_kind, inline_attrs := parse_namu_middle_header("{{{" + header_line)
						result = append(result, &namu_inline_literal{kind: inline_kind, attrs: inline_attrs, raw: body_raw})
					case kind == "wiki":
						// A multi-line group keeps its options on the header line and the
						// body below it, so the body is parsed as block content.
						raw_header := rest[3 : 3+end]
						header_line := raw_header
						body_raw := ""
						if newline := strings.IndexByte(raw_header, '\n'); newline >= 0 {
							header_line = raw_header[:newline]
							body_raw = raw_header[newline+1:]
						}
						if body_raw != "" {
							_, wiki_attrs := parse_namu_middle_header("{{{" + header_line)
							result = append(result, &namu_inline_literal{kind: "wiki", attrs: wiki_attrs, raw: body_raw})
							break
						}
						// The single-line form carries its content after the options.
						style, class_value, tag_value, rest := namu_ast_split_style(attrs, parser.darkmode)
						tag := "div"
						if tag_value != "" && shared.Namumark_wiki_tag_allowed(tag_value) {
							tag = tag_value
						}
						class_attribute := ""
						if class_value != "" {
							class_attribute = ` class="` + shared.Namumark_html_escape(class_value) + `"`
						}
						result = append(result, &namu_inline_html{source: "<" + tag + class_attribute + ` style="` + shared.Namumark_html_escape(shared.Namumark_middle_style(style)) + `">`})
						result = append(result, parser.parse(rest)...)
						result = append(result, &namu_inline_html{source: "</" + tag + ">"})
					default:
						// An unrecognised shebang is shown as literal code, never as raw
						// NamuMark syntax.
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
				// The header ends at the earliest blank or line ending, so a body
				// that starts on the next line may itself contain spaces
				// ("{{{#red\nB }}}").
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
					kind, attrs := parse_namu_middle_header("{{{" + inner[:line_end])
					flush()
					result = append(result, &namu_inline_literal{kind: kind, attrs: attrs, raw: inner[line_end+1:]})
					index += 3 + end + 3
					continue
				}
			}
		}
		if strings.HasPrefix(rest, "[[") {
			if node, length := parser.parse_link(rest); node != nil {
				flush()
				result = append(result, node)
				index += length
				continue
			}
		}
		if strings.HasPrefix(rest, "[*") {
			// "\[*]" is an empty footnote reference, while a whitespace-only body
			// ("\[* ]") stays text, like the legacy renderer.
			if end := namu_footnote_end(rest); end >= 2 && (end == 2 || strings.TrimSpace(rest[2:end]) != "") {
				flush()
				// The note body keeps its trailing spaces; only the name separator
				// space is consumed.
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
			// An empty body is not emphasis: "''''''" stays literal text.
			if end := namu_ast_closing_quote_run(rest[3:], 3); end > 0 {
				flush()
				inner := rest[3 : 3+end]
				result = append(result, &namu_emphasis{kind: "bold", inlines: parser.parse(inner)})
				index += 3 + end + 3
				continue
			}
		}
		if strings.HasPrefix(rest, "''") {
			if end := namu_ast_closing_italic(rest[2:]); end > 0 {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "italic", inlines: parser.parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, "--") {
			// The closing run must leave a non-empty body, so "----" keeps one
			// dash visible and "---x---" opens at the first two dashes.
			if end := namu_ast_closing_marker(rest[2:], "--"); end > 0 {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "strike", inlines: parser.parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, "~~") {
			if end := namu_ast_closing_marker(rest[2:], "~~"); end >= 0 {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "strike", inlines: parser.parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, "__") {
			if end := namu_ast_closing_marker(rest[2:], "__"); end >= 0 {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "underline", inlines: parser.parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, "^^^") {
			if end := namu_ast_closing_marker(rest[3:], "^^^"); end >= 0 && !strings.HasPrefix(rest[3:], "^") {
				flush()
				inner := rest[3 : 3+end]
				result = append(result, &namu_emphasis{kind: "sup", inlines: parser.parse(inner)})
				index += 3 + end + 3
				continue
			}
		}
		if strings.HasPrefix(rest, "^^") {
			if end := namu_ast_closing_marker(rest[2:], "^^"); end >= 0 && !strings.HasPrefix(rest[2:], "^") {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "sup", inlines: parser.parse(inner)})
				index += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(rest, ",,,") {
			if end := namu_ast_closing_marker(rest[3:], ",,,"); end >= 0 && !strings.HasPrefix(rest[3:], ",") {
				flush()
				inner := rest[3 : 3+end]
				result = append(result, &namu_emphasis{kind: "sub", inlines: parser.parse(inner)})
				index += 3 + end + 3
				continue
			}
		}
		if strings.HasPrefix(rest, ",,") {
			if end := namu_ast_closing_marker(rest[2:], ",,"); end >= 0 && !strings.HasPrefix(rest[2:], ",") {
				flush()
				inner := rest[2 : 2+end]
				result = append(result, &namu_emphasis{kind: "sub", inlines: parser.parse(inner)})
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
		if data[index] == '[' {
			if end := parser.find_macro_end(rest); end > 0 && namu_ast_is_macro(rest[:end]) {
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

// namu_middle_end returns the offset of the closing }}} for a middle block,
// honouring nested {{{...}}} groups.
func namu_middle_end(data string) int {
	depth := 0
	for index := 0; index+2 < len(data)+2; index++ {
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

// namu_ast_is_literal_block reports whether a line opens a multi-line plain
// literal block. A literal that closes on the same line is inline syntax.
func namu_ast_is_literal_block(line string) bool {
	if !strings.HasPrefix(line, "{{{") || strings.HasPrefix(line, "{{{#!") {
		return false
	}
	return namu_middle_end(line[3:]) < 0
}

// namu_ast_is_style_middle reports whether a line opens a size or colour middle
// literal, which may span lines and stays inline syntax.

func namu_ast_is_style_middle(line string) bool {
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

// namu_literal_line_split consumes one line of a literal block. It returns the
// text before the closing }}} that brings the depth back to zero, the remaining
// tail after that close, the depth after the line, and whether the block closed.
func namu_literal_line_split(line string, depth int) (string, string, int, bool) {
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

// namu_footnote_end finds the closing bracket of [* ...] while ignoring
// brackets that belong to nested [[links]].
func namu_footnote_end(data string) int {
	for index := 2; index < len(data); index++ {
		// A nested link or macro owns its own brackets, so its closing bracket
		// must not end the footnote body.
		if strings.HasPrefix(data[index:], "[[") {
			if end := namu_ast_link_end(data[index:]); end >= 0 {
				index += end + 1
				continue
			}
			// An unclosed link does not swallow the footnote: the legacy
			// renderer keeps the rest as the note body.
			index++
			continue
		}
		if data[index] == '[' {
			depth := 0
			for ; index < len(data); index++ {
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

// namu_ast_is_macro reports whether a bracketed run is a NamuMark macro.
// Anything else stays plain text so characters such as ['x'] are escaped.
func namu_ast_is_macro(raw string) bool {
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

// namu_ast_known_macro lists the macro names the NamuMark renderer evaluates.
// Any other bracket text stays visible, so a document that writes [b(x)] keeps
// showing [b(x)] instead of turning into bold markup.
var namu_ast_known_macro = map[string]bool{
	"br": true, "clearfix": true, "date": true, "datetime": true,
	"pagecount": true, "toc": true, "목차": true, "tableofcontents": true,
	"각주": true, "footnote": true,
	"youtube": true, "nicovideo": true, "navertv": true, "kakaotv": true,
	"vimeo": true, "instagram": true, "twitter": true, "tiktok": true,
	"facebook": true, "audio": true, "video": true, "joke": true,
	"anchor": true, "comment": true, "age": true, "dday": true,
	"dmonth": true, "dyear": true, "timeif": true, "ruby": true, "username": true,
	"category_count": true, "lastedit": true, "math": true, "include": true,
	"vote": true,
}

// find_macro_end returns the length of a bracket macro at the start of data.
func (parser *namu_inline_parser) find_macro_end(data string) int {
	if !strings.HasPrefix(data, "[") {
		return 0
	}
	depth := 0
	for index := 0; index < len(data); index++ {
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

func (parser *namu_inline_parser) parse_link(data string) (namu_inline, int) {
	end := namu_ast_link_end(data)
	if end < 0 {
		return nil, 0
	}
	body := data[2:end]
	target := body
	label := ""
	has_label := false
	if pipe := namu_ast_label_pipe(body); pipe >= 0 {
		target = body[:pipe]
		label = body[pipe+1:]
		has_label = true
	}
	// Escapes are resolved after the anchor split: "\#" belongs to the name.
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
	label = namu_ast_trim_label_colon(label)
	if lower := strings.ToLower(target); strings.HasPrefix(lower, "파일:") || strings.HasPrefix(lower, "file:") ||
		strings.HasPrefix(lower, "out:") || strings.HasPrefix(lower, "외부:") {
		node := &namu_file{target: target, hasLab: has_label}
		if has_label {
			node.label = parser.parse(label)
		}
		return node, end + 2
	}
	// Escapes survive until the anchor is split, so "S\\#ARP" stays a document
	// name with a literal # instead of turning into a page anchor.
	escaped_target := target
	if strings.HasPrefix(escaped_target, "#") {
		anchor_target := namu_ast_unescape_backslashes(escaped_target)
		return &namu_link{anchorLink: true, target: anchor_target, rawTarget: anchor_target, hasLabel: has_label, label: parser.parse(label)}, end + 2
	}
	main_target, anchor := namu_ast_split_anchor_escaped(escaped_target)
	target = namu_ast_unescape_backslashes(main_target)
	raw_target := namu_ast_unescape_backslashes(escaped_target)
	node := &namu_link{target: target, rawTarget: raw_target, anchor: anchor, hasLabel: has_label}
	node.external = shared.Namumark_is_external_link(main_target)
	if has_label {
		node.label = parser.parse(label)
	}
	return node, end + 2
}

// parse_document builds the block AST for the raw document text.
func (class *namu_ast) parse_document(data string) *namu_document {
	document := &namu_document{}
	lines := strings.Split(data, "\n")
	index := 0
	// pending_join marks the next block as starting mid-line, so no separator is
	// emitted before it.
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
			// Whitespace-only lines keep their spaces, like the legacy renderer.
			document.blocks = append(document.blocks, &namu_raw_block{source: strings.TrimSuffix(line, "\r")})
			index++
			continue
		}
		if namu_ast_is_literal_block(trimmed) && !namu_ast_is_style_middle(trimmed) {
			// Literal block; nested {{{...}}} is not interpreted.
			suffix := ""
			join_next := false
			body, tail, depth, closed := namu_literal_line_split(strings.TrimPrefix(trimmed, "{{{"), 1)
			index++
			for !closed && index < len(lines) {
				text, next_tail, next_depth, line_closed := namu_literal_line_split(lines[index], depth)
				depth = next_depth
				if line_closed {
					body += "\n" + text
					tail = next_tail
					closed = true
					if tail == "" {
						index++
					} else if strings.TrimSpace(tail) == "" {
						// Whitespace after the close stays on the same line.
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
		// A shebang literal that opens and closes on this line with trailing text
		// stays inline, so later groups on the same line are still parsed
		// ("{{{#!html A}}}{{{#red B}}}").
		inline_shebang := false
		if strings.HasPrefix(trimmed, "{{{#!") {
			if _, tail, _, closed := namu_literal_line_split(strings.TrimPrefix(trimmed, "{{{"), 1); closed && strings.TrimSpace(tail) != "" {
				inline_shebang = true
			}
		}
		if strings.HasPrefix(trimmed, "{{{#!") && !inline_shebang {
			header, header_tail, depth, closed := namu_literal_line_split(strings.TrimPrefix(trimmed, "{{{"), 1)
			kind, attrs := parse_namu_middle_header("{{{" + header)
			suffix := ""
			join_next := false
			body := ""
			// A body that opens and closes on the header line continues right after
			// the closing braces, so its header text and tail join without a break.
			body_same_line := closed
			if closed && header_tail != "" {
				body = header_tail
			}
			index++
			for !closed && index < len(lines) {
				text, next_tail, next_depth, line_closed := namu_literal_line_split(lines[index], depth)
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
				// The remainder is an option; the body is block content.
				class.folding_depth++
				node.blocks = class.parse_document(node.raw).blocks
				class.folding_depth--
			case "syntax":
				// The header remainder is the language option.
			case "wiki", "folding":
				// The header holds a style attribute (wiki) or the title (folding).
				if kind == "wiki" {
					style, class_value, tag_value, remainder := namu_ast_split_style(node.attrs, class.get_render_setting("main_css_darkmode"))
					node.attrs = style
					// class= and tag= are documented #!wiki options; consuming
					// them keeps them out of the rendered body text.
					node.class, node.tag = class_value, tag_value
					if remainder != "" {
						node.raw = remainder + "\n" + node.raw
					}
				}
				class.folding_depth++
				node.blocks = class.parse_document(node.raw).blocks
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
			// NamuMark drops "#"-style heading lines that start with two hashes.
			index++
			continue
		}
		if heading, ok := parse_namu_ast_heading(line); ok && class.quote_depth == 0 {
			heading.inline = class.parse_inlines(heading.raw)
			append_blocks([]namu_node{heading})
			index++
			continue
		}
		if namu_ast_rule_regex.MatchString(line) {
			append_blocks([]namu_node{&namu_rule{}})
			index++
			continue
		}
		if names, gap, ok := namu_ast_category_line(line); ok {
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
				// Only one ">" is consumed per line so nested quotes survive,
				// exactly like the legacy renderer.
				quote_line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[index]), ">"))
				index++
				quote_lines = append(quote_lines, quote_line)
				// A middle literal opened on the quote line owns the following
				// lines even when they do not repeat the quote marker.
				depth := namu_ast_brace_delta(quote_line)
				for depth > 0 && index < len(lines) {
					continuation := strings.TrimSuffix(lines[index], "\r")
					depth += namu_ast_brace_delta(continuation)
					quote_lines = append(quote_lines, continuation)
					index++
				}
			}
			// The quote body is parsed as blocks so lists, rules, and nested
			// quotes inside it render like the document body does. A heading line
			// inside a quote keeps its literal text.
			class.quote_depth++
			quote.blocks = class.parse_document(strings.Join(quote_lines, "\n")).blocks
			class.quote_depth--
			// The quote block consumes the following blank line and carries its
			// own trailing newline unless a list follows.
			if index < len(lines) && strings.TrimSpace(lines[index]) == "" {
				next_content := index + 1
				for next_content < len(lines) && strings.TrimSpace(lines[next_content]) == "" {
					next_content++
				}
				if next_content >= len(lines) || !namumark_list_regex.MatchString(lines[next_content]) {
					// MacroMark consumes a newline after the quote marker, so the
					// separator is written as an explicit break.
					quote.suffix = "<br>"
					index++
				}
			}
			append_blocks([]namu_node{quote})
			continue
		}
		caption_only_table := false
		if caption, ok := namu_ast_table_caption_only(trimmed); ok && caption != "" && index+1 < len(lines) {
			next_line := strings.TrimLeft(strings.TrimSuffix(lines[index+1], "\r"), " \t")
			caption_only_table = strings.HasPrefix(next_line, "||")
		}
		if namu_ast_is_table_start(trimmed) || caption_only_table {
			table := &namu_table{}
			first_row := true
			for index < len(lines) {
				// Keep trailing spaces: they decide a cell's alignment.
				row_line := strings.TrimLeft(strings.TrimSuffix(lines[index], "\r"), " \t")
				if first_row {
					if caption, rest, ok := namu_ast_table_caption(row_line); ok {
						table.caption = caption
						if strings.TrimSpace(rest) == "" {
							index++
							continue
						}
						row_line = rest
					} else if caption, ok := namu_ast_table_caption_only(row_line); ok {
						table.caption = caption
						index++
						continue
					}
				}
				if !strings.HasPrefix(row_line, "||") {
					break
				}
				// A row continues while its text does not end with || outside a
				// literal: the legacy renderer replaces {{{...}}} blocks with single
				// line tokens before splitting rows, so an open literal keeps the
				// row open and only the text after the last close decides.
				row_open := !namu_ast_row_closed(row_line)
				if strings.TrimSpace(row_line) == "||" && index+1 < len(lines) &&
					!strings.HasPrefix(strings.TrimSpace(lines[index+1]), "||") {
					// A lone || line with following content opens the row.
					row_open = true
				}
				for row_open && index+1 < len(lines) {
					index++
					row_line += "\n" + strings.TrimSuffix(lines[index], "\r")
					row_open = !namu_ast_row_closed(row_line)
				}
				table.rows = append(table.rows, class.parse_table_row(row_line))
				// Table options may appear on any row; the legacy renderer collects
				// them into the table itself instead of the row.
				class.apply_table_options(table, row_line)
				first_row = false
				index++
			}
			append_blocks([]namu_node{table})
			continue
		}
		list_allowed := namumark_list_regex.MatchString(line)
		// A single ordered item stays text but keeps the line, so the paragraph
		// path below must not stop on it.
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
					start = namu_ast_int(marker_value[hash+1:])
				}
				if start < 1 {
					start = 1
				}
				list.items = append(list.items, namu_list_item{
					depth:   len(match[1]),
					kind:    marker_value[:1],
					start:   start,
					inlines: class.parse_list_item_body(body, lines, &index),
				})
			}
			// A single ordered item is not a list in NamuMark; it stays text. The
			// line falls through to the paragraph path so an unclosed middle group
			// on that line still continues over the following lines.
			if !list.ordered || len(list.items) >= 2 {
				append_blocks([]namu_node{list})
				continue
			}
			index = list_start
			list_text_line = true
		}
		// Paragraph: consume until a blank line or a block starter. Lines inside
		// an open middle literal belong to that literal and never start a block.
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
					(namu_ast_is_literal_block(text_trimmed) && !namu_ast_is_style_middle(text_trimmed)) || strings.HasPrefix(text_trimmed, "||") ||
					(namu_ast_heading_regex.MatchString(text_line) && class.quote_depth == 0) || namu_ast_rule_regex.MatchString(text_line) ||
					strings.HasPrefix(text_trimmed, ">") || (strings.HasPrefix(text_line, "##") && len(text_line) > 2) {
					break
				}
				if namumark_list_regex.MatchString(text_line) && !(list_text_line && len(paragraph) == 0) {
					break
				}
			}
			if len(paragraph) > 0 {
				paragraph_depth += namu_ast_brace_delta(text_line)
				if paragraph_depth < 0 {
					paragraph_depth = 0
				}
			} else {
				paragraph_depth = namu_ast_brace_delta(text_line)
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
			inlines: class.parse_inlines(strings.Join(paragraph, "\n")),
			raw:     strings.Join(paragraph, "\n"),
		}})
	}
	return document
}

// parse_namu_ast_heading mirrors the legacy heading rules: leading "=" marks
// the level, an optional "#" on both sides marks a folded heading, and the
// remaining text is the title.
// namu_ast_split_style peels leading style, dark-style, class and tag
// attributes off a wiki literal header in any order. It returns the accumulated
// style, class and tag with the remaining body text.
func namu_ast_split_style(data string, darkmode string) (string, string, string, string) {
	style := ""
	class_value := ""
	tag_value := ""
	for {
		trimmed := strings.TrimLeft(data, " \t")
		if trimmed == data && style != "" {
			// Preserve a single separating space for the body remainder.
			data = trimmed
			break
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "class=") || strings.HasPrefix(lower, "tag=") {
			key := "class"
			if strings.HasPrefix(lower, "tag=") {
				key = "tag"
			}
			value, rest, ok := namu_ast_take_quoted_value(trimmed[len(key)+1:])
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

// namu_ast_take_quoted_value reads `value` or value forms of a wiki option and
// returns the value with the text that follows it.
func namu_ast_take_quoted_value(rest string) (string, string, bool) {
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

// namu_ast_label_pipe returns the offset of the label separator, skipping pipes
// escaped with a backslash.
func namu_ast_label_pipe(body string) int {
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

// namu_ast_brace_delta returns the change in {{{...}}} nesting for a line.
// parse_list_item_body parses one list item body. A body that opens a multi-line
// {{{ block keeps consuming the following lines until the block closes, so
// "* {{{#!folding title" ... "}}}" stays inside the item (the legacy renderer
// does the same). Text before the block and after its closing braces stays part
// of the item.
func (class *namu_ast) parse_list_item_body(body string, lines []string, index *int) []namu_inline {
	open_index := strings.Index(body, "{{{")
	if open_index < 0 || namu_ast_brace_delta(body) <= 0 {
		return class.parse_inlines(body)
	}

	prefix := body[:open_index]
	block := body[open_index:]
	depth := namu_ast_brace_delta(block)
	for depth > 0 && *index < len(lines) {
		block += "\n" + lines[*index]
		depth += namu_ast_brace_delta(lines[*index])
		*index++
	}
	if depth > 0 {
		// A block that never closes stays literal text.
		return class.parse_inlines(body)
	}

	block_lines := strings.Split(block, "\n")
	kind, attrs := parse_namu_middle_header(block_lines[0])

	raw := ""
	tail := ""
	_, header_tail, header_depth, header_closed := namu_literal_line_split(strings.TrimPrefix(block_lines[0], "{{{"), 1)
	if header_closed {
		raw = header_tail
	} else {
		line_depth := header_depth
		for _, line := range block_lines[1:] {
			text, next_tail, next_depth, line_closed := namu_literal_line_split(line, line_depth)
			line_depth = next_depth
			if line_closed {
				raw += text
				tail = next_tail
				break
			}
			raw += text + "\n"
		}
	}

	inlines := class.parse_inlines(prefix)
	inlines = append(inlines, &namu_inline_literal{kind: kind, attrs: attrs, raw: raw})
	if strings.TrimSpace(tail) != "" {
		inlines = append(inlines, class.parse_inlines(tail)...)
	}

	return inlines
}

func namu_ast_brace_delta(line string) int {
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

// namu_ast_macro_end returns the end offset of a macro call that starts at
// index, or -1. Table lexing must not split on the || that live inside a macro
// argument: the grammar help documents macro arguments as consuming their
// range before cells are delimited.
func namu_ast_macro_end(data string, index int) int {
	if index >= len(data) || data[index] != '[' {
		return -1
	}
	return macro.Macromark_call_end(data, index)
}

// namu_ast_row_closed reports whether accumulated table row text ends with a
// || outside any literal, which completes the row.
func namu_ast_row_closed(row_line string) bool {
	depth := 0
	outer_start := 0
	for index := 0; index < len(row_line); index++ {
		if macro_end := namu_ast_macro_end(row_line, index); macro_end > index {
			index = macro_end - 1
			continue
		}
		if row_line[index] == '\x02' {
			if close := namu_ast_raw_html_end(row_line, index); close > index {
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

// namu_ast_is_table_start reports whether a line opens a table, either with a
// || row or with a |caption| header.
func namu_ast_is_table_start(line string) bool {
	if strings.HasPrefix(line, "||") {
		return true
	}
	_, _, ok := namu_ast_table_caption(line)
	return ok
}

// namu_ast_table_caption extracts the caption of a |caption| header line and
// returns the caption with the rest of the line rewritten as a || row.
func namu_ast_table_caption(line string) (string, string, bool) {
	if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "||") {
		return "", line, false
	}
	caption_end := namu_ast_table_caption_end(line)
	if caption_end < 0 {
		return "", line, false
	}
	rest := line[caption_end+1:]
	if !strings.Contains(rest, "||") {
		return "", line, false
	}
	return strings.TrimSpace(line[1:caption_end]), "||" + rest, true
}

// namu_ast_table_caption_end returns the index of the caption's closing "|".
// An escaped pipe (\|) belongs to the caption text, so it is skipped.
func namu_ast_table_caption_end(line string) int {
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

// namu_ast_table_caption_only accepts a caption line without a row on the same
// line ("|caption|" followed by || rows on the next lines).
func namu_ast_table_caption_only(line string) (string, bool) {
	if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "||") {
		return "", false
	}
	caption_end := namu_ast_table_caption_end(line)
	if caption_end < 0 || strings.TrimSpace(line[caption_end+1:]) != "" {
		return "", false
	}
	caption := strings.TrimSpace(line[1:caption_end])

	return caption, caption != ""
}

// namu_ast_unescape_backslashes resolves \X escapes the way the legacy
// renderer's slash pass does: the backslash is consumed with the next character.
func namu_ast_unescape_backslashes(data string) string {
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

// namu_ast_brace_run counts the leading "{" characters of data.
func namu_ast_brace_run(data string) int {
	run := 0
	for run < len(data) && data[run] == '{' {
		run++
	}
	return run
}

// namu_ast_raw_html_end returns the offset of the \x03 that closes the raw HTML
// region opened at start, counting nested regions. Includes carry their own
// generated source, so the first \x03 is not always the right one.
func namu_ast_raw_html_end(data string, start int) int {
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

// namu_ast_split_anchor_escaped splits the page part from "#anchor" while
// honouring backslash escapes: "\#" belongs to the document name.
func namu_ast_split_anchor_escaped(target string) (string, string) {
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
	return main_target, "#" + shared.Namumark_url_parser(namu_ast_unescape_backslashes(anchor_text))
}

// namu_ast_link_end returns the offset of the ]] that closes a link, honouring
// nested [[...]] groups inside the label.
// namu_ast_closing_italic finds the offset of a closing two-character quote run
// that is not the start of a three-character run, so "”a”'b”'c”" keeps the
// bold inside the italic instead of closing the italic early.
func namu_ast_closing_italic(data string) int {
	// Bold is resolved before italic, so a triple quote run that will pair with a
	// later triple quote stays inside the italic text. A run without a partner
	// closes the italic with its first two quotes, like the legacy renderer
	// ("''x'''" -> italic(x) + "'").
	bold_depth := 0
	for offset := 0; offset+1 < len(data); offset++ {
		if data[offset] == '\\' {
			// An escaped character is literal, so it never closes the emphasis.
			offset++
			continue
		}
		if skipped, ok := namu_ast_skip_inline_atom(data, offset); ok {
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
			// This run closes the bold pair the scanner already skipped.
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

// namu_ast_link_end returns the offset of the ]] that closes a link.
//
// The target before the first unescaped | is a subgrammar that cannot contain
// nested [[...]] links, so the first ]] closes the link there. This matches the
// seed: [[안녕[[하세요]]히히]] renders as the link "안녕[[하세요" followed by the
// text "히히]]". Once a | starts the label, the label is NamuMark and may
// contain nested [[links]], so its closing ]] is matched with a depth counter.
func namu_ast_link_end(data string) int {
	pipe := -1
	for index := 2; index+1 < len(data); index++ {
		// An escaped character is literal, including \] and \[.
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
			// A macro inside a label owns its brackets, so skip the whole group
			// instead of reading its closing bracket as the end of the link.
			nested := 0
			for ; index < len(data); index++ {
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

// namu_ast_trim_label_colon drops the leading ":" used to link to a category or
// file page instead of declaring it.
func namu_ast_trim_label_colon(label string) string {
	trimmed := strings.TrimSpace(label)
	lower := strings.ToLower(trimmed)
	for _, prefix := range []string{":분류:", ":category:", ":파일:", ":file:"} {
		if strings.HasPrefix(lower, prefix) {
			return trimmed[1:]
		}
	}
	return label
}

// namu_ast_int parses a decimal integer, returning 0 for invalid input.
func namu_ast_int(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return parsed
}

func parse_namu_ast_heading(line string) (*namu_heading, bool) {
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

func parse_namu_middle_header(line string) (string, string) {
	body := strings.TrimPrefix(line, "{{{")
	body = strings.TrimPrefix(body, "!")
	body = strings.TrimPrefix(body, "#!")
	// The header name ends at the first blank or at a tag, so "#!html<span>" keeps
	// "html" as its kind and the tag as its body.
	if space := strings.IndexAny(body, " \t\n<"); space >= 0 {
		return strings.ToLower(body[:space]), strings.TrimSpace(body[space:])
	}
	return strings.ToLower(strings.TrimSuffix(body, "}}}")), ""
}

func (class *namu_ast) apply_table_options(table *namu_table, line string) {
	body := strings.TrimPrefix(strings.TrimSpace(line), "||")
	for _, cell_part := range split_namu_table_cells(body) {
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
					// A light/dark pair is resolved and the value is filtered like
					// every other style, so a document cannot inject declarations.
					if color := namu_ast_color_value(value, class.get_render_setting("main_css_darkmode")); color != "" {
						table.style += "background:" + color + ";"
					}
				case "tablecolor":
					if color := namu_ast_color_value(value, class.get_render_setting("main_css_darkmode")); color != "" {
						table.style += "color:" + color + ";"
					}
				case "tablebordercolor":
					// A light/dark pair must be resolved before it becomes a CSS
					// shorthand value; keeping both channels produces invalid CSS.
					if color := namu_ast_color_value(value, class.get_render_setting("main_css_darkmode")); color != "" {
						table.style += "border:2px solid " + color + ";"
					}
				}
			}
		}
	}
}

// namu_ast_color_value mirrors the legacy table colour handling.
// namu_ast_color_value resolves a light/dark color pair. A single value is used
// in both modes; with two values the active theme picks its own channel, like
// the grammar help describes.
func namu_ast_color_value(value string, darkmode string) string {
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

// namu_ast_table_parameter applies one <...> table parameter. It reports
// whether the parameter was understood, matching the legacy renderer so that
// unknown tags stay part of the cell content.
func namu_ast_table_parameter(parameter string, row_style *string, cell_style *string, col_style *string, colspan *string, rowspan *string, align *string, row_condition *string, darkmode string) bool {
	recognized := false
	// The caller already passes a single <...> group, so the value may itself
	// contain "<" (rowif comparisons) and must not be split again.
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
			if color := namu_ast_color_value(option, darkmode); color != "" {
				*cell_style += property + ":" + color + ";"
			}
			recognized = true
		case "colbgcolor", "colcolor":
			property := "background"
			if name == "colcolor" {
				property = "color"
			}
			if color := namu_ast_color_value(option, darkmode); color != "" {
				*col_style += property + ":" + color + ";"
			}
			recognized = true
		case "rowbgcolor", "rowcolor":
			property := "background"
			if name == "rowcolor" {
				property = "color"
			}
			if color := namu_ast_color_value(option, darkmode); color != "" {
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
			// <rowif=expression> guards the whole row; the expression grammar is
			// the same one used by {{{#!if}}}.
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
				if color := namu_ast_color_value(name, darkmode); color != "" {
					*cell_style += "background:" + color + ";"
				}
				recognized = true
			}
		}
	}
	return recognized
}

func (class *namu_ast) parse_table_row(line string) namu_table_row {
	row := namu_table_row{}
	body := strings.TrimPrefix(line, "||")
	body = strings.TrimSuffix(body, "||")
	parts := split_namu_table_cells(body)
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
			// Keep the text after the attribute as-is: a newline there is the
			// cell's trailing break, exactly like the legacy renderer.
			trimmed = trimmed[end+1:]
			if !namu_ast_table_parameter(attribute, &row.style, &cell_style, &col_style, &colspan, &rowspan, &align, &row.condition, class.get_render_setting("main_css_darkmode")) {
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
		cell.blocks = class.parse_document(strings.Trim(trimmed, "\n")).blocks
		row.cells = append(row.cells, cell)
	}
	return row
}

// split_namu_table_cells splits on || while ignoring separators inside literal
// blocks so cell content keeps its literal text.
func split_namu_table_cells(data string) []string {
	parts := []string{}
	current := strings.Builder{}
	depth := 0
	for index := 0; index < len(data); index++ {
		// An escaped character (\X) is hidden by the legacy renderer before it
		// splits cells, so it never forms a || separator or a brace.
		if data[index] == '\\' && index+1 < len(data) {
			current.WriteString(data[index : index+2])
			index++
			continue
		}
		// Macro arguments are consumed before cells, so their || never splits.
		if macro_end := namu_ast_macro_end(data, index); macro_end > index {
			current.WriteString(data[index:macro_end])
			index = macro_end - 1
			continue
		}
		// Expanded include output is opaque raw HTML: its || belongs to content.
		if data[index] == '\x02' {
			if close := namu_ast_raw_html_end(data, index); close > index {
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

// namu_inline_multiline_shebang reports whether a shebang group may span lines
// in the middle of a text line. #!wiki keeps its block form so tables, rules
// and lists inside its body still render as blocks.
func namu_inline_multiline_shebang(header string) bool {
	lower := strings.ToLower(strings.TrimSpace(header))

	for _, prefix := range []string{"#!if", "#!dark", "#!white", "#!folding", "#!wiki"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}

	return false
}

// namu_ast_closing_quote_run finds the offset of a closing quote run of the
// given length. Links and escaped characters are skipped the way the legacy
// renderer resolves them first, so "”'[[문서|{{{#fff ”'굵게”' }}}]]”'" keeps
// the label intact.
func namu_ast_closing_quote_run(data string, size int) int {
	closing := strings.Repeat("'", size)
	for offset := 0; offset+size <= len(data); offset++ {
		if data[offset] == '\\' {
			offset++
			continue
		}
		if skipped, ok := namu_ast_skip_inline_atom(data, offset); ok {
			// Links, footnotes and middle groups own their own emphasis, like the
			// legacy renderer which resolves them before text emphasis.
			offset += skipped - 1
			continue
		}
		if strings.HasPrefix(data[offset:], closing) {
			return offset
		}
	}
	return -1
}

// namu_ast_skip_inline_atom returns the length of an inline construct that owns
// its own emphasis: a link, a footnote or a middle group.
func namu_ast_skip_inline_atom(data string, offset int) (int, bool) {
	rest := data[offset:]
	switch {
	case strings.HasPrefix(rest, "[["):
		if end := namu_ast_link_end(rest); end >= 0 {
			return end + 1, true
		}
	case strings.HasPrefix(rest, "[*"):
		if end := namu_footnote_end(rest); end > 2 {
			return end + 1, true
		}
	case strings.HasPrefix(rest, "{{{"):
		if end := namu_middle_end(rest[3:]); end >= 0 {
			return 3 + end + 3, true
		}
	}
	return 0, false
}

// namu_middle_end_escaped finds the closing brace run while skipping escaped
// characters. Colour and size middles ("{{{#blue \{{{ \}}}}}") show literal
// braces through escapes, while a plain code span closes at the first "}}}" even
// when a backslash precedes it.
func namu_middle_end_escaped(data string) int {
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

// namu_middle_style_header reports whether the text after "{{{" starts a colour,
// size, superscript or subscript middle group.
func namu_middle_style_header(data string) bool {
	trimmed := strings.TrimLeft(data, " \t")
	if trimmed == "" {
		return false
	}

	return strings.ContainsRune("#+-.,", rune(trimmed[0]))
}

// namu_ast_closing_marker finds the closing marker of an inline pair. The body
// may not cross a raw newline (the legacy renderer applies these markers to a
// single text line) but may contain links, footnotes and middle groups, which it
// resolves first.
func namu_ast_closing_marker(data string, marker string) int {
	for offset := 0; offset+len(marker) <= len(data); offset++ {
		if data[offset] == '\\' {
			offset++
			continue
		}
		if data[offset] == '\n' {
			return -1
		}
		if skipped, ok := namu_ast_skip_inline_atom(data, offset); ok {
			offset += skipped - 1
			continue
		}
		if strings.HasPrefix(data[offset:], marker) {
			return offset
		}
	}
	return -1
}
