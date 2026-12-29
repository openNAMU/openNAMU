package namumark

import (
	"database/sql"
	"strconv"
	"strings"
	"unicode/utf8"

	"opennamu/route/tool"
	"opennamu/route/tool/markup/macro"
	"opennamu/route/tool/markup/shared"
)

type namu_node interface {
	Namu_source(class *namu_ast) string
}

type namu_document struct {
	blocks []namu_node
}

type namu_paragraph struct {
	inlines []namu_inline
	raw     string
}

type namu_heading struct {
	level  int
	inline []namu_inline
	raw    string
	folded bool

	source string
}

type namu_rule struct{}

type namu_list struct {
	ordered bool
	kind    string
	items   []namu_list_item
}

type namu_list_item struct {
	depth   int
	kind    string
	start   int
	inlines []namu_inline
}

type namu_quote struct {
	blocks []namu_node
	suffix string
}

type namu_table struct {
	caption string
	rows    []namu_table_row
	class   string
	style   string
	wrapper string
}

type namu_table_row struct {
	cells     []namu_table_cell
	style     string
	condition string
}

type namu_table_cell struct {
	colspan     string
	rowspan     string
	align       string
	style       string
	col_style   string
	blocks      []namu_node
	raw         string
	trailing_br int
}

type namu_literal struct {
	kind   string
	attrs  string
	class  string
	tag    string
	raw    string
	source string
	suffix string
	blocks []namu_node

	inline_body bool
}

type namu_category struct {
	names []namu_category_name

	gap string
}

type namu_category_name struct {
	name  string
	ascii bool
	blur  bool
}

type namu_raw_block struct {
	source string
}

type namu_joined struct {
	block namu_node
}

type namu_inline interface {
	Namu_inline_source(class *namu_ast) string
}

type namu_text struct {
	value string
}

type namu_emphasis struct {
	kind    string
	inlines []namu_inline
}

type namu_link struct {
	external   bool
	anchorLink bool
	target     string
	rawTarget  string
	anchor     string
	label      []namu_inline
	hasLabel   bool
}

type namu_file struct {
	target string
	label  []namu_inline
	hasLab bool
}

type namu_inline_code struct {
	value string
}

type namu_footnote struct {
	name string
	body string

	source string
}

type namu_inline_macro struct {
	source string
}

type namu_inline_category struct {
	name  string
	ascii bool
	blur  bool
}

type namu_inline_html struct {
	source string
}

type namu_inline_literal struct {
	kind  string
	attrs string
	raw   string
}

type namu_inline_style struct {
	style   string
	inlines []namu_inline
	raw     string
}

type namu_ast struct {
	doc_name string

	page_name   string
	render_type string

	quote_depth        int
	inlines            *namu_inline_parser
	db                 *sql.DB
	footnotes          []string
	footnote_names     []string
	footnote_index     map[string]int
	footnote_refs      int
	footnote_ref_map   map[int][]int
	footnote_numbers   []int
	footnote_title_map map[int]string
	category_trim      bool
	footnote_flushed   int
	folding_depth      int
	categories         []namu_category_name
	data               string
	parameter          map[string]any

	conditions map[string]any
}

func (class *namu_ast) Get_render_setting(name string) string {
	if class.parameter != nil {
		if setting, ok := class.parameter["__opennamu_skin_set"].(map[string]string); ok {
			if value := setting[name]; value != "" {
				return value
			}
		}
		if setting, ok := class.parameter["__opennamu_skin_set"].(map[string]any); ok {
			if value, ok := setting[name].(string); ok && value != "" {
				return value
			}
		}
	}
	return "default"
}

func (node *namu_text) Namu_inline_source(class *namu_ast) string {

	escaped := strings.ReplaceAll(shared.Namumark_html_escape(node.value), "\\", shared.Macromark_literal_backslash)

	return Namu_ast_escape_macromark_text(escaped)
}

func (node *namu_emphasis) Namu_inline_source(class *namu_ast) string {
	inner := ""
	for _, item := range node.inlines {
		inner += item.Namu_inline_source(class)
	}
	macro_name := map[string]string{
		"bold": "b", "italic": "i", "strike": "s",
		"underline": "u", "sup": "sup", "sub": "sub",
	}[node.kind]

	use_macro := false
	switch node.kind {
	case "bold":
		setting := class.Get_render_setting("main_css_bold")
		use_macro = setting == "delete" || setting == "change"
	case "strike":
		setting := class.Get_render_setting("main_css_strike")
		use_macro = setting == "delete" || setting == "change"
	}
	if !use_macro {
		for _, item := range node.inlines {
			if _, is_macro := item.(*namu_inline_macro); is_macro {
				use_macro = true
				break
			}
		}
	}
	if macro_name != "" && use_macro {

		return "[" + macro_name + "(" + Namu_ast_escape_argument_commas(inner) + ")]"
	}
	switch node.kind {
	case "bold":
		return "<b>" + inner + "</b>"
	case "italic":
		return "<i>" + inner + "</i>"
	case "strike":
		return "<s>" + inner + "</s>"
	case "underline":
		return "<u>" + inner + "</u>"
	case "sup":
		return "<sup>" + inner + "</sup>"
	case "sub":
		return "<sub>" + inner + "</sub>"
	}
	return inner
}

