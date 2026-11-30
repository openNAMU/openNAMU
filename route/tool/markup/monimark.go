package markup

import (
	"regexp"
	"strconv"
	"strings"
)

// Monimark converts MoniWiki's MoniMark into NamuMark so one renderer serves
// both markups. The converter only rewrites syntax MoniMark and NamuMark spell
// differently; everything else passes through and is parsed by the NamuMark
// renderer.
func Monimark(data string) string {
	data = strings.ReplaceAll(data, "\r\n", "\n")
	data = strings.ReplaceAll(data, "\r", "\n")

	// Code regions are extracted first: their bodies are literal and must not be
	// touched by the line or inline rules below.
	data, code_list := monimark_take_code(data)

	lines := strings.Split(data, "\n")
	out := make([]string, 0, len(lines))
	caption := ""
	pending_list_start := ""

	for index := 0; index < len(lines); index++ {
		line := lines[index]

		// A trailing "&" joins the next line (MoniMark line continuation).
		for strings.HasSuffix(line, "&") && index+1 < len(lines) {
			line = strings.TrimSuffix(line, "&") + " " + lines[index+1]
			index++
		}

		if strings.TrimSpace(line) == "" {
			out = append(out, "")
			caption = ""
			pending_list_start = ""
			continue
		}

		// Table caption: "| caption |" on the line before the table rows.
		if caption_match := monimark_caption_regex.FindStringSubmatch(line); caption_match != nil {
			caption = caption_match[1]
			continue
		}

		if strings.HasPrefix(strings.TrimSpace(line), "||") {
			table_line := caption_prefix(caption) + monimark_table_line(line)
			if caption != "" || strings.HasPrefix(strings.TrimSpace(line), "||") {
				out = append(out, table_line)
			}
			caption = ""
			pending_list_start = ""
			continue
		}

		if monimark_column_list_regex.MatchString(line) {
			// MoniMark needs a leading space for lists, so a marker in column 0
			// is plain text there and is escaped for NamuMark.
			out = append(out, monimark_inline("\\"+line))
			continue
		}

		if marker := monimark_list_regex.FindStringSubmatch(line); marker != nil {
			item := "1."
			if marker[2] == "" {
				item = "*"
			} else if marker[3] != "" {
				// MoniMark repeats the number on every item; NamuMark wants "1."
				// for each item and keeps a start value only on the first one.
				if number, err := strconv.Atoi(marker[3]); err == nil && number > 1 && pending_list_start == "" {
					item = "1.#" + strconv.Itoa(number)
					pending_list_start = item
				}
			}
			out = append(out, marker[1]+item+" "+monimark_inline(marker[4]))
			continue
		}

		if quote_match := monimark_quote_regex.FindStringSubmatch(line); quote_match != nil {
			if quote_match[3] != "" {
				// MoniMark allows a class on the quote marker; NamuMark quotes
				// have no class, so only the marker depth is kept.
				text := strings.TrimLeft(quote_match[4], " \t")
				line = quote_match[1] + quote_match[2]
				if text != "" {
					line += " " + text
				}
			}
			out = append(out, monimark_inline(line))
			continue
		}

		if monimark_rule_regex.MatchString(line) || monimark_is_heading(line) || strings.HasPrefix(strings.TrimSpace(line), "##") {
			out = append(out, line)
			pending_list_start = ""
			continue
		}

		if strings.HasPrefix(strings.TrimSpace(line), "=") && strings.HasSuffix(strings.TrimSpace(line), "=") {
			// "====" alone is MoniMark's clear-break directive, not a heading.
			if monimark_clear_regex.MatchString(strings.TrimSpace(line)) {
				out = append(out, `{{{#!html <br clear="all">}}}`)
				continue
			}
		}

		// Indented text is a paragraph in MoniMark; NamuMark keeps no indent.
		line = strings.TrimLeft(line, " \t")
		line = monimark_inline(line)

		// Consecutive text lines join into one paragraph (MoniMark treats a single
		// newline as a space; NamuMark would turn it into <br>).
		if len(out) > 0 && out[len(out)-1] != "" && !monimark_block_line(out[len(out)-1]) {
			out[len(out)-1] += " " + line
			continue
		}
		out = append(out, line)
	}

	return monimark_restore_code(strings.Join(out, "\n"), code_list)
}

