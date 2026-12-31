package namumark

import (
	"database/sql"
	"encoding/json"
	"regexp"
	"strings"

	"opennamu/route/tool"
	backlink_parser "opennamu/route/tool/markup/backlink"
	"opennamu/route/tool/markup/macro"
	"opennamu/route/tool/markup/shared"
)

func Namumark_ast_translate(db *sql.DB, doc_name string, data string, render_type string, parameter map[string]any, requester string) string {
	seed := data
	if parameter == nil {
		parameter = map[string]any{}
	}
	source_parameter := parameter
	if custom_parameter, ok := parameter[Namu_ast_parameter_source_key].(map[string]any); ok && custom_parameter != nil {
		source_parameter = custom_parameter
	}
	data = shared.Namumark_render_parameter_data(strings.ReplaceAll(data, "\r\n", "\n"), source_parameter)
	return Namu_ast_translate_inner(db, doc_name, data, render_type, parameter, requester, 0, map[string]int{}, seed)
}

func Namu_ast_category_heading_tail(blocks []namu_node) bool {
	heading_seen := false
	var last namu_node
	for _, block := range blocks {
		switch block.(type) {
		case *namu_category:
			continue
		case *namu_heading:
			heading_seen = true
		}
		last = block
	}
	if !heading_seen || last == nil {
		return false
	}
	switch last.(type) {
	case *namu_heading, *namu_list, *namu_quote, *namu_rule:
		return false
	}
	return true
}

const namu_ast_page_name_key = "__opennamu_page_name"
const Namu_ast_parameter_source_key = "__opennamu_parameter_source"

var namu_ast_internal_marker_remover = strings.NewReplacer(
	"\x00", "",
	"\x01", "",
	"\x02", "",
	"\x03", "",
	"\x04", "",
	"\x06", "",
	"\x07", "",
)

func Namu_ast_remove_internal_markers(data string) string {
	return namu_ast_internal_marker_remover.Replace(data)
}