func (node *namu_inline_code) Namu_inline_source(*namu_ast) string {
	return "<code>" + Namu_ast_hide_brackets(shared.Namumark_html_escape(strings.TrimSpace(node.value))) + "</code>"
}

func (node *namu_inline_macro) Namu_inline_source(class *namu_ast) string {
	lower_macro := strings.ToLower(strings.TrimSpace(node.source))
	if lower_macro == "[comment()]" {
		return ""
	}
	if strings.HasPrefix(lower_macro, "[lastedit(") && strings.HasSuffix(lower_macro, ")]") {
		return Namu_ast_lastedit(class, node.source)
	}
	if strings.HasPrefix(lower_macro, "[include(") {

		return Namu_ast_escape_macromark_text(shared.Namumark_html_escape(node.source))
	}
	if class.render_type == "include" {
		switch lower_macro {
		case "[toc]", "[목차]", "[tableofcontents]":
			return Namu_ast_escape_macromark_text("[toc]")
		case "[각주]", "[footnote]", "[fnblock()]":
			return Namu_ast_escape_macromark_text("[각주]")
		}
	}
	switch lower_macro {
	case "[br]":
		return "<br>"
	case "[clearfix]":
		return "[clearfix()]"
	case "[date]":
		return "[date()]"
	case "[datetime]":
		return "[datetime()]"
	case "[pagecount]":
		return "[pagecount()]"
	case "[toc]", "[목차]", "[tableofcontents]":
		return "[toc()]"
	case "[각주]", "[footnote]", "[fnblock()]":

		class.footnote_refs++
		return class.Footnote_block_html()
	}
	if strings.HasPrefix(lower_macro, "[anchor(") && strings.HasSuffix(lower_macro, ")]") {
		anchor := Namu_ast_unescape_backslashes(strings.TrimSpace(node.source[len("[anchor(") : len(node.source)-2]))
		if anchor == "" {

			return "\x07" + node.source[1:]
		}
		return `<span id="` + shared.Namumark_html_escape(anchor) + `"></span>`
	}
	for _, date_macro := range []string{"age", "dday", "dmonth", "dyear"} {
		if strings.HasPrefix(lower_macro, "["+date_macro+"(") && strings.HasSuffix(lower_macro, ")]") {
			date_data := node.source[len(date_macro)+2 : len(node.source)-2]
			return shared.Namumark_html_escape(shared.Namumark_macro_date(tool.HTML_unescape(date_data), date_macro))
		}
	}
	if strings.HasPrefix(lower_macro, "[joke(") && strings.HasSuffix(lower_macro, ")]") {
		inner := node.source[len("[joke(") : len(node.source)-2]
		inline := ""
		for _, item := range class.Parse_inlines(inner) {
			inline += item.Namu_inline_source(class)
		}

		return "[joke(" + Namu_ast_escape_argument_commas(inline) + ")]"
	}

	return shared.Namumark_html_escape(Namu_ast_lower_macro_name(node.source))
}

func Namu_ast_lower_macro_name(source string) string {
	if !strings.HasPrefix(source, "[") {
		return source
	}
	end := strings.IndexAny(source[1:], "([")
	if end <= 0 {
		return source
	}
	end++
	return "[" + strings.ToLower(source[1:end]) + source[end:]
}

func Namu_ast_lastedit(class *namu_ast, source string) string {
	lower_source := strings.ToLower(source)
	open_index := strings.Index(lower_source, "[lastedit(")
	if open_index < 0 || !strings.HasSuffix(lower_source, ")]") {
		return source
	}
	data := source[open_index+len("[lastedit(") : len(source)-2]

	const comma_marker = "\x01"
	data = strings.ReplaceAll(data, `\,`, comma_marker)
	target := ""
	full := false
	for _, part := range shared.Namumark_split_macro_args(data) {
		option := strings.SplitN(part, "=", 2)
		if len(option) == 2 {
			if strings.EqualFold(strings.TrimSpace(option[0]), "view") && strings.EqualFold(strings.TrimSpace(option[1]), "full") {
				full = true
			}
			continue
		}
		if target == "" {
			target = strings.TrimSpace(part)
		}
	}
	target = strings.ReplaceAll(target, comma_marker, ",")
	if class.db == nil || target == "" {
		return "0"
	}
	target = shared.Namumark_normalize_target(class.doc_name, tool.HTML_unescape(target))
	date_data := ""
	tool.Query_row_DB(class.db, "select set_data from data_set where doc_name = ? and set_name = 'last_edit'", []any{&date_data}, target)
	if date_data == "" {
		return "0"
	}
	if !full && strings.Contains(date_data, " ") {
		return strings.SplitN(date_data, " ", 2)[0]
	}
	return date_data
}