var (
	monimark_caption_regex     = regexp.MustCompile(`^\s*\|([^|]*)\|\s*$`)
	monimark_column_list_regex = regexp.MustCompile(`^(?:\*[ \t]|[0-9]+\.[ \t]|[A-Za-z]+\.[ \t])`)
	monimark_list_regex        = regexp.MustCompile(`^([ \t]*)(?:\*|([1-9][0-9]*|[A-Za-z]+)\.)(?:#([0-9]+))?[ \t]+(.*)$`)
	monimark_quote_regex       = regexp.MustCompile(`^([ \t]*)(>+)(\.\w+)?[ \t]?(.*)$`)
	monimark_rule_regex        = regexp.MustCompile(`^[ \t]*-{4,}\s*$`)
	monimark_clear_regex       = regexp.MustCompile(`^={4,}$`)

	monimark_code_regex    = regexp.MustCompile(`\{\{\{|\}\}\}`)
	monimark_inline_url    = regexp.MustCompile(`\[([a-zA-Z][a-zA-Z0-9+.-]*://[^\s\]]+)(?:\s+([^\]]+))?\]`)
	monimark_quoted_label  = regexp.MustCompile(`\[\[\s*"([^"]*)"\s*([^\]]*)\]\]`)
	monimark_anchor_macro  = regexp.MustCompile(`\[#([^\]]+)\]`)
	monimark_backtick_code = regexp.MustCompile("`([^`'\n]+)`")
	monimark_bare_url      = regexp.MustCompile(`(^|[\s(])(https?://[^\s<>\[\]"']+)`)
	monimark_cell_pipe     = regexp.MustCompile(`\|{4,}`)
	monimark_header_cell   = regexp.MustCompile(`<!\s*>`)
	monimark_angle_macro   = regexp.MustCompile(`<<([A-Za-z0-9_]+)(\(([^>]*)\))?>>`)
	monimark_noarg_macro   = regexp.MustCompile(`\[\[([A-Za-z0-9_]+)\]\]`)
	monimark_bracket_macro = regexp.MustCompile(`\[\[([A-Za-z0-9_]+)\(([^\]]*)\)\]\]`)
)

// monimark_take_code replaces code regions with placeholders so the line rules
// never touch their bodies.
func monimark_take_code(data string) (string, []string) {
	code_list := []string{}
	var builder strings.Builder
	index := 0
	for index < len(data) {
		start := strings.Index(data[index:], "{{{")
		if start < 0 {
			builder.WriteString(data[index:])
			break
		}
		start += index
		end := monimark_code_end(data[start+3:])
		if end < 0 {
			builder.WriteString(data[index:])
			break
		}
		builder.WriteString(data[index:start])
		body := data[start+3 : start+3+end]
		builder.WriteString("\x01" + strconv.Itoa(len(code_list)) + "\x01")
		code_list = append(code_list, monimark_code_body(body))
		index = start + 3 + end + 3
	}

	// "{{| ... |}}" is MoniMark's alternative code block delimiter.
	return builder.String(), code_list
}