func Namu_ast_translate_inner(db *sql.DB, doc_name string, data string, render_type string, parameter map[string]any, requester string, depth int, counts map[string]int, seed string) string {
	data = Namu_ast_remove_internal_markers(data)
	seed = Namu_ast_remove_internal_markers(seed)
	limited_render := render_type == "thread" || render_type == "bbs"
	category_trailing := false
	category_trailing_newline := false
	if lines := strings.Split(seed, "\n"); len(lines) > 0 {

		is_category_line := func(line string) bool {
			rest := strings.TrimSpace(line)
			matched := false
			for strings.HasPrefix(rest, "[[") {
				end := strings.Index(rest, "]]")
				if end < 0 {
					break
				}
				lower := strings.ToLower(strings.TrimSpace(rest[2:end]))
				if !strings.HasPrefix(lower, "분류:") && !strings.HasPrefix(lower, "category:") {
					break
				}
				matched = true
				rest = strings.TrimSpace(rest[end+2:])
			}
			return matched && rest == ""
		}
		last_content := len(lines) - 1
		for last_content >= 0 && strings.TrimSpace(lines[last_content]) == "" {
			last_content--
		}
		if last_content >= 0 && is_category_line(lines[last_content]) {
			category_trailing = true
			if strings.HasSuffix(seed, "\n") {
				category_trailing_newline = true
			}
		}
	}
	redirect_prefix := ""
	if render_type != "inter" && !limited_render {
		lines := strings.SplitN(data, "\n", 2)
		if len(lines) >= 1 {
			trimmed := strings.TrimSpace(lines[0])
			lower := strings.ToLower(trimmed)
			prefix := ""
			if strings.HasPrefix(lower, "#redirect ") {
				prefix = "#redirect "
			} else if strings.HasPrefix(lower, "#넘겨주기 ") {
				prefix = "#넘겨주기 "
			}
			if prefix != "" {
				target := tool.HTML_unescape(strings.TrimSpace(trimmed[len(prefix):]))
				target = strings.TrimSuffix(strings.TrimPrefix(target, "[["), "]]")
				if pipe := strings.IndexByte(target, '|'); pipe >= 0 {
					target = target[:pipe]
				}
				main_target, anchor := shared.Namumark_split_anchor(target)
				link := main_target + anchor
				if shared.Namumark_is_interwiki_link(main_target) {
					parts := strings.SplitN(main_target, ":", 3)
					if len(parts) == 3 {
						page, page_anchor := shared.Namumark_split_anchor(parts[2])
						if interlink, ok := shared.Namumark_interwiki_link(db, parts[1], page, page_anchor); ok {
							link = interlink
						} else {
							link = ""
						}
					}
				} else if !shared.Namumark_is_external_link(main_target) {

					resolved := shared.Namumark_normalize_target(doc_name, main_target)
					if db != nil {
						if actual, found := shared.Find_namumark_document_db(db, resolved); found {
							resolved = actual
						}
					}
					link = "/w_from/" + shared.Namumark_url_parser(resolved) + anchor
				}
				if depth > 0 {

					return ""
				}
				redirect_prefix = shared.Macromark_simple_link_html(link, "(GO)", "")
				data = ""
				if len(lines) > 1 {
					if strings.TrimSpace(lines[1]) == "" {

						return redirect_prefix + strings.Repeat("<br>", 1+strings.Count(lines[1], "\n"))
					}
					redirect_prefix += "\n"
					data = lines[1]
				}
			}
		}
	}

	if strings.Contains(data, "##") {
		lines := strings.Split(data, "\n")
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.HasPrefix(line, "##") && len(line) > 2 {
				continue
			}
			kept = append(kept, line)
		}
		data = strings.Join(kept, "\n")
	}

	page_name := doc_name
	if parameter != nil {
		if inherited, ok := parameter[namu_ast_page_name_key].(string); ok && inherited != "" {
			page_name = inherited
		} else {
			parameter[namu_ast_page_name_key] = doc_name
		}
	}

	data = Namu_ast_expand_includes(db, doc_name, data, render_type, parameter, requester, depth, counts)
	if strings.TrimSpace(data) == "" && data != "" {
		return shared.Namumark_html_escape(data)
	}
	class := &namu_ast{
		doc_name:    doc_name,
		page_name:   page_name,
		render_type: render_type,
		inlines:     &namu_inline_parser{},
		db:          db,
		data:        seed,
		parameter:   parameter,
	}

	document := class.Parse_document(data)

	category_heading_tail := Namu_ast_category_heading_tail(document.blocks)
	source := redirect_prefix + document.Namu_source(class)
	if len(class.categories) > 0 && render_type != "include" && render_type != "inter" && !limited_render {
		separator := `<hr class="main_hr">`
		if class.Get_render_setting("main_css_category_set") == "bottom" {
			separator = `<hr>`
		}
		category_title := "category"
		if db != nil {
			category_title = tool.Get_language(db, "category", true)
		}
		source += shared.Macromark_late_block_start + separator + `<div class="opennamu_category" id="cate">` + shared.Namumark_html_escape(category_title) + " : "
		for index, category := range class.categories {
			if index > 0 {
				source += " | "
			}
			classes := []string{}
			if category.blur {
				classes = append(classes, "opennamu_category_blur")
			}
			if db != nil && category.name == "" {
				classes = append(classes, "opennamu_not_exist_link")
			} else if db != nil {
				if _, exists := shared.Find_namumark_document_db(db, "category:"+category.name); !exists {
					classes = append(classes, "opennamu_not_exist_link")
				}
			}
			class_name := ""
			if len(classes) > 0 {
				class_name = ` class="` + strings.Join(classes, " ") + `"`
			}
			label := shared.Namumark_html_escape(category.name)
			category_url := "category:" + shared.Namumark_url_parser(category.name)
			source += `<a` + class_name + ` title="` + label + `" href="` + shared.Namumark_html_escape(tool.Url_with_base_path("/w/"+category_url)) + `">` + label + `</a>`
		}
		source += "</div>" + shared.Macromark_late_block_end

		source = strings.Replace(source, "\n"+shared.Macromark_late_block_start, shared.Macromark_late_block_start, 1)
		if category_trailing_newline {

			source = strings.Replace(source, shared.Macromark_late_block_start, "<br>"+shared.Macromark_late_block_start, 1)
		}
		if category_trailing && category_heading_tail && !category_trailing_newline {

			source = strings.Replace(source, shared.Macromark_late_block_start, "<br>"+shared.Macromark_late_block_start, 1)
		}
	}
	if render_type != "include" && render_type != "inter" && !limited_render {
		if block := class.Footnote_block_html(); block != "" {
			source = strings.TrimSuffix(source, "\n")
			source += shared.Macromark_late_block_start + block + shared.Macromark_late_block_end
		}
	}
	_ = strings.TrimSpace
	return source
}