func (node *namu_inline_html) Namu_inline_source(*namu_ast) string {
	return node.source
}

func (node *namu_inline_literal) Namu_inline_source(class *namu_ast) string {
	literal := &namu_literal{kind: node.kind, attrs: node.attrs, raw: node.raw}
	switch literal.kind {
	case "if", "dark", "white":

		literal.inline_body = true
	case "wiki", "folding":
		class.folding_depth++
		literal.blocks = class.Parse_document(node.raw).blocks
		class.folding_depth--
	}
	return literal.Namu_source(class)
}

func (node *namu_inline_style) Namu_inline_source(class *namu_ast) string {
	inner := ""
	if node.raw != "" {

		for _, item := range class.Parse_inlines(node.raw) {
			inner += item.Namu_inline_source(class)
		}
	} else {
		for _, item := range node.inlines {
			inner += item.Namu_inline_source(class)
		}
	}
	return `<span style="` + shared.Namumark_html_escape(node.style) + `">` + inner + `</span>`
}

func (node *namu_inline_category) Namu_inline_source(class *namu_ast) string {
	class.categories = append(class.categories, namu_category_name{name: node.name, ascii: node.ascii, blur: node.blur})
	return ""
}

func (node *namu_footnote) Namu_inline_source(class *namu_ast) string {
	if class.render_type == "include" {

		return Namu_ast_escape_macromark_text(shared.Namumark_html_escape(node.source))
	}
	parsed := class.Parse_inlines(node.body)
	body_html := ""
	for _, item := range parsed {
		body_html += item.Namu_inline_source(class)
	}
	class.footnote_refs++
	ref_number := class.footnote_refs
	if class.footnote_ref_map == nil {
		class.footnote_ref_map = map[int][]int{}
		class.footnote_title_map = map[int]string{}
	}

	dedupe_key := body_html
	if node.name != "" {
		dedupe_key = "name\x00" + node.name
	}
	if class.footnote_index == nil {
		class.footnote_index = map[string]int{}
	}
	existing, seen := class.footnote_index[dedupe_key]
	if !seen {
		existing = ref_number
		class.footnotes = append(class.footnotes, body_html)
		class.footnote_names = append(class.footnote_names, node.name)
		class.footnote_numbers = append(class.footnote_numbers, ref_number)
		class.footnote_title_map[ref_number] = Namu_ast_footnote_title(class, body_html)
		class.footnote_index[dedupe_key] = existing
	}
	class.footnote_ref_map[existing] = append(class.footnote_ref_map[existing], ref_number)

	label := Itoa(existing)
	if node.name != "" {
		label = node.name
	}
	if class.Get_render_setting("main_css_footnote_number") == "only_number" {
		label = Itoa(existing)
	}
	if node.name != "" && class.Get_render_setting("main_css_view_real_footnote_num") == "on" {
		label += " (" + Itoa(ref_number) + ")"
	}
	prefix := class.Footnote_prefix()
	return shared.Macromark_footnote_reference_html(
		class.Get_render_setting("main_css_footnote_set"),
		class.footnote_title_map[existing],
		shared.Namumark_escape_value(label),
		prefix+"rfn_"+Itoa(ref_number),
		prefix+"fn_"+Itoa(existing),
	)
}

func Namu_ast_footnote_title(class *namu_ast, body_html string) string {

	plain := body_html
	if strings.Contains(plain, "[") {

		plain = class.Resolve_macros(plain)
	}
	plain = Namu_ast_strip_tags(plain)

	plain = strings.NewReplacer("[", "&#91;", "]", "&#93;").Replace(plain)
	return shared.Namumark_escape_value(plain)
}

func Namu_ast_flatten_anchors(data string) string {
	lower_data := strings.ToLower(data)
	result := strings.Builder{}
	for index := 0; index < len(data); {
		if strings.HasPrefix(lower_data[index:], "<a") {
			if end := strings.IndexByte(data[index:], '>'); end >= 0 {
				index += end + 1
				continue
			}
		}
		if strings.HasPrefix(lower_data[index:], "</a>") {
			index += len("</a>")
			continue
		}
		result.WriteByte(data[index])
		index++
	}
	return result.String()
}