// monimark_code_end finds the closing }}} of a code region, honouring nesting.
func monimark_code_end(data string) int {
	depth := 0
	for index := 0; index+2 < len(data)+1; index++ {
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

// monimark_code_body rewrites the processor header of a code region.
func monimark_code_body(body string) string {
	first_line := body
	rest := ""
	if newline := strings.IndexByte(body, '\n'); newline >= 0 {
		first_line = body[:newline]
		rest = body[newline:]
	}

	trimmed := strings.TrimSpace(first_line)
	switch {
	case strings.HasPrefix(trimmed, "#!monimarkup"):
		// MoniWiki's own markup inside a block behaves like our #!wiki block.
		options := monimark_wiki_options(strings.TrimSpace(strings.TrimPrefix(trimmed, "#!monimarkup")))
		return "#!wiki " + options + rest
	case strings.HasPrefix(trimmed, "#!html"), strings.HasPrefix(trimmed, "#!syntax"), trimmed == "":
		return body
	case strings.HasPrefix(trimmed, "#!"):
		// Plugins without a NamuMark counterpart stay visible as plain code.
		return "#!syntax text" + rest
	case strings.HasPrefix(trimmed, ":"):
		return "#!wiki " + monimark_wiki_options(strings.TrimPrefix(trimmed, ":")) + rest
	}

	// Textile-like inline styling: "{{{ {color:red} text }}}" carries no
	// NamuMark equivalent, so only the text is kept.
	if match := regexp.MustCompile(`^\s*\{[^{}]*\}\s*`).FindStringIndex(body); match != nil && strings.Contains(body, "}") {
		return body[match[1]:]
	}

	return body
}

// monimark_wiki_options converts MoniMark block options (".class", "id=..") into
// NamuMark #!wiki options.
func monimark_wiki_options(options string) string {
	result := ""
	for _, part := range strings.Fields(options) {
		switch {
		case strings.HasPrefix(part, "."):
			result += ` class="` + strings.TrimPrefix(part, ".") + `"`
		case strings.HasPrefix(part, "#"):
			result += ` class="` + strings.TrimPrefix(part, "#") + `"`
		case strings.HasPrefix(part, "style="), strings.HasPrefix(part, "class="), strings.HasPrefix(part, "tag="):
			result += " " + part
		}
	}
	return strings.TrimSpace(result)
}

// monimark_table_line rewrites MoniMark table markup: cell spans, header cells.
func monimark_table_line(line string) string {
	line = monimark_header_cell.ReplaceAllString(line, "")
	line = monimark_cell_pipe.ReplaceAllStringFunc(line, func(run string) string {
		span := strconv.Itoa(len(run) / 2)
		if span == "1" {
			return "||"
		}
		return "||<-" + span + ">"
	})
	return monimark_inline(line)
}

// caption_prefix puts a MoniMark table caption on the first table row, the form
// the NamuMark renderer reads.
func caption_prefix(caption string) string {
	if strings.TrimSpace(caption) == "" {
		return ""
	}
	return "| " + strings.TrimSpace(caption) + " |"
}

// monimark_block_line reports whether a produced line is a block that must not be
// joined with the next text line.
func monimark_block_line(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return true
	}
	switch {
	case strings.HasPrefix(trimmed, "*"), strings.HasPrefix(trimmed, "|"),
		strings.HasPrefix(trimmed, ">"), strings.HasPrefix(trimmed, "##"),
		strings.HasPrefix(trimmed, "\x01"):
		return true
	}
	return monimark_rule_regex.MatchString(trimmed) || monimark_is_heading(trimmed) ||
		strings.HasPrefix(line, "1.") || monimark_list_regex.MatchString(line)
}

// monimark_inline converts the inline syntax that differs between the two
// markups.
func monimark_inline(data string) string {
	data = monimark_inline_url.ReplaceAllStringFunc(data, func(match string) string {
		parts := monimark_inline_url.FindStringSubmatch(match)
		label := strings.TrimSpace(parts[2])
		if label == "" {
			return "[[" + parts[1] + "]]"
		}
		return "[[" + parts[1] + "|" + label + "]]"
	})
	data = monimark_quoted_label.ReplaceAllStringFunc(data, func(match string) string {
		parts := monimark_quoted_label.FindStringSubmatch(match)
		label := strings.TrimSpace(parts[2])
		if label == "" {
			return "[[" + parts[1] + "]]"
		}
		return "[[" + parts[1] + "|" + label + "]]"
	})
	data = monimark_anchor_macro.ReplaceAllString(data, "[anchor($1)]")
	data = monimark_bracket_macro.ReplaceAllStringFunc(data, func(match string) string {
		parts := monimark_bracket_macro.FindStringSubmatch(match)
		return monimark_macro(parts[1], parts[2], match)
	})
	data = monimark_noarg_macro.ReplaceAllStringFunc(data, func(match string) string {
		name := strings.Trim(match, "[]")
		switch strings.ToLower(name) {
		case "tableofcontents":
			return "[tableofcontents]"
		case "toc":
			return "[toc]"
		case "br":
			return "[br]"
		case "date", "datetime":
			return "[" + strings.ToLower(name) + "]"
		}
		return match
	})
	data = monimark_angle_macro.ReplaceAllStringFunc(data, func(match string) string {
		parts := monimark_angle_macro.FindStringSubmatch(match)
		return monimark_macro(parts[1], parts[3], match)
	})
	data = monimark_bare_url.ReplaceAllString(data, "$1[[$2]]")
	data = monimark_backtick_code.ReplaceAllString(data, "{{{$1}}}")
	data = monimark_caret(data)
	data = monimark_five_quotes(data)
	data = monimark_escape(data)
	return data
}

// monimark_macro maps MoniMark macro calls to their NamuMark spelling.
func monimark_macro(name string, args string, original string) string {
	lower := strings.ToLower(name)
	switch lower {
	case "include":
		return "[include(" + args + ")]"
	case "tableofcontents":
		return "[tableofcontents]"
	case "toc":
		return "[toc]"
	case "footnote":
		return "[* " + args + "]"
	case "anchor":
		return "[anchor(" + args + ")]"
	case "br":
		return "[br]"
	case "date", "datetime":
		if args == "" {
			return "[" + lower + "]"
		}
		return "[" + lower + "(" + args + ")]"
	}
	// MoniMark treats an unknown macro call as a page link, which is what the
	// bracket form already means, so the original text is kept.
	return original
}

// monimark_escape turns MoniMark's "!" escape prefix into the NamuMark "\\".
func monimark_escape(data string) string {
	var builder strings.Builder
	for index := 0; index < len(data); index++ {
		char := data[index]
		if char == '!' && index+1 < len(data) {
			next := data[index+1]
			if next >= 'A' && next <= 'Z' {
				// MoniMark uses "!" to cancel CamelCase links; NamuMark has no
				// CamelCase rule, so the marker is dropped.
				builder.WriteByte(next)
				index++
				continue
			}
			if strings.ContainsRune("[{'''\"*_=~^,:|-]", rune(next)) {
				builder.WriteByte('\\')
				builder.WriteByte(next)
				index++
				continue
			}
		}
		builder.WriteByte(char)
	}
	return builder.String()
}

// monimark_restore_code puts the rewritten code regions back.
func monimark_restore_code(data string, code_list []string) string {
	for index, body := range code_list {
		data = strings.Replace(data, "\x01"+strconv.Itoa(index)+"\x01", "{{{"+body+"}}}", 1)
	}
	return data
}

// monimark_is_heading reports whether the line is a MoniMark heading: symmetric
// "=" runs around the title, separated by spaces.
func monimark_is_heading(line string) bool {
	trimmed := strings.TrimSpace(line)
	level := 0
	for level < len(trimmed) && trimmed[level] == '=' {
		level++
	}
	if level < 1 || level > 6 || level >= len(trimmed) {
		return false
	}
	if trimmed[level] != ' ' && trimmed[level] != '\t' {
		return false
	}
	closing := 0
	for index := len(trimmed) - 1; index >= 0 && trimmed[index] == '='; index-- {
		closing++
	}
	if closing != level {
		return false
	}
	title := strings.TrimSpace(trimmed[level : len(trimmed)-closing])
	return title != ""
}

// monimark_caret converts MoniMark's single-caret superscript ("^x^") to the
// NamuMark double carets, leaving existing "^^x^^" untouched.
func monimark_caret(data string) string {
	var builder strings.Builder
	for index := 0; index < len(data); index++ {
		if data[index] != '^' {
			builder.WriteByte(data[index])
			continue
		}
		if index+1 < len(data) && data[index+1] == '^' {
			builder.WriteString("^^")
			index++
			continue
		}
		end := index + 1
		for end < len(data) && data[end] != '^' && data[end] != '\n' && data[end] != ' ' && data[end] != '\t' {
			end++
		}
		if end > index+1 && end < len(data) && data[end] == '^' && !(end+1 < len(data) && data[end+1] == '^') {
			builder.WriteString("^^" + data[index+1:end] + "^^")
			index = end
			continue
		}
		builder.WriteByte(data[index])
	}
	return builder.String()
}
