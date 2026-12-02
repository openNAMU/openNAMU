// Package namumark parses NamuMark into an AST and serializes it to MacroMark
// source; the caller renders that source once with the macro package.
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

// Namumark_ast_translate parses NamuMark into an AST and serializes it to
// MacroMark source. This is the only NamuMark renderer: the caller renders the
// produced source once with MacroMark.
func Namumark_ast_translate(db *sql.DB, doc_name string, data string, render_type string, parameter map[string]any, requester string) string {
	seed := data
	if parameter == nil {
		parameter = map[string]any{}
	}
	data = shared.Namumark_render_parameter_data(strings.ReplaceAll(data, "\r\n", "\n"), parameter)
	return namu_ast_translate_inner(db, doc_name, data, render_type, parameter, requester, 0, map[string]int{}, seed)
}

// namu_ast_category_heading_tail reports whether the last rendered block is an
// inline block that belongs to an open heading section. Such a block keeps the
// line break in front of the trailing category line.
func namu_ast_category_heading_tail(blocks []namu_node) bool {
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

// namu_ast_page_name_key carries the root page name through include fragments.
const namu_ast_page_name_key = "__opennamu_page_name"

func namu_ast_translate_inner(db *sql.DB, doc_name string, data string, render_type string, parameter map[string]any, requester string, depth int, counts map[string]int, seed string) string {
	limited_render := render_type == "thread" || render_type == "bbs"
	category_trailing := false
	category_trailing_newline := false
	if lines := strings.Split(seed, "\n"); len(lines) > 0 {
		// A category line may carry several links on one line, so accept a line
		// that consists only of category links and nothing else.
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
					// Resolve the target so namespace aliases match the stored title.
					resolved := shared.Namumark_normalize_target(doc_name, main_target)
					if db != nil {
						if actual, found := shared.Find_namumark_document_db(db, resolved); found {
							resolved = actual
						}
					}
					link = "/w_from/" + shared.Namumark_url_parser(resolved) + anchor
				}
				if depth > 0 {
					// An included document that is a redirect contributes nothing.
					return ""
				}
				redirect_prefix = shared.Macromark_simple_link_html(link, "(GO)", "")
				data = ""
				if len(lines) > 1 {
					if strings.TrimSpace(lines[1]) == "" {
						// A redirect without body keeps the newlines that followed
						// it, one break per line, like the legacy renderer.
						return redirect_prefix + strings.Repeat("<br>", 1+strings.Count(lines[1], "\n"))
					}
					redirect_prefix += "\n"
					data = lines[1]
				}
			}
		}
	}
	// Comment lines are removed after the redirect check so a comment written
	// before #redirect keeps the redirect invalid, as the grammar help requires.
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
	// Included fragments inherit the page being viewed so same-document links
	// keep their class. The reserved key is ignored by @parameter@ substitution,
	// and it must be set before expansion so children copy it.
	page_name := doc_name
	if parameter != nil {
		if inherited, ok := parameter[namu_ast_page_name_key].(string); ok && inherited != "" {
			page_name = inherited
		} else {
			parameter[namu_ast_page_name_key] = doc_name
		}
	}

	data = namu_ast_expand_includes(db, doc_name, data, render_type, parameter, requester, depth, counts)
	if strings.TrimSpace(data) == "" && data != "" {
		return shared.Namumark_html_escape(data)
	}
	class := &namu_ast{
		doc_name:    doc_name,
		page_name:   page_name,
		render_type: render_type,
		requester:   requester,
		inlines:     &namu_inline_parser{},
		db:          db,
		data:        seed,
		parameter:   parameter,
	}

	document := class.parse_document(data)
	// A paragraph, table or link that ends inside an open heading section keeps
	// the line break in front of the trailing category line, while a list, quote
	// or heading block swallows it.
	category_heading_tail := namu_ast_category_heading_tail(document.blocks)
	source := redirect_prefix + document.namu_source(class)
	if len(class.categories) > 0 && render_type != "include" && render_type != "inter" && !limited_render {
		separator := `<hr class="main_hr">`
		if class.get_render_setting("main_css_category_set") == "bottom" {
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
			source += `<a` + class_name + ` title="` + label + `" href="/w/` + shared.Namumark_html_escape(category_url) + `">` + label + `</a>`
		}
		source += "</div>" + shared.Macromark_late_block_end
		// A document that has categories loses the break in front of the category
		// block, wherever the category line sits.
		source = strings.Replace(source, "\n"+shared.Macromark_late_block_start, shared.Macromark_late_block_start, 1)
		if category_trailing_newline {
			// The newline that follows the trailing category line stays visible.
			source = strings.Replace(source, shared.Macromark_late_block_start, "<br>"+shared.Macromark_late_block_start, 1)
		}
		if category_trailing && category_heading_tail && !category_trailing_newline {
			// A paragraph, table or link that ends an open heading section keeps
			// the break in front of the trailing category line.
			source = strings.Replace(source, shared.Macromark_late_block_start, "<br>"+shared.Macromark_late_block_start, 1)
		}
	}
	if render_type != "include" && render_type != "inter" && !limited_render {
		if block := class.footnote_block_html(); block != "" {
			source = strings.TrimSuffix(source, "\n")
			source += shared.Macromark_late_block_start + block + shared.Macromark_late_block_end
		}
	}
	_ = strings.TrimSpace
	return source
}