func Namu_ast_strip_tags(data string) string {
	result := strings.Builder{}
	in_tag := false
	for index := 0; index < len(data); index++ {
		switch data[index] {
		case '<':
			in_tag = true
		case '>':
			in_tag = false
		default:
			if !in_tag {
				result.WriteByte(data[index])
			}
		}
	}
	return result.String()
}

func (class *namu_ast) Footnote_prefix() string {
	return "open_namu_fn_" + tool.Sha224(class.doc_name + class.data)[:12]
}

func (node *namu_link) Namu_inline_source(class *namu_ast) string {
	label := ""
	if node.hasLabel {
		for _, item := range node.label {
			label += item.Namu_inline_source(class)
		}
	}
	if label == "" {
		label = shared.Namumark_html_escape(Namu_ast_trim_label_colon(node.rawTarget))
	}

	label = Namu_ast_flatten_anchors(label)
	if node.anchorLink {
		href := "#" + shared.Namumark_url_parser(strings.TrimPrefix(node.target, "#"))
		return `<a class=" " title="` + shared.Namumark_html_escape(node.target) + `" href="` + shared.Namumark_html_escape(href) + `">` + label + `</a>`
	}
	if node.external {
		class_name := "opennamu_link_out"
		prefix := ""
		if class.db != nil {
			if icon, matched_class, matched := shared.Namumark_outer_link_data(class.db, node.target, label); matched {
				class_name = matched_class
				prefix = icon
			}
		}
		return `<a class="` + class_name + `" target="_blank" title="` + shared.Namumark_html_escape(node.target+node.anchor) + `" href="` + shared.Namumark_html_escape(node.target+node.anchor) + `">` + prefix + label + `</a>`
	}
	lower_target := strings.ToLower(node.target)
	if strings.HasPrefix(lower_target, "인터:") || strings.HasPrefix(lower_target, "inter:") {
		parts := strings.SplitN(node.target, ":", 3)
		if len(parts) == 3 && class.db != nil {
			page := parts[2]
			page, anchor := shared.Namumark_split_anchor(page)
			if link, ok := shared.Namumark_interwiki_link(class.db, parts[1], page, anchor); ok {
				icon := ""
				icon_text := ""
				tool.Query_row_DB(class.db, "select plus, plus_t from html_filter where kind = 'inter_wiki' and html = ?", []any{&icon, &icon_text}, parts[1])
				if icon_text == "" {
					icon_text = parts[1] + ":"
				}
				icon_html := shared.Namumark_escape_value(icon_text)
				if strings.ContainsAny(icon_text, "<>") {
					icon_html = icon_text
				}
				if !node.hasLabel {
					label = shared.Namumark_html_escape(page)
				}
				return `<a class="opennamu_link_inter" title="` + shared.Namumark_html_escape(parts[1]+":"+page) + `" href="` + shared.Namumark_html_escape(link) + `">` + icon_html + label + `</a>`
			}
		}
	}
	target := shared.Namumark_normalize_target(class.doc_name, node.target)
	exists := false
	if class.db != nil {
		if actual, found := shared.Find_namumark_document_db(class.db, target); found {
			target = actual
			exists = true
		}
	}
	exist_class := "opennamu_not_exist_link"
	if exists {
		exist_class = ""
	}
	same_class := ""
	page_name := class.page_name
	if page_name == "" {
		page_name = class.doc_name
	}
	if target == page_name {
		same_class = "opennamu_same_link"
	}
	href := tool.Url_with_base_path("/w/" + shared.Namumark_url_parser(target) + node.anchor)
	return `<a class="` + exist_class + " " + same_class + `" title="` + shared.Namumark_html_escape(target+node.anchor) + `" href="` + shared.Namumark_html_escape(href) + `">` + label + `</a>`
}

func (node *namu_file) Namu_inline_source(class *namu_ast) string {
	label := ""
	if node.hasLab {
		for _, item := range node.label {
			label += item.Namu_inline_source(class)
		}
	}
	if class.db != nil {
		return shared.Namumark_file_html(shared.Namumark_file_render_options{
			Db:       class.db,
			Doc_name: class.doc_name,
			Target:   node.target,
			Label:    label,
			VideoSet: class.Get_render_setting("main_css_video_set"),
			Darkmode: class.Get_render_setting("main_css_darkmode"),
		})
	}
	return "[file(" + macro.Macromark_escape_argument(node.target) + ",label=" + Namu_ast_escape_argument_commas(label) + ")]"
}