type namumark_backlink struct {
	target    string
	link_type string
	data      string
}

func Render_namumark(
	db *sql.DB,
	doc_name string,
	data string,
	render_type string,
	parameter map[string]any,
	include_depth int,
	collect_only bool,
) map[string]any {
	return Render_namumark_with_requester(db, doc_name, data, render_type, parameter, include_depth, collect_only, "")
}

func Render_namumark_with_requester(
	db *sql.DB,
	doc_name string,
	data string,
	render_type string,
	parameter map[string]any,
	include_depth int,
	collect_only bool,
	trusted_requester string,
) map[string]any {
	entries, link_count, redirect := backlink_parser.Collect_namumark(db, doc_name, data)
	if render_type == "thread" || render_type == "bbs" {
		redirect = false
	}
	backlinks := make([]namumark_backlink, 0, len(entries))
	for _, entry := range entries {
		backlinks = append(backlinks, namumark_backlink{target: entry.Target, link_type: entry.Type, data: entry.Data})
	}
	result := map[string]any{
		"data":       "",
		"js_data":    "",
		"backlinks":  backlinks,
		"link_count": link_count,
		"redirect":   redirect,
	}
	if collect_only {
		return result
	}
	if parameter == nil {
		parameter = map[string]any{}
	}
	include := ""
	ast_render_type := render_type
	if include_depth > 0 {
		include = "1"
		if ast_render_type == "view" || ast_render_type == "normal" {
			ast_render_type = "include"
		}
	}
	source := Namumark_ast_translate(db, doc_name, data, ast_render_type, parameter, trusted_requester)
	rendered := macro.Macromark_new_escaped(db, map[string]string{
		"data":          source,
		"doc_name":      doc_name,
		"footnote_seed": data,
		"render_name":   "",
		"render_type":   render_type,
		"from":          "",
		"include":       include,
	}, "html", parameter).Main()
	result["data"] = rendered.Data
	result["js_data"] = rendered.Js_data
	return result
}

var namu_ast_include_start_regex = regexp.MustCompile(`(?i)\[include\(`)

func Namu_ast_include_spans(data string) [][2]int {
	spans := [][2]int{}
	search := 0
	for search < len(data) {
		location := namu_ast_include_start_regex.FindStringIndex(data[search:])
		if location == nil {
			break
		}
		start := search + location[0]
		scan := start + len("[include(")
		bracket_depth := 0
		end := -1
		for scan < len(data) {
			if data[scan] == '\n' {
				break
			}
			if data[scan] == '\\' && scan+1 < len(data) && data[scan+1] != '\n' {
				scan += 2
				continue
			}
			if bracket_depth == 0 && data[scan] == ')' && scan+1 < len(data) && data[scan+1] == ']' {
				end = scan + 2
				break
			}
			if data[scan] == '[' {
				bracket_depth++
			} else if data[scan] == ']' && bracket_depth > 0 {
				bracket_depth--
			}
			scan++
		}
		if end >= 0 {
			spans = append(spans, [2]int{start, end})
			search = end
			continue
		}
		search = start + 1
	}
	return spans
}

func Namu_ast_literal_mask(data string) []bool {
	mask := make([]bool, len(data))
	for index := 0; index+3 <= len(data); index++ {
		if !strings.HasPrefix(data[index:], "{{{") || strings.HasPrefix(data[index+3:], "#!") {
			continue
		}

		if Namu_ast_is_style_middle(data[index:]) {
			continue
		}
		depth := 1
		scan := index + 3
		for scan+3 <= len(data) {
			if strings.HasPrefix(data[scan:], "{{{") {
				depth++
				scan += 3
				continue
			}
			if strings.HasPrefix(data[scan:], "}}}") {
				depth--
				scan += 3
				if depth == 0 {
					break
				}
				continue
			}
			scan++
		}
		if depth != 0 {
			continue
		}
		for mark := index; mark < scan && mark < len(mask); mark++ {
			mask[mark] = true
		}
		index = scan - 1
	}
	return mask
}

var Namumark_include_render_hook func(db *sql.DB, doc_name string, requester string, actual string, parameter map[string]any, depth int, counts map[string]int) (string, bool)