// namumark_backlink mirrors the backlink entry shape returned by the renderer
// compatibility entry points.
type namumark_backlink struct {
	target    string
	link_type string
	data      string
}

// Render_namumark renders a NamuMark document through the AST and MacroMark.
// It is the compatibility entry point for callers that need the rendered HTML
// together with the collected link information.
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
	if rendered_data, ok := rendered["data"].(string); ok {
		result["data"] = rendered_data
	}
	if js_data, ok := rendered["js_data"].(string); ok {
		result["js_data"] = js_data
	}
	return result
}

// ---- Include expansion and the literal mask that protects examples. ----

// An include call is a single-line macro; a line break inside the arguments
// means the text is an example, not a call.
var namu_ast_include_regex = regexp.MustCompile(`(?i)\[include\(([^\n]*?)\)\]`)

// namu_ast_literal_mask marks the bytes that belong to a plain {{{...}}}
// literal, so examples inside them are not expanded.
func namu_ast_literal_mask(data string) []bool {
	mask := make([]bool, len(data))
	for index := 0; index+3 <= len(data); index++ {
		if !strings.HasPrefix(data[index:], "{{{") || strings.HasPrefix(data[index+3:], "#!") {
			continue
		}
		// A style middle ({{{#red ...}}}, {{{+2 ...}}}) is rendered content, not an
		// example, so an include written inside it is a real call.
		if namu_ast_is_style_middle(data[index:]) {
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

// Namumark_include_render_hook renders an included document whose markup is not
// NamuMark. The markup package installs it so this package keeps a one-way
// dependency on the shared helpers only.
var Namumark_include_render_hook func(db *sql.DB, doc_name string, requester string, actual string, parameter map[string]any, depth int, counts map[string]int) (string, bool)

// namu_ast_expand_includes substitutes [include(...)] calls with the rendered
// body of the target document. Authorization happens here, before the body is
// read, so includes cannot bypass document ACLs.
func namu_ast_expand_includes(db *sql.DB, doc_name string, data string, render_type string, parameter map[string]any, requester string, depth int, counts map[string]int) string {
	if depth >= 8 || db == nil {
		return data
	}
	matches := namu_ast_include_regex.FindAllStringIndex(data, -1)
	if len(matches) == 0 {
		return data
	}
	limited_render := render_type == "thread" || render_type == "bbs"
	// Includes written inside a literal block are examples, not calls. The mask
	// is applied by offset, so two identical calls in one document keep their own
	// treatment.
	literal_mask := namu_ast_literal_mask(data)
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
			item = tool.HTML_unescape(item)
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
		// Include macros cannot be nested ("틀 속의 틀"): a fragment render never
		// expands the includes of its own body, so a template's documentation
		// include stays hidden when another document includes the template.
		if include_name == "" || strings.EqualFold(render_type, "include") {
			return ""
		}
		include_name_org = include_name
		include_name = shared.Namumark_normalize_target(doc_name, include_name)
		if strings.ToLower(include_name) == strings.ToLower(doc_name) {
			// A document cannot include itself. The legacy renderer shows nothing
			// for an existing document and a missing-document link otherwise.
			if _, self_exists := shared.Find_namumark_document_db(db, include_name); self_exists {
				return ""
			}
			return "\x02" + shared.Macromark_simple_link_html("/w/"+shared.Namumark_url_parser(include_name), "("+include_name_org+")", "opennamu_not_exist_link") + "\x03"
		}
		// The expansion budget counts every request for the same document, so a
		// missing template repeated in one document stops expanding after five
		// calls, like the legacy renderer.
		if counts[strings.ToLower(include_name)] >= 5 {
			return ""
		}
		counts[strings.ToLower(include_name)]++
		actual, exists := shared.Find_namumark_document_db(db, include_name)
		if exists {
			include_name = actual
		}
		if limited_render {
			// Limited renders keep a lazy include link instead of expanding.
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
		tool.QueryRow_DB(db, "select data from data where title = ?", []any{&include_data}, actual)
		// The included body inherits the renderer parameters and applies its own.
		child_parameter := map[string]any{}
		for key, value := range parameter {
			child_parameter[key] = value
		}
		for key, value := range parameters {
			child_parameter[key] = value
		}
		// A document written in another markup is rendered by that renderer; this
		// package cannot import the dispatcher, so the markup package installs a
		// hook for it.
		if child_markup := tool.Normalize_document_markup(tool.Get_document_markup(db, actual, "document")); child_markup != "namumark" && child_markup != "namumark_beta" && Namumark_include_render_hook != nil {
			if html, ok := Namumark_include_render_hook(db, doc_name, requester, actual, child_parameter, depth+1, counts); ok {
				region := strings.ReplaceAll(html, "\n", "\x04")
				return "\x02" + region + "\x03"
			}
		}
		child_source := namu_ast_translate_inner(
			db, actual,
			shared.Namumark_render_parameter_data(include_data, child_parameter),
			"include", child_parameter, requester, depth+1, counts, include_data,
		)
		// The block parser works line by line, so newlines inside the inserted
		// source are hidden and restored when the region becomes raw HTML.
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