func (node *namu_paragraph) Namu_source(class *namu_ast) string {
	source := ""
	for _, item := range node.inlines {
		source += item.Namu_inline_source(class)
	}
	if class.category_trim && len(node.inlines) > 0 {
		if _, ends_with_category := node.inlines[len(node.inlines)-1].(*namu_inline_category); ends_with_category {
			source = strings.TrimSuffix(source, "\n")
		}
	}
	return source
}

func (node *namu_heading) Namu_source(class *namu_ast) string {
	if class.render_type == "include" {

		return Namu_ast_escape_macromark_text(shared.Namumark_html_escape(node.source))
	}
	source := ""
	for _, item := range node.inline {
		source += item.Namu_inline_source(class)
	}
	option := ""
	if node.folded {
		option = ",folded=true"
	}

	return "[h" + Itoa(node.level) + "(" + Namu_ast_escape_argument_commas(source) + option + ")]"
}

func (node *namu_rule) Namu_source(*namu_ast) string { return "[hr()]" }

func (node *namu_list) Namu_source(class *namu_ast) string {
	items := make([]namumark_list_line, 0, len(node.items))
	if !node.ordered {
		for _, item := range node.items {
			body := ""
			for _, inline := range item.inlines {
				body += inline.Namu_inline_source(class)
			}
			items = append(items, namumark_list_line{depth: item.depth, body: body})
		}
		return Namumark_list_fragment_source("ul", false, items)
	}

	list_numbers := map[string][]int{}
	view_change := class.Get_render_setting("main_css_list_view_change") == "on"
	for _, item := range node.items {
		body := ""
		for _, inline := range item.inlines {
			body += inline.Namu_inline_source(class)
		}
		kind := item.kind
		if kind == "" {
			kind = "1"
		}
		level := item.depth
		if level < 1 {
			level = 1
		}
		start := item.start
		if start < 1 {
			start = 1
		}
		for old_kind := range list_numbers {
			if old_kind != kind {
				delete(list_numbers, old_kind)
			}
		}
		if list_numbers[kind] == nil {
			list_numbers[kind] = []int{}
		}
		if len(list_numbers[kind]) < level {
			for len(list_numbers[kind]) < level {
				list_numbers[kind] = append(list_numbers[kind], 1)
			}
		} else {
			list_numbers[kind][level-1]++
			list_numbers[kind] = list_numbers[kind][:level]
		}
		if start != 1 {
			list_numbers[kind][level-1] = start
		}
		number := list_numbers[kind][level-1]
		prefix := ""
		if kind == "1" && view_change {
			number_data := []string{}
			for _, number_value := range list_numbers[kind] {
				if number_value != 0 {
					number_data = append(number_data, Itoa(number_value))
				}
			}
			prefix = strings.Join(number_data, "-")
		} else {
			switch kind {
			case "a":
				prefix = Namu_alpha(number)
			case "A":
				prefix = strings.ToUpper(Namu_alpha(number))
			case "i":
				prefix = strings.ToLower(Namu_roman(number))
			case "I":
				prefix = Namu_roman(number)
			default:
				prefix = Itoa(number)
			}
		}
		items = append(items, namumark_list_line{depth: item.depth, body: prefix + ". " + body})
	}
	return Namumark_list_fragment_source("ol", true, items)
}

func (node *namu_quote) Namu_source(class *namu_ast) string {
	parts := []string{}
	for _, block := range node.blocks {
		part := block.Namu_source(class)

		if _, is_rule := block.(*namu_rule); is_rule {
			part = "<hr>"
		}
		parts = append(parts, part)
	}
	body := ""
	for index, part := range parts {
		if index > 0 {
			_, previous_rule := node.blocks[index-1].(*namu_rule)
			_, current_rule := node.blocks[index].(*namu_rule)
			if !previous_rule && !current_rule {
				body += "\n"
			}
		}
		body += part
	}
	return "[q(" + macro.Macromark_escape_argument(class.Resolve_macros(body)) + ")]" + node.suffix
}