func Namu_ast_expand_includes(db *sql.DB, doc_name string, data string, render_type string, parameter map[string]any, requester string, depth int, counts map[string]int) string {
	if depth >= 8 || db == nil {
		return data
	}
	matches := Namu_ast_include_spans(data)
	if len(matches) == 0 {
		return data
	}
	limited_render := render_type == "thread" || render_type == "bbs"

	literal_mask := Namu_ast_literal_mask(data)
	expand := func(match string) string {
		inner := match[len("[include(") : len(match)-len(")]")]
		inner = strings.TrimSuffix(inner, "\n")
		include_name := ""
		include_name_org := ""
		parameters := map[string]any{}
		link_parameters := map[string]string{}
		for _, item := range shared.Namumark_split_include_args(inner) {
			if item == "" {
				continue
			}
			item = Namu_ast_remove_internal_markers(tool.HTML_unescape(item))
			parts := strings.SplitN(item, "=", 2)
			if len(parts) == 1 {
				include_name = item
				continue
			}
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])
			parameters[key] = value
			if limited_render {
				link_parameters[key] = value
			}
		}
		include_name = strings.TrimSpace(include_name)

		if include_name == "" || strings.EqualFold(render_type, "include") {
			return ""
		}
		include_name_org = include_name
		include_name = shared.Namumark_normalize_target(doc_name, include_name)
		if strings.ToLower(include_name) == strings.ToLower(doc_name) {

			if _, self_exists := shared.Find_namumark_document_db(db, include_name); self_exists {
				return ""
			}
			return "\x02" + shared.Macromark_simple_link_html("/w/"+shared.Namumark_url_parser(include_name), "("+include_name_org+")", "opennamu_not_exist_link") + "\x03"
		}

		if counts[strings.ToLower(include_name)] >= 5 {
			return ""
		}
		counts[strings.ToLower(include_name)]++
		actual, exists := shared.Find_namumark_document_db(db, include_name)
		if exists {
			include_name = actual
		}
		if limited_render {

			payload := map[string]any{
				"version":    1,
				"name":       include_name,
				"parameters": link_parameters,
			}
			payload_data, err := json.Marshal(payload)
			if err != nil {
				return ""
			}
			link := shared.Macromark_simple_link_html("/include/"+tool.Base64_encode(string(payload_data)), "("+include_name_org+")", "")
			return "\x02" + link + "\x03"
		}
		if !exists {
			return "\x02" + shared.Macromark_simple_link_html("/w/"+shared.Namumark_url_parser(include_name), "("+include_name_org+")", "opennamu_not_exist_link") + "\x03"
		}
		if requester == "" || requester == tool.Invalid_remote_address || !tool.Check_acl(db, actual, "", "render", requester) {
			return ""
		}
		include_data := ""
		tool.Query_row_DB(db, "select data from data where title = ?", []any{&include_data}, actual)

		child_parameter := map[string]any{}
		for key, value := range parameter {
			child_parameter[key] = value
		}
		for key, value := range parameters {
			child_parameter[key] = value
		}

		if child_markup := tool.Normalize_document_markup(tool.Get_document_markup(db, actual, "document")); child_markup != "namumark" && child_markup != "namumark_beta" && Namumark_include_render_hook != nil {
			if html, ok := Namumark_include_render_hook(db, doc_name, requester, actual, child_parameter, depth+1, counts); ok {
				html = Namu_ast_remove_internal_markers(html)
				region := strings.ReplaceAll(html, "\n", "\x04")
				return "\x02" + region + "\x03"
			}
		}
		child_source := Namu_ast_translate_inner(
			db, actual,
			shared.Namumark_render_parameter_data(include_data, child_parameter),
			"include", child_parameter, requester, depth+1, counts, include_data,
		)

		region := strings.ReplaceAll(child_source, "\n", "\x04")
		return "\x02<div class=\"opennamu_render_complete\">" + region + "</div>\x03"
	}
	var builder strings.Builder
	builder.Grow(len(data))
	last := 0
	for _, span := range matches {
		start, end := span[0], span[1]
		builder.WriteString(data[last:start])
		if (start < len(literal_mask) && literal_mask[start]) || macro.Macromark_is_escaped(data, start) {
			builder.WriteString(data[start:end])
		} else {
			builder.WriteString(expand(data[start:end]))
		}
		last = end
	}
	builder.WriteString(data[last:])
	return builder.String()
}