func (node *namu_table) Namu_source(class *namu_ast) string {
	source := "[table("
	column_styles := map[int]string{}
	rowspan_slots := map[int]int{}
	for _, row := range node.rows {
		if row.condition != "" {

			value, evaluated := shared.Namumark_eval_expression(row.condition, class.conditions, class.parameter)
			if !evaluated || !shared.Namumark_truthy(value) {
				continue
			}
		}
		row_source := "[tr("
		column_index := 0
		for _, cell := range row.cells {
			for rowspan_slots[column_index] > 0 {
				rowspan_slots[column_index]--
				column_index++
			}

			body := Namu_blocks_source(class, cell.blocks, false)

			body += strings.Repeat("<br>", cell.trailing_br)
			column_styles[column_index] += cell.col_style
			cell_style := column_styles[column_index] + cell.style
			if !strings.Contains(cell.style, "text-align:") {
				cell_style += "text-align: " + Default_value(cell.align, "left") + ";"
			}
			row_source += "[td(" + Namu_ast_escape_argument_commas(body) +
				",colspan=" + macro.Macromark_escape_argument(Default_value(cell.colspan, "1")) +
				",rowspan=" + macro.Macromark_escape_argument(cell.rowspan) +
				",style=" + macro.Macromark_escape_argument(cell_style) + ")]"
			column_span := 1
			if parsed, err := strconv.Atoi(strings.TrimSpace(cell.colspan)); err == nil && parsed > 0 {
				column_span = parsed
			}
			if row_span, err := strconv.Atoi(strings.TrimSpace(cell.rowspan)); err == nil && row_span > 1 {
				for offset := 0; offset < column_span; offset++ {
					rowspan_slots[column_index+offset] = row_span - 1
				}
			}
			column_index += column_span
		}
		row_source += ",style=" + macro.Macromark_escape_argument(row.style) + ")]"
		source += row_source
	}
	source += ",class=" + macro.Macromark_escape_argument(node.class) + ",style=" + macro.Macromark_escape_argument(node.style) + ",wrapper_style=" + macro.Macromark_escape_argument(node.wrapper)
	if node.caption != "" {
		caption_html := ""
		for _, item := range class.Parse_inlines(node.caption) {
			caption_html += item.Namu_inline_source(class)
		}
		source += ",caption=" + Namu_ast_escape_argument_commas(caption_html)
	}
	return source + ")]"
}

func (node *namu_category) Namu_source(class *namu_ast) string {
	class.categories = append(class.categories, node.names...)
	return Namu_ast_escape_macromark_text(shared.Namumark_html_escape(node.gap))
}

func (node *namu_literal) Namu_source(class *namu_ast) string {
	return node.Literal_source(class) + node.suffix
}

func (node *namu_literal) Literal_source(class *namu_ast) string {
	if class.render_type == "thread" || class.render_type == "bbs" {

		switch node.kind {
		case "wiki", "html", "folding":
			return strings.ReplaceAll(shared.Namumark_html_escape(node.source), "\n", shared.Macromark_literal_newline)
		}
	}
	switch node.kind {
	case "if":

		scope := map[string]any{}
		value, ok := shared.Namumark_eval_expression(strings.TrimSpace(node.attrs), scope, class.parameter)
		if !ok || !shared.Namumark_truthy(value) {
			return ""
		}
		saved := class.conditions
		class.conditions = scope
		source := Namu_literal_body_source(class, node)
		class.conditions = saved
		return source
	case "dark", "white":
		darkmode := class.Get_render_setting("main_css_darkmode")
		if darkmode == "" || darkmode == "default" {
			darkmode = "0"
		}
		if (node.kind == "dark" && darkmode == "1") || (node.kind == "white" && darkmode != "1") {
			return Namu_literal_body_source(class, node)
		}
		return ""
	case "code":
		language := "text"
		if node.attrs != "" {
			language = node.attrs
		}
		return "[code(" + macro.Macromark_escape_argument(Namu_ast_unescape_slash(node.raw)) + ",lang=" + macro.Macromark_escape_argument(language) + ",block=true)]"
	case "latex":

		expression := strings.TrimSpace(node.raw)
		if expression == "" {
			return ""
		}
		return "[math(" + macro.Macromark_escape_argument(expression) + ",display=true)]"
	case "syntax":
		language := "python"
		if node.attrs != "" {
			language = strings.TrimSpace(node.attrs)
		}
		if language == "asm" || language == "assembly" {
			language = "x86arm"
		}
		if !shared.Namumark_language_regex.MatchString(language) {
			language = "text"
		}
		return "[code(" + macro.Macromark_escape_argument(Namu_ast_unescape_slash(node.raw)) + ",lang=" + macro.Macromark_escape_argument(language) + ",block=true)]"
	case "wiki":
		body := Namu_blocks_source(class, node.blocks, true)
		body = strings.TrimRight(body, "\n")
		for strings.HasSuffix(body, "<br>") {
			body = strings.TrimSuffix(body, "<br>")
		}
		body = strings.TrimRight(body, "\n")
		style_source := strings.TrimSpace(node.attrs)
		if strings.HasPrefix(strings.ToLower(style_source), "style=") {
			style_source = strings.TrimSpace(style_source[len("style="):])
		}
		style_source = strings.Trim(style_source, `"`)

		tag := "div"
		if node.tag != "" && shared.Namumark_wiki_tag_allowed(node.tag) {
			tag = node.tag
		}
		class_attribute := ""
		if node.class != "" {
			class_attribute = ` class="` + shared.Namumark_html_escape(node.class) + `"`
		}
		return "<" + tag + class_attribute + ` style="` + shared.Namumark_html_escape(shared.Namumark_middle_style(style_source)) + `">` + body + "</" + tag + ">"
	case "html":
		body := strings.Trim(node.raw, "\n")
		body = strings.ReplaceAll(body, "&amp;nbsp;", "&nbsp;")
		sanitized := shared.Namumark_sanitize_html(body, shared.Namumark_html_allowed_tags(class.db))

		sanitized = strings.ReplaceAll(sanitized, "&", "&amp;")
		return "[html(" + macro.Macromark_escape_argument(sanitized) + ")]"
	case "folding":
		title := strings.TrimSpace(node.attrs)
		if title == "" {
			title = "test"
		}
		body := Namu_blocks_source(class, node.blocks, true)
		body = strings.TrimRight(body, "\n")
		for strings.HasSuffix(body, "<br>") {
			body = strings.TrimSuffix(body, "<br>")
		}
		body = strings.ReplaceAll(body, "\n\n[ul(", "<br>[ul(")
		body = strings.ReplaceAll(body, "\n\n[ol(", "<br>[ol(")
		body = strings.ReplaceAll(body, "\n[ul(", "<br>[ul(")
		body = strings.ReplaceAll(body, "\n[ol(", "<br>[ol(")
		title_html := ""
		for _, item := range class.Parse_inlines(title) {
			title_html += item.Namu_inline_source(class)
		}
		return `<details><summary>` + title_html + `</summary><div class="opennamu_folding">` + body + `</div></details>`
	}

	if strings.Contains(node.raw, "{{{") {
		plain := node.raw
		if strings.HasPrefix(plain, "\n") {
			plain = strings.Trim(plain, "\n")
		}
		return strings.ReplaceAll(shared.Namumark_html_escape(plain), "\n", shared.Macromark_literal_newline)
	}

	plain := strings.TrimSpace(node.raw)
	return "<code>" + strings.ReplaceAll(Namu_ast_hide_brackets(shared.Namumark_html_escape(plain)), "\n", shared.Macromark_literal_newline) + "</code>"
}

func (node *namu_raw_block) Namu_source(*namu_ast) string { return node.source }

func (node *namu_joined) Namu_source(class *namu_ast) string { return node.block.Namu_source(class) }

func (node *namu_document) Namu_source(class *namu_ast) string {
	return Namu_blocks_source(class, node.blocks, false)
}

const namu_ast_hidden_newline = "<opennamu_ast_hidden_newline_4b1e>"

const namu_ast_hidden_backslash = "<opennamu_ast_hidden_backslash_7f2c>"

func (class *namu_ast) Resolve_macros(body string) string {
	if !strings.Contains(body, "[") {
		return body
	}
	hidden := strings.ReplaceAll(body, shared.Macromark_literal_newline, namu_ast_hidden_newline)
	hidden = strings.ReplaceAll(hidden, shared.Macromark_literal_backslash, namu_ast_hidden_backslash)
	resolved := macro.Macromark_new_escaped(class.db, map[string]string{
		"data":          hidden,
		"doc_name":      class.doc_name,
		"footnote_seed": class.data,
		"render_type":   class.render_type,
	}, "html", class.parameter).Main()
	resolved_data := resolved.Data
	resolved_data = strings.ReplaceAll(resolved_data, namu_ast_hidden_newline, shared.Macromark_literal_newline)
	return strings.ReplaceAll(resolved_data, namu_ast_hidden_backslash, shared.Macromark_literal_backslash)
}

func (class *namu_ast) Footnote_block_html() string {
	if class.footnote_flushed >= len(class.footnotes) {
		return ""
	}
	prefix := class.Footnote_prefix()
	block := `<div class="opennamu_footnote">`
	for index := class.footnote_flushed; index < len(class.footnotes); index++ {
		if index > class.footnote_flushed {
			block += `<hr class="main_hr">`
		}
		body := class.footnotes[index]
		number := class.footnote_numbers[index]
		refs := class.footnote_ref_map[number]
		label := Itoa(number)
		if index < len(class.footnote_names) && class.footnote_names[index] != "" {
			label = class.footnote_names[index]
		} else if len(refs) > 0 {
			label = Itoa(refs[0])
		}
		if len(refs) > 1 {
			block += `(` + shared.Namumark_escape_value(label) + `) `
			for _, ref := range refs {
				ref_text := Itoa(ref)
				block += `<sup><a id="` + prefix + `fn_` + ref_text + `" href="#` + prefix + `rfn_` + ref_text + `">(` + ref_text + `)</a></sup> `
			}
		} else {
			block += `<a id="` + prefix + `fn_` + Itoa(number) + `" href="#` + prefix + `rfn_` + Itoa(number) + `">(` + label + `) </a> `
		}
		block += `<footnote_title id="` + prefix + `fn_` + Itoa(number) + `_title">` + body + `</footnote_title>`
	}
	block += `</div>`
	class.footnote_flushed = len(class.footnotes)
	return block
}

func Namu_unwrap_block(block namu_node) namu_node {
	if joined, ok := block.(*namu_joined); ok {
		return joined.block
	}
	return block
}

func Namu_blocks_source(class *namu_ast, blocks []namu_node, in_folding bool) string {
	source := ""
	previous_text := false
	for index, block := range blocks {
		if index > 0 {
			previous := Namu_unwrap_block(blocks[index-1])
			_, previous_blank := previous.(*namu_raw_block)
			previous_blank = previous_blank && source != "" && previous_text
			no_break := false
			switch previous.(type) {
			case *namu_list, *namu_quote:
				if _, next_table := block.(*namu_table); next_table {
					no_break = true
				} else if in_folding {
					if next_paragraph, ok := block.(*namu_paragraph); ok {
						if strings.HasPrefix(next_paragraph.raw, " ") {
							no_break = true
						}
					} else {
						no_break = true
					}
				} else {
					no_break = true
				}
			case *namu_literal:

				switch block.(type) {
				case *namu_list, *namu_quote, *namu_heading:
					no_break = true
				default:
					no_break = false
				}
			case *namu_table, *namu_heading:

				if _, next_blank := block.(*namu_raw_block); next_blank {
					no_break = true
				}
			}

			switch block.(type) {
			case *namu_list:
				if previous_blank {
					source = strings.TrimSuffix(source, "\n")
					if in_folding {
						source += "\n"
					} else {
						source += "<br>"
					}
				}
				no_break = true
			case *namu_quote:
				if previous_blank {
					source = strings.TrimSuffix(source, "\n")
					if in_folding {
						source += "\n"
					} else {
						source += "<br>"
					}
					no_break = true
					break
				}
				if in_folding {
					if _, previous_paragraph := previous.(*namu_paragraph); previous_paragraph {
						no_break = false
						break
					}
				}
				no_break = true
			case *namu_rule:
				if previous_blank {
					source = strings.TrimSuffix(source, "\n")
					if in_folding {
						source += "\n"
					} else {
						source += "<br>"
					}
				}

				no_break = true
			}
			if _, joined := blocks[index].(*namu_joined); joined {
				no_break = true
			}
			if !no_break {
				source += "\n"
			}
		}
		source += block.Namu_source(class)
		if _, blank := block.(*namu_raw_block); !blank {
			_, previous_text = block.(*namu_paragraph)
		}
	}
	return source
}

func Namu_ast_hide_brackets(data string) string {
	return strings.NewReplacer(
		"[", "\x07",
		"(", "\ue001",
		")", "\ue002",
		",", "\ue003",
	).Replace(data)
}

var namu_ast_macromark_text_escapes = strings.NewReplacer(
	"[", `\[`,
	"]", `\]`,
	"(", `\(`,
	")", `\)`,
)

func Namu_ast_escape_macromark_text(data string) string {
	return namu_ast_macromark_text_escapes.Replace(data)
}

func Namu_ast_escape_argument_commas(data string) string {
	depth := 0
	var builder strings.Builder
	builder.Grow(len(data))
	for index := 0; index < len(data); index++ {
		switch data[index] {
		case '\\':

			if index+1 < len(data) && data[index+1] == '[' {
				builder.WriteByte('\x07')
				index++
				continue
			}
			builder.WriteByte(data[index])
			if index+1 < len(data) {
				index++
				builder.WriteByte(data[index])
			}
			continue
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				builder.WriteByte('\\')
			}
		}
		builder.WriteByte(data[index])
	}
	return builder.String()
}

func Namu_ast_unescape_slash(data string) string {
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

func Namu_alpha(number int) string {
	result := ""
	for number > 0 {
		number--
		result = string(rune('a'+number%26)) + result
		number /= 26
	}
	return result
}

func Namu_roman(number int) string {
	values := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	symbols := []string{"M", "CM", "shared.D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	result := ""
	for index, value := range values {
		for number >= value {
			result += symbols[index]
			number -= value
		}
	}
	return result
}

func Itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}
	return digits
}

func Default_value(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func Namu_literal_body_source(class *namu_ast, node *namu_literal) string {
	if !node.inline_body {
		return Namu_blocks_source(class, node.blocks, false)
	}

	source := ""
	for _, item := range class.Parse_inlines(node.raw) {
		source += item.Namu_inline_source(class)
	}
	return source
}
