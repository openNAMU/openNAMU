// Package macro renders the MacroMark family: the MacroMark engine together
// with its Markdown translator, which both produce MacroMark source.
package macro

import (
	"database/sql"
	"fmt"
	"net/url"
	"opennamu/route/tool"
	"opennamu/route/tool/markup/shared"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type macromark_footnote struct {
	name    string
	named   bool
	text    string
	numbers []int
	block   int
}

type macromark_footnote_reference struct {
	token string
	text  string
	name  string
}

type macromark_pending_heading struct {
	token  string
	level  int
	text   string
	folded bool
}

type macromark_toc_item struct {
	number string
	text   string
}

// Macromark_include_state_key carries the include context through renderer
// parameters, so nested renders keep the recursion budget without a global.
const Macromark_include_state_key = "__opennamu_include_state"

// Macromark_include_state is the per-render include budget.
type Macromark_include_state struct {
	Requester string
	Depth     int
	Counts    map[string]int
}

// Macromark_include_resolver renders an included document. The markup package
// installs it so the macro engine never imports the renderer dispatcher.
var Macromark_include_resolver func(db *sql.DB, doc_name string, requester string, target string, parameters map[string]any, depth int, counts map[string]int) (string, bool)

type macromark struct {
	db        *sql.DB
	data      map[string]string
	parameter map[string]any

	render_data    string
	render_data_js string

	temp_data       [][]string
	temp_data_raw   [][]string
	temp_data_count int

	toc_struct   []int
	toc_items    []macromark_toc_item
	syntax_count int

	backlink   [][]string
	link_count int

	footnotes           []macromark_footnote
	footnote_references []macromark_footnote_reference
	footnote_count      int
	footnote_prefix     string
	footnote_markers    []string
	footnote_blocks     []int
	open_folding        bool

	include_requester string
	include_depth     int
	include_counts    map[string]int
	pending_headings  []macromark_pending_heading

	result_markup     string
	translated_source bool
	defer_footnotes   bool
}

// Macromark_new_escaped builds a renderer from source that is already
// HTML-escaped (for example a NamuMark translation). Unlike Macromark_new it
// does not escape the data again, so translated macro source passes through.
func Macromark_new_escaped(db *sql.DB, data map[string]string, result_markup string, parameters ...map[string]any) *macromark {
	class := Macromark_new(db, data, result_markup, parameters...)
	class.render_data = data["data"]
	class.translated_source = true
	return class
}

func Macromark_new(db *sql.DB, data map[string]string, result_markup string, parameters ...map[string]any) *macromark {
	data_string := data["data"]
	footnote_seed := data["data"]
	if seed, ok := data["footnote_seed"]; ok && seed != "" {
		// Translated source must keep the footnote ids of the original document.
		footnote_seed = seed
	}
	footnote_prefix := "open_namu_fn_" + tool.Sha224(data["doc_name"] + footnote_seed)[:12]
	data_string = tool.HTML_escape(data_string)
	data_string = strings.Replace(data_string, "\r", "", -1)
	data_string = "\n" + data_string + "\n"

	parameter := map[string]any{}
	if len(parameters) > 0 && parameters[0] != nil {
		parameter = parameters[0]
	}

	include_depth := 0
	include_requester := ""
	include_counts := map[string]int{}
	if state, ok := parameter[Macromark_include_state_key].(*Macromark_include_state); ok && state != nil {
		include_depth = state.Depth
		include_requester = state.Requester
		if state.Counts != nil {
			include_counts = state.Counts
		}
	}

	return &macromark{
		db,
		data,
		parameter,

		data_string,
		"",

		[][]string{},
		[][]string{},
		0,

		[]int{0, 0, 0, 0, 0, 0},
		[]macromark_toc_item{},
		0,

		[][]string{},
		0,

		[]macromark_footnote{},
		[]macromark_footnote_reference{},
		0,
		footnote_prefix,
		[]string{},
		[]int{},
		false,
		include_requester,
		include_depth,
		include_counts,
		[]macromark_pending_heading{},

		result_markup,
		false,
		false,
	}
}

// macromark_temp_prefix marks the placeholders saved by Func_temp_save.
const macromark_temp_prefix = "<temp_save_"

func (class *macromark) Func_temp_save(data string, data_raw string) string {
	name := "<temp_save_" + strconv.Itoa(class.temp_data_count) + ">"

	class.temp_data = append(class.temp_data, []string{name, data})
	class.temp_data_raw = append(class.temp_data_raw, []string{name, data_raw})

	class.temp_data_count += 1

	return name
}

func (class macromark) Func_temp_restore(data string, to_raw bool) string {
	string_data := data
	list := class.temp_data
	if to_raw {
		list = class.temp_data_raw
	}
	if len(list) == 0 || !strings.Contains(string_data, macromark_temp_prefix) {
		return string_data
	}
	// Only the tokens that actually appear need a replacement pass. Without this
	// filter a document with many macros pays one full scan per token.
	present := map[string]bool{}
	mark_present := func(text string) {
		for offset := 0; offset < len(text); {
			index := strings.Index(text[offset:], macromark_temp_prefix)
			if index < 0 {
				return
			}
			start := offset + index
			end := strings.IndexByte(text[start:], '>')
			if end < 0 {
				return
			}
			present[text[start:start+end+1]] = true
			offset = start + end + 1
		}
	}
	mark_present(string_data)
	for for_a := len(list) - 1; for_a >= 0; for_a-- {
		if !present[list[for_a][0]] {
			continue
		}
		string_data = strings.Replace(string_data, list[for_a][0], list[for_a][1], 1)
		// A replacement may bring in further tokens, which stay replaceable.
		mark_present(list[for_a][1])
	}

	return string_data
}

// Get_render_setting mirrors the NamuMark NamuMark translator setting lookup.
func (class *macromark) Get_render_setting(name string) string {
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
	return "default"
}

// Is_view reports whether the current render is a full document view.
func (class *macromark) Is_view() bool {
	return class.data["include"] != "1" && (class.data["render_type"] == "normal" || class.data["render_type"] == "view" || class.data["render_type"] == "from")
}

// Is_limited_render reports whether heading folding and extra UI are disabled.
func (class *macromark) Is_limited_render() bool {
	return class.data["render_type"] == "thread" || class.data["render_type"] == "bbs"
}

type macro_data struct {
	function map[string]macro_transform_func
}

type macro_transform_func func(class *macromark, macro_name string, macro_data string, m_string string)

var heading_markdown = func(class *macromark, macro_name string, macro_data string, m_string string) {
	macro_data = Macromark_unescape_argument(macro_data)
	temp_name := class.Func_temp_save("\n## "+macro_data+"\n", m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

var heading_html = func(class *macromark, macro_name string, macro_data string, m_string string) {
	heading_level := tool.Str_to_int(macro_name[1:])
	arguments := class.Macromark_parse_arguments(macro_name, macro_data)
	rendered_heading := Macromark_join_positional(arguments)
	// The heading text feeds the id and the visible title, so the literal
	// backslash sentinel has to become a backslash here instead of at the end.
	rendered_heading = strings.ReplaceAll(rendered_heading, shared.Macromark_literal_backslash, "\\")

	// Defer numbering: macros resolve right-to-left, so headings are numbered
	// in document order once the whole render data is known.
	sentinel := "\x00OpenNamuHeadingPending" + strconv.Itoa(len(class.pending_headings)) + "\x00"
	class.pending_headings = append(class.pending_headings, macromark_pending_heading{
		token:  sentinel,
		level:  heading_level,
		text:   rendered_heading,
		folded: arguments.attributes["folded"] == "true",
	})
	class.render_data = strings.Replace(class.render_data, m_string, sentinel, 1)
}

// toc_number_text builds the dotted heading number for a level.
func (class *macromark) toc_number_text(level int) string {
	parts := []string{}
	for index := 0; index < level; index++ {
		if class.toc_struct[index] > 0 {
			parts = append(parts, strconv.Itoa(class.toc_struct[index]))
		}
	}
	return strings.Join(parts, ".")
}

// Resolve_pending_headings numbers headings in document order and replaces
// their placeholders. MacroMark processes macros right-to-left, so numbering is
// deferred until the final layout is known.
func (class *macromark) Resolve_pending_headings() {
	if len(class.pending_headings) == 0 {
		return
	}

	// Expand placeholders first: nested block macros keep their body in temp
	// tokens, so the heading sentinels must be visible to be positioned.
	class.render_data = class.Func_temp_restore(class.render_data, false)

	order := make([]int, len(class.pending_headings))
	for index := range order {
		order[index] = index
	}
	position_of := func(index int) int {
		position := strings.Index(class.render_data, class.pending_headings[index].token)
		if position < 0 {
			return 1 << 30
		}
		return position
	}
	sort.SliceStable(order, func(left int, right int) bool {
		return position_of(order[left]) < position_of(order[right])
	})

	for _, index := range order {
		heading := class.pending_headings[index]
		level := heading.level
		class.toc_struct[level-1]++
		for reset_index := level; reset_index < 6; reset_index++ {
			class.toc_struct[reset_index] = 0
		}
		number := class.toc_number_text(level)
		if class.Is_limited_render() {
			class.render_data = strings.Replace(class.render_data, "\n"+heading.token, heading.token, 1)
			body_text := strings.ReplaceAll(heading.text, "\\", shared.Macromark_literal_backslash)
			plain_heading := "<h" + strconv.Itoa(level) + ">" + number + ". " + body_text + "</h" + strconv.Itoa(level) + ">"
			class.render_data = strings.Replace(class.render_data, heading.token, plain_heading, 1)
			class.render_data = strings.Replace(class.render_data, plain_heading+"\n", plain_heading, 1)
			continue
		}
		class.toc_items = append(class.toc_items, macromark_toc_item{number: number, text: heading.text})

		heading_plain := strings.ReplaceAll(heading.text, shared.Macromark_literal_backslash, "\\")
		heading_id := regexp.MustCompile(`<[^<>]*>`).ReplaceAllString(heading_plain, "")
		heading_id = tool.HTML_unescape(heading_id)
		body_text := strings.ReplaceAll(heading.text, "\\", shared.Macromark_literal_backslash)
		heading_id_text := shared.Namumark_html_escape(heading_id)
		heading_id_text = strings.ReplaceAll(heading_id_text, "\\", shared.Macromark_literal_backslash)
		heading_edit := ""
		if class.Is_view() {
			heading_edit = `<a href="/edit/` + tool.Url_parser(class.data["doc_name"]) + `">✎</a>`
		}
		macro_name := "h" + strconv.Itoa(level)
		previous_close := ""
		if class.open_folding {
			class.render_data = strings.TrimSuffix(class.render_data, "<br>")
			previous_close = "</div></details>"
		}
		class.open_folding = true
		folded_heading := previous_close + `<details class="opennamu_heading_folding"`
		if !heading.folded {
			folded_heading += ` open`
		}
		folded_heading += `><summary><` + macro_name + ` id="` + heading_id_text + `"><a href="#toc" id="s-` + shared.Namumark_html_escape(number) + `">` + number + `.</a> ` + body_text + ` ` + heading_edit + `</` + macro_name + `></summary><div class="opennamu_folding"><back_br>`
		if previous_close != "" {
			// The previous heading body must not leave a break before its close.
			for {
				token_index := strings.Index(class.render_data, heading.token)
				if token_index < 0 {
					break
				}
				prefix := strings.TrimRight(class.render_data[:token_index], "\n")
				if prefix == class.render_data[:token_index] || !strings.HasSuffix(prefix, ">") {
					break
				}
				class.render_data = prefix + class.render_data[token_index:]
			}
			for {
				changed := false
				for _, break_prefix := range []string{"<br>", "\n"} {
					if strings.Contains(class.render_data, break_prefix+heading.token) {
						class.render_data = strings.Replace(class.render_data, break_prefix+heading.token, heading.token, 1)
						changed = true
					}
				}
				if !changed {
					break
				}
			}
		}
		class.render_data = strings.Replace(class.render_data, heading.token, folded_heading, 1)
		for strings.HasPrefix(class.render_data[strings.Index(class.render_data, folded_heading)+len(folded_heading):], "\n") {
			index := strings.Index(class.render_data, folded_heading) + len(folded_heading)
			class.render_data = class.render_data[:index] + strings.TrimPrefix(class.render_data[index:], "\n")
		}
	}
	class.pending_headings = nil
}

// Macromark_render_simple renders allowlisted simple tags honoring the
// bold/strike skin settings (main_css_bold, main_css_strike).
func Macromark_render_simple(class *macromark, macro_name string, macro_data string, m_string string) {
	body := Macromark_unescape_argument(macro_data)
	setting := ""
	switch macro_name {
	case "b":
		setting = class.Get_render_setting("main_css_bold")
	case "s":
		setting = class.Get_render_setting("main_css_strike")
	}

	html := "<" + macro_name + ">" + body + "</" + macro_name + ">"
	switch setting {
	case "delete":
		html = ""
	case "change":
		html = body
	}
	temp_name := class.Func_temp_save(html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

var simple_html = func(class *macromark, macro_name string, macro_data string, m_string string) {
	temp_name := class.Func_temp_save(Macromark_render_simple_html(macro_name, macro_data), m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

func Macromark_split_macro_data(class *macromark, macro_data string, count int) []string {
	data := class.Func_temp_restore(macro_data, false)
	data = strings.ReplaceAll(data, ",,", "<temp>")

	parts := strings.SplitN(data, ",", count)
	for index := range parts {
		parts[index] = strings.ReplaceAll(parts[index], "<temp>", ",")
	}

	return parts
}

func Macromark_safe_url(data string) string {
	data = strings.TrimSpace(data)
	if data == "" || strings.IndexFunc(data, unicode.IsControl) >= 0 {
		return "#"
	}

	parsed_url, err := url.Parse(data)
	if err != nil {
		return "#"
	}
	if parsed_url.Scheme != "" {
		switch strings.ToLower(parsed_url.Scheme) {
		case "http", "https", "ftp":
			if parsed_url.Host == "" || parsed_url.Opaque != "" {
				return "#"
			}
		case "mailto", "tel":
			if parsed_url.Opaque == "" && parsed_url.Path == "" {
				return "#"
			}
		default:
			return "#"
		}
	}

	return data
}

func Macromark_safe_external_url(data string) string {
	safe_url := Macromark_safe_url(data)
	parsed_url, err := url.Parse(safe_url)
	if err != nil || safe_url == "#" {
		return ""
	}

	switch strings.ToLower(parsed_url.Scheme) {
	case "http", "https", "ftp":
		if parsed_url.Host == "" || parsed_url.Opaque != "" {
			return ""
		}
	case "tel":
		if parsed_url.Opaque == "" && parsed_url.Path == "" {
			return ""
		}
	case "":
		if !strings.HasPrefix(safe_url, "//") || parsed_url.Host == "" {
			return ""
		}
	default:
		return ""
	}
	return safe_url
}

var block_html = func(class *macromark, macro_name string, macro_data string, m_string string) {
	macro_data = Macromark_unescape_argument(macro_data)
	temp_name := class.Func_temp_save(
		"<"+macro_name+"><back_br>"+macro_data+"</"+macro_name+"><back_br>",
		m_string,
	)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

var markdown_image_html = func(class *macromark, macro_name string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("img", macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, macro_data, 1)
		return
	}

	source := ""
	alt := ""
	title := ""
	if len(arguments.attributes) > 0 {
		source = arguments.attributes["src"]
		title = arguments.attributes["title"]
		if len(arguments.positional) > 0 {
			alt = arguments.positional[0]
		}
	} else if len(arguments.positional) > 0 {
		source = arguments.positional[0]
		if len(arguments.positional) > 1 {
			alt = strings.Join(arguments.positional[1:], ",")
		}
	}
	if source == "" {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}

	source = Macromark_safe_url(tool.HTML_unescape(source))
	title_attr := Macromark_html_title_attribute(title)

	temp_name := class.Func_temp_save(
		"<img src=\""+tool.HTML_escape(source)+"\" alt=\""+tool.HTML_escape(tool.HTML_unescape(alt))+"\""+title_attr+">",
		m_string,
	)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

func Macromark_html_title_attribute(title string) string {
	if title == "" {
		return ""
	}
	return " title=\"" + tool.HTML_escape(tool.HTML_unescape(title)) + "\""
}

func Macromark_render_direct_link(class *macromark, target string, label string, m_string string) {
	Macromark_render_direct_link_with_title(class, target, label, "", m_string)
}

func Macromark_render_direct_link_with_title(class *macromark, target string, label string, title string, m_string string) {
	temp_name := class.Func_temp_save(
		"<a href=\""+tool.HTML_escape(target)+"\""+Macromark_html_title_attribute(title)+">"+label+"</a>",
		m_string,
	)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

func Macromark_render_ref(class *macromark, macro_name string, macro_data string, m_string string) {
	if class.defer_footnotes {
		// A nested inline render leaves footnote references for the document
		// renderer so numbering stays global.
		temp_name := class.Func_temp_save(m_string, m_string)
		class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
		return
	}
	arguments := class.Macromark_parse_arguments("ref", macro_data)
	if !arguments.valid || len(arguments.positional) == 0 {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	reference_text := Macromark_join_positional(arguments)

	reference_marker := fmt.Sprintf("OpenNamuFootnoteReference%06d", len(class.footnote_references))
	reference_placeholder := class.Func_temp_save(reference_marker, m_string)
	class.footnote_references = append(class.footnote_references, macromark_footnote_reference{
		token: reference_marker,
		text:  reference_text,
		name:  arguments.attributes["name"],
	})
	class.render_data = strings.Replace(class.render_data, m_string, reference_placeholder, 1)
}

func (class *macromark) Render_footnote_references() {
	if class.defer_footnotes || len(class.footnote_references) == 0 {
		return
	}
	class.render_data = class.Func_temp_restore(class.render_data, false)

	type positioned_reference struct {
		reference macromark_footnote_reference
		position  int
	}

	marker_positions := []int{}
	for _, marker := range class.footnote_markers {
		marker_positions = append(marker_positions, strings.Index(class.render_data, marker))
	}

	positioned_references := []positioned_reference{}
	for _, reference := range class.footnote_references {
		position := strings.Index(class.render_data, reference.token)
		if position >= 0 {
			positioned_references = append(positioned_references, positioned_reference{reference: reference, position: position})
		}
	}
	sort.SliceStable(positioned_references, func(left int, right int) bool {
		return positioned_references[left].position < positioned_references[right].position
	})

	marker_passed := 0
	for _, positioned := range positioned_references {
		reference := positioned.reference
		block_index := 0
		for _, marker_position := range marker_positions {
			if marker_position >= 0 && marker_position < positioned.position {
				block_index++
			}
		}
		// Every NamuMark [각주] marker consumes one footnote number.
		for marker_passed < block_index {
			class.footnote_count++
			marker_passed++
		}
		class.footnote_count++
		note_index := -1
		if reference.name != "" {
			for index, note := range class.footnotes {
				if note.named && note.name == reference.name {
					note_index = index
					break
				}
			}
		} else if reference.text != "" {
			for index, note := range class.footnotes {
				if !note.named && note.text == reference.text {
					note_index = index
					break
				}
			}
		}
		if note_index < 0 {
			note_text := reference.text
			if reference.name != "" && note_text == "" {
				// A bare named reference takes its text from the later
				// definition, like the NamuMark renderer.
				for _, later := range class.footnote_references {
					if later.name == reference.name && later.text != "" {
						note_text = later.text
						break
					}
				}
			}
			new_footnote := macromark_footnote{text: note_text}
			if reference.name != "" {
				new_footnote.name = reference.name
				new_footnote.named = true
			} else {
				new_footnote.name = strconv.Itoa(class.footnote_count)
			}
			class.footnotes = append(class.footnotes, new_footnote)
			note_index = len(class.footnotes) - 1
		}

		if len(class.footnotes[note_index].numbers) == 0 {
			class.footnotes[note_index].block = block_index
		}
		class.footnotes[note_index].numbers = append(class.footnotes[note_index].numbers, class.footnote_count)
		footnote := class.footnotes[note_index]
		first_number := footnote.numbers[0]
		number_text := strconv.Itoa(class.footnote_count)
		label_text := footnote.name
		if class.Get_render_setting("main_css_footnote_number") == "only_number" {
			label_text = strconv.Itoa(first_number)
		}
		if footnote.named && class.Get_render_setting("main_css_view_real_footnote_num") == "on" {
			label_text += " (" + number_text + ")"
		}
		ref_id := class.footnote_prefix + "rfn_" + number_text
		footnote_id := class.footnote_prefix + "fn_" + strconv.Itoa(first_number)
		// NamuMark derives the reference title from the footnote body text.
		title_text := shared.Namumark_escape_value(regexp.MustCompile(`<[^<>]*>`).ReplaceAllString(footnote.text, ""))
		reference_html := `<sup><a title="` + title_text + `" id="` + ref_id + `" href="#` + footnote_id + `">(` + shared.Namumark_escape_value(label_text) + `)</a></sup>`
		switch class.Get_render_setting("main_css_footnote_set") {
		case "spread", "popup":
			reference_html = `<sup><a title="` + title_text + `" id="` + ref_id + `" href="javascript:void(0);">(` + shared.Namumark_escape_value(label_text) + `)</a></sup><span class="opennamu_spead_footnote" id="` + ref_id + `_load" style="display: none;"></span>`
		case "popover":
			reference_html = `<span id="` + ref_id + `_over" onclick="opennamu_do_footnote_popover('` + ref_id + `', '` + footnote_id + `', undefined, 'open');"><sup><a title="` + title_text + `" id="` + ref_id + `" href="javascript:void(0);">(` + shared.Namumark_escape_value(label_text) + `)</a></sup><span class="opennamu_popup_footnote" id="` + ref_id + `_load" style="display: none;"></span></span>`
		}
		class.render_data = strings.Replace(class.render_data, reference.token, reference_html, 1)
	}
}

func (class *macromark) Render_footnotes() string {
	return class.Render_footnote_block(0)
}

// Render_footnote_block renders the footnotes assigned to one marker position.
func (class *macromark) Render_footnote_block(block_index int) string {
	notes := []macromark_footnote{}
	for _, note := range class.footnotes {
		if note.block == block_index {
			notes = append(notes, note)
		}
	}
	if len(notes) == 0 {
		return ""
	}

	footnote_html := `<div class="opennamu_footnote">`
	for index, note := range notes {
		if index > 0 {
			footnote_html += `<hr class="main_hr">`
		}

		first_number := note.numbers[0]
		first_number_text := strconv.Itoa(first_number)
		label_text := shared.Namumark_escape_value(note.name)
		if len(note.numbers) > 1 {
			footnote_html += `(` + label_text + `) `
			for _, number := range note.numbers {
				number_text := strconv.Itoa(number)
				footnote_html += `<sup><a id="` + class.footnote_prefix + `fn_` + number_text + `" href="#` + class.footnote_prefix + `rfn_` + number_text + `">(` + number_text + `)</a></sup> `
			}
		} else {
			footnote_html += `<a id="` + class.footnote_prefix + `fn_` + first_number_text + `" href="#` + class.footnote_prefix + `rfn_` + first_number_text + `">(` + label_text + `) </a> `
		}
		note_text := strings.ReplaceAll(note.text, "<back_br>", "")
		note_text = strings.ReplaceAll(note_text, "<front_br>", "")
		footnote_html += `<footnote_title id="` + class.footnote_prefix + `fn_` + first_number_text + `_title">` + note_text + `</footnote_title>`
	}
	return footnote_html + `</div>`
}

func Macromark_render_checkbox(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("checkbox", macro_data)
	if !arguments.valid || len(arguments.positional) != 1 || (arguments.positional[0] != "true" && arguments.positional[0] != "false") {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	checkbox_html := `<input disabled="" type="checkbox"> `
	if arguments.positional[0] == "true" {
		checkbox_html = `<input checked="" disabled="" type="checkbox"> `
	}
	temp_name := class.Func_temp_save(checkbox_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_simple_html renders an allowlisted MacroMark simple-tag body.
func Macromark_render_simple_html(macro_name string, macro_data string) string {
	switch macro_name {
	case "b", "i", "u", "s", "mark", "sup", "sub":
		return "<" + macro_name + ">" + Macromark_unescape_argument(macro_data) + "</" + macro_name + ">"
	default:
		return Macromark_unescape_argument(macro_data)
	}
}

// Macromark_render_horizontal_rule_html returns the shared horizontal-rule fragment.
func Macromark_render_horizontal_rule_html() string {
	return "<hr>"
}

// Macromark_render_unordered_list_html wraps already-rendered list items in a ul element.
func Macromark_render_unordered_list_html(body string) string {
	return "<ul>" + body + "</ul>"
}

// Macromark_list_item_class returns the NamuMark li class for a nesting depth.
func Macromark_list_item_class(depth int, ordered bool) string {
	if ordered {
		return "opennamu_list_none"
	}
	level := depth + 1
	if level > 5 {
		level = 5
	}
	return "opennamu_list_" + strconv.Itoa(level)
}

// Macromark_flatten_list_body rewrites a rendered MacroMark list body into the
// flat li sequence used by the NamuMark renderer. Margins and classes are
// recomputed from the nesting depth and ordered bodies get NamuMark number
// prefixes. Bodies that do not scan as a balanced list stay unchanged.
func Macromark_flatten_list_body(body string, ordered bool, start int) string {
	if ordered && start < 1 {
		start = 1
	}
	type list_level struct {
		number     int
		li_open    bool
		skip_close bool
	}
	levels := []list_level{{number: start - 1}}
	var result strings.Builder
	balanced := true
	index := 0
	for index < len(body) && balanced {
		if end := Macromark_list_container_end(body, index); end > index {
			// A block element keeps its own markup. Its inner lists still get the
			// NamuMark classes, so the container content is flattened on its own.
			container := body[index:end]
			result.WriteString(Macromark_flatten_document_lists(container))
			index = end
			continue
		}

		switch {
		case strings.HasPrefix(body[index:], "<ul>"):
			current := len(levels) - 1
			if levels[current].li_open {
				result.WriteString("</li>")
				levels[current].li_open = false
				levels[current].skip_close = true
			}
			levels = append(levels, list_level{})
			index += len("<ul>")
		case strings.HasPrefix(body[index:], "</ul>"):
			if len(levels) > 1 {
				levels = levels[:len(levels)-1]
			} else {
				balanced = false
			}
			index += len("</ul>")
		case strings.HasPrefix(body[index:], "<li>"):
			depth := len(levels) - 1
			levels[depth].li_open = true
			result.WriteString(`<li style="margin-left: ` + strconv.Itoa(depth*20) + `px;" class="` + Macromark_list_item_class(depth, ordered && depth == 0) + `">`)
			if ordered && depth == 0 {
				levels[0].number++
				result.WriteString(strconv.Itoa(levels[0].number) + ". ")
			}
			index += len("<li>")
		case strings.HasPrefix(body[index:], "<li "):
			tag_end := strings.IndexByte(body[index:], '>')
			if tag_end < 0 {
				balanced = false
				break
			}
			depth := len(levels) - 1
			open_tag := body[index : index+tag_end+1]
			levels[depth].li_open = true
			existing_margin := 0
			if margin_start := strings.Index(open_tag, "margin-left: "); margin_start >= 0 {
				margin_text := open_tag[margin_start+len("margin-left: "):]
				if px_index := strings.Index(margin_text, "px"); px_index >= 0 {
					existing_margin = tool.Str_to_int(margin_text[:px_index])
				}
			}
			if existing_margin >= depth*20 && !(ordered && depth == 0) {
				// Already rendered at this depth or deeper: keep its structure.
				result.WriteString(open_tag)
				index += tag_end + 1
				break
			}
			result.WriteString(`<li style="margin-left: ` + strconv.Itoa(depth*20) + `px;" class="` + Macromark_list_item_class(depth, ordered && depth == 0 || strings.Contains(open_tag, `class="opennamu_list_none"`)) + `">`)
			if ordered && depth == 0 {
				levels[0].number++
				result.WriteString(strconv.Itoa(levels[0].number) + ". ")
			}
			index += tag_end + 1
		case strings.HasPrefix(body[index:], "</li>"):
			depth := len(levels) - 1
			if levels[depth].skip_close {
				levels[depth].skip_close = false
			} else {
				result.WriteString("</li>")
				levels[depth].li_open = false
			}
			index += len("</li>")
		default:
			result.WriteByte(body[index])
			index++
		}
	}
	if !balanced || len(levels) != 1 {
		return body
	}
	return result.String()
}

// Macromark_list_containers lists the block elements whose content must not be
// flattened by the list pass (a folding or wiki block keeps its own lists).
var Macromark_list_containers = []string{"details", "div", "pre", "code", "table", "blockquote", "syntax"}

// Macromark_list_container_end returns the end offset of a block container that
// starts at index, or -1 when the text at index is not a container.
func Macromark_list_container_end(body string, index int) int {
	if index >= len(body) || body[index] != '<' {
		return -1
	}
	rest := body[index:]
	if strings.HasPrefix(rest, "</") {
		return -1
	}
	for _, name := range Macromark_list_containers {
		if !strings.HasPrefix(rest, "<"+name) {
			continue
		}
		tag_end := strings.IndexByte(rest, '>')
		if tag_end < 0 {
			return -1
		}
		if strings.HasSuffix(rest[:tag_end], "/") {
			return index + tag_end + 1
		}

		depth := 1
		offset := tag_end + 1
		for offset < len(rest) {
			next := strings.IndexByte(rest[offset:], '<')
			if next < 0 {
				return -1
			}
			next += offset
			switch {
			case strings.HasPrefix(rest[next:], "</"+name):
				depth--
				if depth == 0 {
					close_end := strings.IndexByte(rest[next:], '>')
					if close_end < 0 {
						return -1
					}
					return index + next + close_end + 1
				}
			case strings.HasPrefix(rest[next:], "<"+name) && len(rest) > next+len(name)+1 && (rest[next+len(name)+1] == '>' || rest[next+len(name)+1] == ' '):
				depth++
			}
			offset = next + 1
		}

		return -1
	}

	return -1
}

// Macromark_render_list_item_html wraps already-rendered content in a li element.
func Macromark_render_list_item_html(body string, style string, class_name string) string {
	attributes := ""
	if style != "" {
		attributes += ` style="` + tool.HTML_escape(style) + `"`
	}
	if class_name != "" {
		attributes += ` class="` + tool.HTML_escape(class_name) + `"`
	}
	return "<li" + attributes + ">" + body + "</li>"
}

// Macromark_prefix_ordered_body adds NamuMark number prefixes and the
// opennamu_list_none class to the plain top-level items of an ordered body.
// Deeper items stay untouched so the final list pass keeps their structure.
func Macromark_prefix_ordered_body(body string, start int, raw bool) string {
	// Markdown ordered lists may start at 0.
	if start < 0 {
		start = 0
	}
	var result strings.Builder
	number := start - 1
	index := 0
	for index < len(body) {
		if strings.HasPrefix(body[index:], "<li>") {
			number++
			result.WriteString(`<li style="margin-left: 0px;" class="opennamu_list_none">`)
			if !raw {
				result.WriteString(strconv.Itoa(number) + ". ")
			}
			index += len("<li>")
			continue
		}
		result.WriteByte(body[index])
		index++
	}
	return result.String()
}

// Macromark_flatten_document_lists applies the NamuMark flat list structure to
// every balanced ul region of the final render data in one pass so nesting
// depth is counted from the complete tree.
func Macromark_flatten_document_lists(data string) string {
	var result strings.Builder
	index := 0
	for index < len(data) {
		ul_start := strings.Index(data[index:], "<ul>")
		if ul_start < 0 {
			result.WriteString(data[index:])
			break
		}
		ul_start += index
		result.WriteString(data[index:ul_start])
		depth := 1
		scan := ul_start + len("<ul>")
		for scan < len(data) && depth > 0 {
			if strings.HasPrefix(data[scan:], "<ul>") {
				depth++
				scan += len("<ul>")
			} else if strings.HasPrefix(data[scan:], "</ul>") {
				depth--
				scan += len("</ul>")
			} else {
				scan++
			}
		}
		if depth != 0 {
			result.WriteString(data[ul_start : ul_start+len("<ul>")])
			index = ul_start + len("<ul>")
			continue
		}
		region_body := data[ul_start+len("<ul>") : scan-len("</ul>")]
		result.WriteString("<ul>" + Macromark_flatten_list_body(region_body, false, 1) + "</ul>")
		index = scan
	}
	return result.String()
}

// Macromark_render_quote_html builds the NamuMark-style quote wrapper.
func Macromark_render_quote_html(body string) string {
	return `<hr class="mini_hr"><blockquote><div>` + body + `</div></blockquote><hr class="mini_hr">`
}

// Macromark_render_quote renders q/blockquote bodies with the NamuMark quote
// wrapper. Nested quotes keep the NamuMark flow without a leading break.
func Macromark_render_quote(class *macromark, _ string, macro_data string, m_string string) {
	body := class.Func_temp_restore(Macromark_unescape_argument(macro_data), false)
	temp_name := class.Func_temp_save(Macromark_render_quote_html(body)+"<back_br>", m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_math_html_escaped builds math markup from already escaped expressions.
func Macromark_math_html_escaped(expression string, data_expression string, display_math bool) string {
	tag_name := "code"
	class_name := "opennamu_math"
	if display_math {
		tag_name = "span"
		class_name += " katex-display"
	}
	return "<" + tag_name + ` class="` + class_name + `" data-math="` + data_expression + `">` + expression + "</" + tag_name + ">"
}

func Macromark_render_math(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("math", macro_data)
	if !arguments.valid || len(arguments.positional) == 0 {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	expression := tool.HTML_unescape(strings.TrimSpace(strings.ReplaceAll(Macromark_join_positional(arguments), "\n", " ")))
	if expression == "" {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}

	display_math := arguments.attributes["display"] == "true"
	data_expression := expression
	if display_math && !strings.HasPrefix(strings.TrimSpace(data_expression), `\displaystyle`) {
		data_expression = `\displaystyle ` + data_expression
	}
	escaped_expression := shared.Namumark_html_escape(expression)
	escaped_data_expression := shared.Namumark_html_escape(data_expression)
	math_html := Macromark_math_html_escaped(escaped_expression, escaped_data_expression, display_math)
	temp_name := class.Func_temp_save(math_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_anchor renders the NamuMark [anchor(id)] span.
func Macromark_render_anchor(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("anchor", macro_data)
	if !arguments.valid || len(arguments.positional) == 0 {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	anchor := strings.TrimSpace(tool.HTML_unescape(arguments.positional[0]))
	if anchor == "" {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	temp_name := class.Func_temp_save(`<span id="`+shared.Namumark_html_escape(anchor)+`"></span>`, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_joke renders the NamuMark [joke(...)] span.
func Macromark_render_joke(class *macromark, _ string, macro_data string, m_string string) {
	body := Macromark_unescape_argument(macro_data)
	temp_name := class.Func_temp_save(`<span class="opennamu_joke">`+body+`</span>`, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_ruby renders the NamuMark [ruby(main,ruby=...,color=...)] structure.
func Macromark_render_ruby(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("ruby", macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	main_text := ""
	if len(arguments.positional) > 0 {
		main_text = arguments.positional[0]
	}
	ruby_text := arguments.attributes["ruby"]
	if ruby_text == "" && len(arguments.positional) > 1 {
		// [ruby(원문, 루비)] is a common shorthand; the documented form uses
		// ruby= but falling back to the second positional keeps both working.
		ruby_text = strings.TrimSpace(arguments.positional[1])
	}
	color := shared.Namumark_middle_style(arguments.attributes["color"])
	if color != "" {
		color += ";"
	}

	ruby_html := `<ruby>` + main_text + `<rp>(</rp><rt>`
	if color != "" {
		ruby_html += `<span style="color:` + shared.Namumark_html_escape(tool.HTML_unescape(color)) + `">` + ruby_text + `</span>`
	} else {
		ruby_html += ruby_text
	}
	ruby_html += `</rt><rp>)</rp></ruby>`
	temp_name := class.Func_temp_save(ruby_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_color renders the NamuMark text-color middle syntax. When a
// dark value is present it follows the main_css_darkmode setting.
func Macromark_render_color(class *macromark, macro_name string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments(macro_name, macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	property := "color"
	if macro_name == "bgcolor" {
		property = "background-color"
	}
	value := arguments.attributes["color"]
	if dark_value, ok := arguments.attributes["dark"]; ok && class.Get_render_setting("main_css_darkmode") == "1" {
		value = dark_value
	}
	if value == "" {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	body := class.Func_temp_restore(Macromark_join_positional(arguments), false)
	temp_name := class.Func_temp_save(`<span style="`+property+`:`+shared.Namumark_html_escape(tool.HTML_unescape(value))+`">`+body+`</span>`, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_size renders the NamuMark font-size middle syntax.
func Macromark_render_size(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("size", macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	sizes := map[string]string{
		"+5": "200", "+4": "180", "+3": "160", "+2": "140", "+1": "120",
		"-1": "90", "-2": "80", "-3": "70", "-4": "60", "-5": "50",
	}
	size, ok := sizes[arguments.attributes["level"]]
	if !ok {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	body := class.Func_temp_restore(Macromark_join_positional(arguments), false)
	temp_name := class.Func_temp_save(`<span style="font-size:`+size+`%">`+body+`</span>`, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_media_macro_names lists the NamuMark media macros that MacroMark
// renders natively so both markups share one source syntax.
var Macromark_media_macro_names = []string{
	"youtube", "nicovideo", "navertv", "kakaotv", "vimeo",
	"instagram", "twitter", "tiktok", "facebook",
}

// Macromark_is_media_macro reports whether name is a promoted media macro.
func Macromark_is_media_macro(name string) bool {
	for _, media_name := range Macromark_media_macro_names {
		if media_name == name {
			return true
		}
	}
	return false
}

// Macromark_render_media_macro renders the NamuMark iframe media macros. URL
// resolution and validation mirror the NamuMark NamuMark translator so the
// promoted syntax keeps byte-identical output.
func Macromark_render_media_macro(class *macromark, macro_name string, macro_data string, m_string string) {
	literal := func() {
		temp_name := class.Func_temp_save(m_string, m_string)
		class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
	}

	media_name := strings.ToLower(macro_name)
	code := ""
	data := tool.HTML_unescape(macro_data)
	width := "640px"
	height := "360px"
	start := ""
	end := ""
	switch media_name {
	case "instagram", "tiktok":
		width, height = "360px", "480px"
	case "facebook":
		width, height = "500px", "616px"
	case "twitter":
		width, height = "480px", "480px"
	}

	for _, item := range shared.Namumark_split_macro_args(data) {
		parts := strings.SplitN(item, "=", 2)
		if len(parts) == 2 {
			switch strings.ToLower(strings.TrimSpace(parts[0])) {
			case "width":
				width = shared.Namumark_middle_style(shared.Namumark_file_px(parts[1]))
			case "height":
				height = shared.Namumark_middle_style(shared.Namumark_file_px(parts[1]))
			case "start":
				start = parts[1]
			case "end":
				end = parts[1]
			case "https://www.youtube.com/watch?v":
				if media_name == "youtube" {
					code = parts[1]
				}
			}
		} else if code == "" {
			code = strings.TrimSpace(item)
		}
	}
	if code == "" || width == "" || height == "" {
		literal()
		return
	}

	valid_code := regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	src := ""
	title := ""
	switch media_name {
	case "youtube":
		if strings.HasPrefix(code, "https://youtu.be/") {
			code = strings.TrimPrefix(code, "https://youtu.be/")
		} else if strings.Contains(code, "youtube.com/watch?v=") {
			code = strings.SplitN(strings.SplitN(code, "youtube.com/watch?v=", 2)[1], "&", 2)[0]
		} else if strings.Contains(code, "youtube.com/embed/") {
			code = strings.TrimPrefix(strings.SplitN(code, "?", 2)[0], "https://www.youtube.com/embed/")
		}
		if !valid_code.MatchString(code) {
			literal()
			return
		}
		src = "https://www.youtube.com/embed/" + code
		query := []string{}
		if regexp.MustCompile(`^[0-9]+$`).MatchString(start) {
			query = append(query, "start="+start)
		}
		if regexp.MustCompile(`^[0-9]+$`).MatchString(end) {
			query = append(query, "end="+end)
		}
		if len(query) > 0 {
			src += "?" + strings.Join(query, "&")
		}
		title = "YouTube"
	case "instagram":
		code = strings.TrimSuffix(strings.TrimPrefix(code, "https://www.instagram.com/p/"), "/")
		if !valid_code.MatchString(code) {
			literal()
			return
		}
		src = "https://www.instagram.com/p/" + code + "/embed/"
		title = "Instagram"
	case "facebook":
		if !shared.Namumark_is_external_link(code) {
			literal()
			return
		}
		src = "https://www.facebook.com/plugins/post.php?href=" + url.QueryEscape(code) + "&width=" + url.QueryEscape(width) + "&height=" + url.QueryEscape(height)
		title = "Facebook"
	case "tiktok":
		code = strings.TrimPrefix(code, "https://www.tiktok.com/@")
		if strings.Contains(code, "/video/") {
			code = strings.SplitN(code, "/video/", 2)[1]
		}
		if !valid_code.MatchString(code) {
			literal()
			return
		}
		src = "https://www.tiktok.com/embed/v2/" + code
		title = "TikTok"
	case "kakaotv":
		code = strings.TrimPrefix(code, "https://tv.kakao.com/v/")
		if !valid_code.MatchString(code) {
			literal()
			return
		}
		src = "https://tv.kakao.com/embed/player/cliplink/" + code + "?service=kakao_tv"
		title = "KakaoTV"
	case "navertv":
		code = strings.TrimPrefix(code, "https://tv.naver.com/v/")
		if !valid_code.MatchString(code) {
			literal()
			return
		}
		src = "https://tv.naver.com/embed/" + code
		title = "NaverTV"
	case "nicovideo":
		code = strings.TrimPrefix(code, "https://www.nicovideo.jp/watch/")
		if !valid_code.MatchString(code) {
			literal()
			return
		}
		src = "https://embed.nicovideo.jp/watch/" + code
		title = "Niconico"
	case "vimeo":
		code = strings.TrimPrefix(code, "https://vimeo.com/")
		if !valid_code.MatchString(code) {
			literal()
			return
		}
		src = "https://player.vimeo.com/video/" + code
		title = "Vimeo"
	case "twitter":
		media_url, err := url.Parse(code)
		if err != nil || (strings.ToLower(media_url.Scheme) != "http" && strings.ToLower(media_url.Scheme) != "https") {
			literal()
			return
		}
		media_host := strings.ToLower(media_url.Hostname())
		if media_host != "twitter.com" && media_host != "www.twitter.com" && media_host != "x.com" && media_host != "www.x.com" {
			literal()
			return
		}
		src = "https://twitframe.com/show?url=" + url.QueryEscape(code)
		if class.Get_render_setting("main_css_darkmode") == "1" {
			src += "&theme=dark"
		}
		title = "Twitter"
	default:
		literal()
		return
	}

	iframe_html := `<iframe title="` + shared.Namumark_html_escape(title) + `" style="width:` + shared.Namumark_html_escape(width) + `;height:` + shared.Namumark_html_escape(height) + `;" src="` + shared.Namumark_html_escape(src) + `" frameborder="0" allowfullscreen loading="lazy"></iframe>`
	temp_name := class.Func_temp_save(iframe_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_clearfix renders the NamuMark [clearfix] macro.
func Macromark_render_clearfix(class *macromark, _ string, _ string, m_string string) {
	temp_name := class.Func_temp_save(`<div style="clear: both;"></div>`, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_now renders the NamuMark [date]/[datetime] macros.
func Macromark_render_now(class *macromark, _ string, _ string, m_string string) {
	temp_name := class.Func_temp_save(tool.Get_time(), m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_toc renders the NamuMark table-of-contents placeholders.
func Macromark_render_toc(class *macromark, _ string, _ string, m_string string) {
	if class.Is_limited_render() {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}
	temp_name := class.Func_temp_save("<toc_data>", m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_pagecount renders the total document count. Both the bare and
// argument forms share the same output.
func Macromark_render_pagecount(class *macromark, _ string, macro_data string, m_string string) {
	if class.Is_limited_render() {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}
	count := "0"
	// NamuMark only counts the whole wiki; a namespace argument renders 0.
	if class.db != nil && strings.TrimSpace(Macromark_unescape_argument(macro_data)) == "" {
		tool.QueryRow_DB(class.db, "select data from other where name = 'count_all_title'", []any{&count})
	}
	temp_name := class.Func_temp_save(count, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_vote renders the document macro [vote(id)] as a card that
// links to the vote page, so a document can embed a vote without a manual link.
func Macromark_render_vote(class *macromark, _ string, macro_data string, m_string string) {
	id := strings.TrimSpace(tool.HTML_unescape(Macromark_unescape_argument(macro_data)))
	html := tool.Vote_macro_html(class.db, id)
	if html == "" {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}

	temp_name := class.Func_temp_save(html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_date_macro renders the NamuMark age/dday/dmonth/dyear macros.
func Macromark_render_date_macro(class *macromark, macro_name string, macro_data string, m_string string) {
	result := shared.Namumark_macro_date(tool.HTML_unescape(Macromark_unescape_argument(macro_data)), strings.ToLower(macro_name))
	temp_name := class.Func_temp_save(result, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_timeif renders the NamuMark [timeif(date,before=..,after=..)] macro.
func Macromark_render_timeif(class *macromark, _ string, macro_data string, m_string string) {
	main_data := ""
	before_data := ""
	after_data := ""
	for _, item := range shared.Namumark_split_macro_args(tool.HTML_unescape(Macromark_unescape_argument(macro_data))) {
		parts := strings.SplitN(item, "=", 2)
		if len(parts) == 2 {
			switch strings.ToLower(strings.TrimSpace(parts[0])) {
			case "before":
				before_data = parts[1]
			case "after":
				after_data = parts[1]
			}
		} else if main_data == "" {
			main_data = strings.TrimSpace(item)
		}
	}
	result := "invalid date"
	if parsed, err := shared.Namumark_parse_date(main_data); err == nil {
		result = after_data
		if parsed.After(shared.Namumark_date_now()) {
			result = before_data
		}
	}
	temp_name := class.Func_temp_save(result, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_username renders the NamuMark [username(...)] macro.
func Macromark_render_username(class *macromark, _ string, macro_data string, m_string string) {
	data := Macromark_unescape_argument(macro_data)
	if strings.TrimSpace(data) == "" {
		temp_name := class.Func_temp_save(m_string, m_string)
		class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
		return
	}
	username := ""
	render := true
	load_name := false
	for _, item := range shared.Namumark_split_macro_args(tool.HTML_unescape(data)) {
		parts := strings.SplitN(item, "=", 2)
		if len(parts) == 2 {
			switch strings.ToLower(strings.TrimSpace(parts[0])) {
			case "render":
				render = strings.TrimSpace(parts[1]) != "0"
			case "load_name":
				load_name = strings.TrimSpace(parts[1]) == "1"
			}
		} else if username == "" {
			username = item
		}
	}
	if load_name {
		username = shared.Namumark_render_parameter_value(class.parameter["ip"])
	}
	class_name := ""
	if render {
		class_name = "opennamu_render_ip"
	}
	username_html := `<span class="` + class_name + `">` + shared.Namumark_escape_value(username) + `</span>`
	temp_name := class.Func_temp_save(username_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_lastedit renders the NamuMark [lastedit(doc,view=full)] macro.
// Macromark_split_escaped_args splits macro arguments on unescaped commas so a
// document title may contain "\," (or "\\,") and stay one argument.
func Macromark_split_escaped_args(data string) []string {
	parts := []string{}
	var current strings.Builder
	for index := 0; index < len(data); index++ {
		if data[index] == ',' {
			backslashes := 0
			for scan := index - 1; scan >= 0 && data[scan] == '\\'; scan-- {
				backslashes++
			}
			if backslashes%2 == 1 {
				value := current.String()
				if strings.HasSuffix(value, "\\") {
					current.Reset()
					current.WriteString(strings.TrimSuffix(value, "\\"))
				}
				current.WriteByte(',')
				continue
			}
			parts = append(parts, current.String())
			current.Reset()
			continue
		}
		current.WriteByte(data[index])
	}
	parts = append(parts, current.String())
	return parts
}

func Macromark_render_lastedit(class *macromark, _ string, macro_data string, m_string string) {
	if class.Is_limited_render() {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}
	target := ""
	full := false
	for _, part := range Macromark_split_escaped_args(macro_data) {
		part = tool.HTML_unescape(Macromark_unescape_argument(part))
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
	result := "0"
	if class.db != nil && target != "" {
		target = shared.Namumark_normalize_target(class.data["doc_name"], target)
		date_data := ""
		tool.QueryRow_DB(class.db, "select set_data from data_set where doc_name = ? and set_name = 'last_edit'", []any{&date_data}, target)
		if date_data != "" {
			result = date_data
			if !full && strings.Contains(date_data, " ") {
				result = strings.SplitN(date_data, " ", 2)[0]
			}
		}
	}
	temp_name := class.Func_temp_save(result, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_category_count renders the NamuMark [category_count(category)] macro.
func Macromark_render_category_count(class *macromark, _ string, macro_data string, m_string string) {
	result := "0"
	if class.db != nil {
		parts := shared.Namumark_split_macro_args(tool.HTML_unescape(Macromark_unescape_argument(macro_data)))
		if len(parts) > 0 && parts[0] != "" {
			target := shared.Namumark_normalize_target(class.data["doc_name"], parts[0])
			target = strings.TrimPrefix(strings.TrimPrefix(target, "category:"), "분류:")
			if target != "" {
				target = "category:" + target
				if actual, exists := shared.Namumark_find_document(class.db, target); exists {
					target = actual
				}
				result = strconv.Itoa(tool.Get_category_document_count(class.db, target))
			}
		}
	}
	temp_name := class.Func_temp_save(result, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// shared.Macromark_literal_newline marks a newline that must survive the presentation
// pass as a literal character (used for raw HTML blocks).

// shared.Macromark_literal_backslash keeps an escaped backslash from being consumed by
// the argument unescaper.

// Macromark_render_html renders sanitized raw HTML. The allowlist comes from
// the same NamuMark sanitizer the translator uses, so promoted and translated
// documents share one security boundary.
func Macromark_render_html(class *macromark, _ string, macro_data string, m_string string) {
	body := tool.HTML_unescape(Macromark_unescape_argument(macro_data))
	sanitized := shared.Namumark_sanitize_html(body, shared.Namumark_html_allowed_tags(class.db))
	// Newlines inside raw HTML stay literal like the NamuMark output; the final
	// presentation pass would otherwise turn them into <br>.
	sanitized = strings.ReplaceAll(sanitized, "\n", shared.Macromark_literal_newline)
	temp_name := class.Func_temp_save(sanitized, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_file renders a NamuMark file or external image reference.
func Macromark_render_file(class *macromark, macro_name string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments(macro_name, macro_data)
	if !arguments.valid || len(arguments.positional) == 0 {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	file_html := shared.Namumark_file_html(shared.Namumark_file_render_options{
		Db:       class.db,
		Doc_name: class.data["doc_name"],
		Target:   arguments.positional[0],
		Label:    arguments.attributes["label"],
		VideoSet: class.Get_render_setting("main_css_video_set"),
		Darkmode: class.Get_render_setting("main_css_darkmode"),
	})
	temp_name := class.Func_temp_save(file_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_file_media renders the NamuMark [video]/[audio] macros after
// validating the file extension.
func Macromark_render_file_media(class *macromark, macro_name string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments(macro_name, macro_data)
	if !arguments.valid || len(arguments.positional) == 0 {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	file_name := strings.TrimSpace(tool.HTML_unescape(arguments.positional[0]))
	lower_file_name := strings.ToLower(file_name)
	for _, prefix := range []string{"file:", "파일:"} {
		if strings.HasPrefix(lower_file_name, prefix) {
			file_name = file_name[len(prefix):]
			break
		}
	}
	extension := ""
	if dot_index := strings.LastIndex(file_name, "."); dot_index >= 0 && dot_index < len(file_name)-1 {
		extension = strings.ToLower(file_name[dot_index+1:])
	}
	if (macro_name == "audio" && !tool.Is_audio_extension(extension)) || (macro_name == "video" && !tool.Is_video_extension(extension)) {
		// Invalid media type keeps the original macro text, like the translator.
		temp_name := class.Func_temp_save(m_string, m_string)
		class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
		return
	}

	file_html := shared.Namumark_file_html(shared.Namumark_file_render_options{
		Db:       class.db,
		Doc_name: class.data["doc_name"],
		Target:   "file:" + file_name,
		Label:    arguments.attributes["label"],
		VideoSet: class.Get_render_setting("main_css_video_set"),
		Darkmode: class.Get_render_setting("main_css_darkmode"),
	})
	temp_name := class.Func_temp_save(file_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_folding renders the NamuMark [folding(body,title=..)] block.
// The body is already rendered by the translator, so it is inserted verbatim.
func Macromark_render_folding(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("folding", macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	body := class.Func_temp_restore(Macromark_join_positional(arguments), false)
	title := arguments.attributes["title"]
	if title == "" {
		title = "test"
	}
	title_html := class.Func_temp_restore(title, false)
	if strings.Contains(title_html, "<") {
		// Already-rendered nested markup (for example [color(...)]) is HTML.
		title = title_html
	} else {
		title = shared.Namumark_escape_value(title)
	}
	folding_html := `<details><summary>` + title + `</summary><div class="opennamu_folding">` + body + `</div></details>`
	temp_name := class.Func_temp_save(folding_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_div renders the NamuMark [div(body,style=..)] wrapper used by
// the #!wiki middle block. The style value is re-validated here so a direct
// MacroMark call cannot bypass the NamuMark style filter.
func Macromark_render_div(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("div", macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	body := class.Func_temp_restore(Macromark_join_positional(arguments), false)
	style := shared.Namumark_middle_style(arguments.attributes["style"])
	// class= and tag= mirror the NamuMark #!wiki options; only container tags are
	// accepted so a document cannot replace the element with arbitrary markup.
	tag := "div"
	if value := strings.TrimSpace(arguments.attributes["tag"]); value != "" {
		if shared.Namumark_wiki_tag_allowed(value) {
			tag = strings.ToLower(value)
		}
	}
	class_attribute := ""
	if value := strings.TrimSpace(arguments.attributes["class"]); value != "" {
		class_attribute = ` class="` + shared.Namumark_html_escape(value) + `"`
	}
	div_html := "<" + tag + class_attribute + ` style="` + shared.Namumark_html_escape(style) + `">` + body + "</" + tag + ">"
	temp_name := class.Func_temp_save(div_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_conditional renders [if(식, 참, 거짓)] using the expression
// language the NamuMark grammar help documents for {{{#!if}}}.
func Macromark_render_conditional(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("if", macro_data)
	if !arguments.valid || len(arguments.positional) == 0 {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	// The source arrives HTML-escaped, so comparison operators must be decoded
	// before the expression parser sees them.
	expression := tool.HTML_unescape(Macromark_unescape_argument(arguments.positional[0]))
	value, ok := shared.Namumark_eval_expression(strings.TrimSpace(expression), map[string]any{}, class.parameter)
	if !ok {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}
	body_index := 1
	if !shared.Namumark_truthy(value) {
		body_index = 2
	}
	if body_index >= len(arguments.positional) {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}
	body := class.Func_temp_restore(Macromark_unescape_argument(arguments.positional[body_index]), false)
	temp_name := class.Func_temp_save(body, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// macromark_is_dark_mode reports whether the theme should take the dark branch.
func (class *macromark) macromark_is_dark_mode() bool {
	darkmode := class.Get_render_setting("main_css_darkmode")
	return darkmode == "1"
}

// Macromark_render_include renders [include(문서, key=value)] by asking the
// renderer for the target document, so ACL checks and recursion limits live in
// one place.
func Macromark_render_include(class *macromark, _ string, macro_data string, m_string string) {
	// Include macros cannot be nested ("틀 속의 틀"), so an included fragment
	// drops its own include calls like the NamuMark renderer does.
	if class.data["render_type"] == "include" || class.data["include"] == "1" {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}

	arguments := class.Macromark_parse_arguments("include", macro_data)
	if !arguments.valid || Macromark_include_resolver == nil {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	target := ""
	parameters := map[string]any{}
	for _, part := range arguments.positional {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key_value := strings.SplitN(part, "=", 2)
		if len(key_value) == 1 {
			if target == "" {
				target = part
			}
			continue
		}
		parameters[strings.TrimSpace(key_value[0])] = strings.TrimSpace(key_value[1])
	}
	if target == "" {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}
	html, ok := Macromark_include_resolver(class.db, class.data["doc_name"], class.include_requester, target, parameters, class.include_depth, class.include_counts)
	if !ok {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	temp_name := class.Func_temp_save(html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_theme_block renders [dark(본문)] or [white(본문)] only for the
// matching theme, mirroring the {{{#!dark}}} and {{{#!white}}} blocks.
func Macromark_render_theme_block(class *macromark, macro_name string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments(macro_name, macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	want_dark := macro_name == "dark"
	if class.macromark_is_dark_mode() != want_dark {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}
	body := class.Func_temp_restore(Macromark_join_positional(arguments), false)
	temp_name := class.Func_temp_save(body, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_fnblock marks where the accumulated footnote block belongs.
func Macromark_render_fnblock(class *macromark, _ string, _ string, m_string string) {
	marker := fmt.Sprintf("OpenNamuFootnoteBlockMarker%06d", len(class.footnote_markers))
	class.footnote_markers = append(class.footnote_markers, marker)
	temp_name := class.Func_temp_save(marker, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_paragraph renders paragraph bodies as plain text flow like the NamuMark renderer.
func Macromark_render_paragraph(class *macromark, _ string, macro_data string, m_string string) {
	macro_data = Macromark_unescape_argument(macro_data)
	temp_name := class.Func_temp_save(macro_data, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_table wraps rendered rows in the NamuMark table_safe structure.
func Macromark_render_table(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("table", macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	body := class.Func_temp_restore(Macromark_join_positional(arguments), false)
	// Style values come from user documents, so they go through the same style
	// filter as #!wiki: no url()/position/javascript and no CSS image functions.
	table_style := shared.Namumark_middle_style(arguments.attributes["style"])
	wrapper_style := shared.Namumark_middle_style(arguments.attributes["wrapper_style"])
	table_html := `<div class="table_safe" style="` + shared.Namumark_html_escape(wrapper_style) + `"><table class="` + shared.Namumark_html_escape(arguments.attributes["class"]) + `" style="` + shared.Namumark_html_escape(table_style) + `">`
	if caption, ok := arguments.attributes["caption"]; ok && caption != "" {
		table_html += `<caption>` + caption + `</caption>`
	}
	table_html += body + `</table></div>`
	temp_name := class.Func_temp_save(table_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_table_row renders a NamuMark-style table row.
func Macromark_render_table_row(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("tr", macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}
	body := class.Func_temp_restore(Macromark_join_positional(arguments), false)
	row_style := shared.Namumark_middle_style(arguments.attributes["style"])
	temp_name := class.Func_temp_save(`<tr style="`+shared.Namumark_html_escape(row_style)+`">`+body+`</tr>`, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

func Macromark_render_table_cell(class *macromark, macro_name string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments(macro_name, macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	body := class.Func_temp_restore(Macromark_join_positional(arguments), false)
	colspan := arguments.attributes["colspan"]
	if colspan == "" {
		colspan = "1"
	}
	rowspan := arguments.attributes["rowspan"]
	cell_style := shared.Namumark_middle_style(arguments.attributes["style"])
	if cell_style == "" {
		align := "left"
		switch arguments.attributes["align"] {
		case "left", "center", "right":
			align = arguments.attributes["align"]
		}
		cell_style = "text-align: " + align + ";"
	}
	// Markdown header rows use the same cell renderer with a th tag.
	cell_tag := "td"
	if strings.EqualFold(macro_name, "th") {
		cell_tag = "th"
	}
	temp_name := class.Func_temp_save(`<`+cell_tag+` colspan="`+shared.Namumark_html_escape(colspan)+`" rowspan="`+shared.Namumark_html_escape(rowspan)+`" style="`+shared.Namumark_html_escape(cell_style)+`">`+body+`</`+cell_tag+`>`, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

var anchor_html = func(class *macromark, macro_name string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments(macro_name, macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, macro_data, 1)
		return
	}

	target := ""
	label := ""
	title := arguments.attributes["title"]
	if len(arguments.attributes) > 0 {
		target = arguments.attributes["target"]
		if target == "" {
			target = arguments.attributes["href"]
		}
		if len(arguments.positional) > 0 {
			label = arguments.positional[0]
		}
	} else if len(arguments.positional) >= 2 {
		target = arguments.positional[0]
		label = strings.Join(arguments.positional[1:], ",")
	}
	if target == "" {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}

	target = tool.HTML_unescape(target)
	if !strings.HasPrefix(target, "#") {
		target = "#" + target
	}
	Macromark_render_direct_link_with_title(class, target, label, title, m_string)
}

var internal_html = func(class *macromark, macro_name string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments(macro_name, macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, macro_data, 1)
		return
	}

	target := ""
	label := ""
	title := arguments.attributes["title"]
	if len(arguments.attributes) > 0 {
		target = arguments.attributes["target"]
		if target == "" {
			target = arguments.attributes["href"]
		}
		if len(arguments.positional) > 0 {
			label = arguments.positional[0]
		}
	} else if len(arguments.positional) >= 2 {
		target = arguments.positional[0]
		label = strings.Join(arguments.positional[1:], ",")
	}
	if target == "" {
		class.render_data = strings.Replace(class.render_data, m_string, "", 1)
		return
	}

	target = Macromark_safe_url(tool.HTML_unescape(target))
	Macromark_render_direct_link_with_title(class, target, label, title, m_string)
}

// Macromark_link_label_html sanitizes translator-generated label markup and
// escapes plain user labels.
func Macromark_link_label_html(label string) string {
	if strings.HasPrefix(label, shared.Macromark_rendered_label_start) && strings.HasSuffix(label, shared.Macromark_rendered_label_end) {
		inner := strings.TrimSuffix(strings.TrimPrefix(label, shared.Macromark_rendered_label_start), shared.Macromark_rendered_label_end)
		return shared.Namumark_sanitize_html(inner, shared.Namumark_html_allowed_tags(nil))
	}
	return shared.Namumark_escape_value(label)
}

func Macromark_render_a(class *macromark, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("a", macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	target := arguments.attributes["target"]
	label := arguments.attributes["label"]
	hash := arguments.attributes["hash"]
	has_label := label != ""
	// Legacy form keeps the target in the first positional argument and the
	// label after it; the named form keeps the label in the first positional.
	label_index := 0
	if target == "" && len(arguments.positional) > 0 {
		target = arguments.positional[0]
		label_index = 1
	}
	if !has_label && len(arguments.positional) > label_index {
		label = strings.Join(arguments.positional[label_index:], ",")
		has_label = true
		label_index = len(arguments.positional)
	}
	if hash == "" && len(arguments.positional) > label_index {
		hash = strings.Join(arguments.positional[label_index:], ",")
	}

	target = strings.ReplaceAll(tool.HTML_unescape(target), shared.Macromark_literal_backslash, "\\")
	label = strings.ReplaceAll(label, shared.Macromark_literal_backslash, "\\")
	hash = strings.ReplaceAll(hash, shared.Macromark_literal_backslash, "\\")
	if target == "" {
		class.render_data = strings.Replace(class.render_data, m_string, shared.Namumark_html_escape(label), 1)
		return
	}
	if !has_label {
		label = target
	}

	// Anchor-only links keep the NamuMark shape and skip document resolution.
	forced_document := strings.HasPrefix(target, "\x06")
	if forced_document {
		target = strings.TrimPrefix(target, "\x06")
	}
	if strings.HasPrefix(target, "#") && !forced_document {
		href := "#" + shared.Namumark_url_parser(strings.TrimPrefix(target, "#"))
		link_html := `<a class=" " title="` + shared.Namumark_html_escape(target) + `" href="` + shared.Namumark_html_escape(href) + `">` + shared.Namumark_escape_value(label) + `</a>`
		temp_name := class.Func_temp_save(link_html, m_string)
		class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
		return
	}

	normalized_target := shared.Namumark_normalize_target(class.data["doc_name"], target)
	exists := false
	if class.db != nil {
		actual, found := shared.Find_namumark_document_db(class.db, normalized_target)
		exists = found
		if found {
			normalized_target = actual
		}
	} else {
		exists = true
	}

	exist_class := ""
	if !exists {
		exist_class = "opennamu_not_exist_link"
	}
	same_class := ""
	if normalized_target == class.data["doc_name"] {
		same_class = "opennamu_same_link"
	}

	link_title := normalized_target + hash
	if title_attribute := arguments.attributes["title"]; title_attribute != "" {
		link_title = tool.HTML_unescape(title_attribute)
	}
	link_html := `<a class="` + exist_class + " " + same_class + `" title="` + shared.Namumark_html_escape(link_title) + `" href="/w/` + shared.Namumark_html_escape(shared.Namumark_url_parser(normalized_target)+hash) + `">` + Macromark_link_label_html(label) + `</a>`
	temp_name := class.Func_temp_save(link_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

func Macromark_render_ex(class *macromark, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("ex", macro_data)
	if !arguments.valid {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	target := arguments.attributes["target"]
	if target == "" {
		target = arguments.attributes["href"]
	}
	label := arguments.attributes["label"]
	hash := arguments.attributes["hash"]
	has_label := label != ""
	label_index := 0
	if target == "" && len(arguments.positional) > 0 {
		target = arguments.positional[0]
		label_index = 1
	}
	if !has_label && len(arguments.positional) > label_index {
		label = strings.Join(arguments.positional[label_index:], ",")
		has_label = true
	}

	target = tool.HTML_unescape(target)
	if !has_label {
		label = target
	}
	parsed_url, parse_err := url.Parse(target)
	if parse_err == nil && strings.EqualFold(parsed_url.Scheme, "mailto") {
		class.render_data = strings.Replace(class.render_data, m_string, shared.Namumark_escape_value(label), 1)
		return
	}

	safe_url := Macromark_safe_external_url(target)
	if safe_url == "" {
		class.render_data = strings.Replace(class.render_data, m_string, shared.Namumark_escape_value(label), 1)
		return
	}

	link_target := safe_url + hash
	link_title := link_target
	if title_attribute := arguments.attributes["title"]; title_attribute != "" {
		link_title = tool.HTML_unescape(title_attribute)
	}
	icon, link_class, matched := shared.Namumark_outer_link_data(class.db, safe_url, label)
	if !matched {
		link_class = "opennamu_link_out"
	}
	link_html := `<a class="` + link_class + `" target="_blank" title="` + shared.Namumark_html_escape(link_title) + `" href="` + shared.Namumark_html_escape(link_target) + `">` + icon + Macromark_link_label_html(label) + `</a>`
	temp_name := class.Func_temp_save(link_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Macromark_render_inter renders an interwiki link from html_filter settings.
func Macromark_render_inter(class *macromark, _ string, macro_data string, m_string string) {
	arguments := class.Macromark_parse_arguments("inter", macro_data)
	if !arguments.valid || len(arguments.positional) == 0 {
		class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
		return
	}

	target := tool.HTML_unescape(strings.TrimSpace(arguments.positional[0]))
	parts := strings.SplitN(target, ":", 3)
	if len(parts) != 3 {
		class.render_data = strings.Replace(class.render_data, m_string, shared.Namumark_html_escape(target), 1)
		return
	}

	name := parts[1]
	page, anchor := shared.Namumark_split_anchor(parts[2])
	link, ok := shared.Namumark_interwiki_link(class.db, name, page, anchor)
	if !ok {
		class.render_data = strings.Replace(class.render_data, m_string, shared.Namumark_html_escape(target), 1)
		return
	}

	label := arguments.attributes["label"]
	if label == "" && len(arguments.positional) > 1 {
		label = strings.Join(arguments.positional[1:], ",")
	}
	if label == "" {
		label = page
	}
	plus := ""
	icon := ""
	tool.QueryRow_DB(class.db, "select plus, plus_t from html_filter where kind = 'inter_wiki' and html = ?", []any{&plus, &icon}, name)
	if icon == "" {
		icon = name + ":"
	}
	icon_data := shared.Namumark_escape_value(icon)
	if strings.ContainsAny(icon, "<>") {
		icon_data = icon
	}
	link_html := `<a class="opennamu_link_inter" title="` + shared.Namumark_html_escape(name+":"+page) + `" href="` + shared.Namumark_html_escape(link) + `">` + icon_data + Macromark_link_label_html(label) + `</a>`
	temp_name := class.Func_temp_save(link_html, m_string)
	class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
}

// Find_namumark_document_in_db resolves a stored title and reports existence.
var macro_transform_map = map[string]macro_data{
	"namumark": {},
	"markdown": {
		function: map[string]macro_transform_func{
			"h1": heading_markdown,
			"h2": heading_markdown,
			"h3": heading_markdown,
			"h4": heading_markdown,
			"h5": heading_markdown,
			"h6": heading_markdown,
		},
	},
	"html": {
		function: map[string]macro_transform_func{
			"nowiki": func(class *macromark, macro_name string, macro_data string, m_string string) {
				raw_data := class.Func_temp_restore(macro_data, true)
				temp_name := class.Func_temp_save(Macromark_unescape_argument(raw_data), m_string)
				class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
			},
			"h1": heading_html,
			"h2": heading_html,
			"h3": heading_html,
			"h4": heading_html,
			"h5": heading_html,
			"h6": heading_html,
			"ol": func(class *macromark, macro_name string, macro_data string, m_string string) {
				arguments := class.Macromark_parse_arguments("ol", macro_data)
				start := 1
				if parsed_start, err := strconv.Atoi(arguments.attributes["start"]); err == nil && parsed_start >= 0 {
					start = parsed_start
				}
				prenumbered := arguments.attributes["prenumbered"] == "true"
				body := class.Func_temp_restore(Macromark_join_positional(arguments), false)
				body = Macromark_prefix_ordered_body(body, start, prenumbered)
				list_html := Macromark_render_unordered_list_html(body)
				if !class.translated_source {
					list_html = Macromark_render_unordered_list_html("<back_br>"+body) + "<back_br>"
				}
				temp_name := class.Func_temp_save(list_html, m_string)
				class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
			},
			"q":          Macromark_render_quote,
			"blockquote": Macromark_render_quote,
			"p":          Macromark_render_paragraph,
			"dl":         block_html,
			"dt":         block_html,
			"dd":         block_html,
			"table":      Macromark_render_table,
			"tr":         Macromark_render_table_row,
			"th":         Macromark_render_table_cell,
			"td":         Macromark_render_table_cell,
			"hr": func(class *macromark, macro_name string, macro_data string, m_string string) {
				temp_name := class.Func_temp_save(Macromark_render_horizontal_rule_html()+"<back_br>", m_string)
				class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
			},
			"br": func(class *macromark, macro_name string, macro_data string, m_string string) {
				temp_name := class.Func_temp_save("<br>", m_string)
				class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
			},
			"code": func(class *macromark, macro_name string, macro_data string, m_string string) {
				macro_data = class.Func_temp_restore(macro_data, true)
				arguments := class.Macromark_parse_arguments("code", macro_data)
				if !arguments.valid || len(arguments.positional) == 0 {
					class.render_data = strings.Replace(class.render_data, m_string, Macromark_unescape_argument(macro_data), 1)
					return
				}
				code_data := shared.Namumark_html_escape(tool.HTML_unescape(Macromark_join_positional(arguments)))
				language := tool.HTML_unescape(arguments.attributes["lang"])
				if arguments.attributes["block"] == "true" {
					if language == "" {
						language = "python"
					}
					if language == "asm" || language == "assembly" {
						language = "x86arm"
					}
					if !shared.Namumark_language_regex.MatchString(language) {
						language = "text"
					}
					syntax_id := "opennamu_syntax_" + strconv.Itoa(class.syntax_count)
					class.syntax_count++
					copy_text := "copy"
					if class.db != nil {
						copy_text = tool.Get_language(class.db, "copy", true)
					}
					code_data = strings.ReplaceAll(code_data, "\n", "&#10;")
					syntax_html := `<button class="__ON_BUTTON__ opennamu_syntax_copy" type="button" data-syntax-id="` + shared.Namumark_html_escape(syntax_id) + `">` + shared.Namumark_html_escape(copy_text) + `</button><pre id="syntax"><code class="` + shared.Namumark_html_escape(language) + `" id="` + syntax_id + `">` + code_data + `</code></pre>`
					temp_name := class.Func_temp_save(syntax_html, m_string)
					class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
					return
				}
				code_data = strings.ReplaceAll(code_data, "\n", "&#10;")
				temp_name := class.Func_temp_save("<code>"+code_data+"</code>", m_string)
				class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
			},
			"img":             markdown_image_html,
			"an":              anchor_html,
			"in":              internal_html,
			"inter":           Macromark_render_inter,
			"ref":             Macromark_render_ref,
			"anchor":          Macromark_render_anchor,
			"joke":            Macromark_render_joke,
			"ruby":            Macromark_render_ruby,
			"color":           Macromark_render_color,
			"bgcolor":         Macromark_render_color,
			"size":            Macromark_render_size,
			"html":            Macromark_render_html,
			"fnblock":         Macromark_render_fnblock,
			"div":             Macromark_render_div,
			"include":         Macromark_render_include,
			"vote":            Macromark_render_vote,
			"if":              Macromark_render_conditional,
			"dark":            Macromark_render_theme_block,
			"white":           Macromark_render_theme_block,
			"folding":         Macromark_render_folding,
			"file":            Macromark_render_file,
			"video":           Macromark_render_file_media,
			"audio":           Macromark_render_file_media,
			"clearfix":        Macromark_render_clearfix,
			"date":            Macromark_render_now,
			"datetime":        Macromark_render_now,
			"pagecount":       Macromark_render_pagecount,
			"toc":             Macromark_render_toc,
			"목차":              Macromark_render_toc,
			"tableofcontents": Macromark_render_toc,
			"age":             Macromark_render_date_macro,
			"dday":            Macromark_render_date_macro,
			"dmonth":          Macromark_render_date_macro,
			"dyear":           Macromark_render_date_macro,
			"timeif":          Macromark_render_timeif,
			"username":        Macromark_render_username,
			"lastedit":        Macromark_render_lastedit,
			"category_count":  Macromark_render_category_count,
			"checkbox":        Macromark_render_checkbox,
			"math":            Macromark_render_math,
			"ul": func(class *macromark, macro_name string, macro_data string, m_string string) {
				arguments := class.Macromark_parse_arguments("ul", macro_data)
				body := class.Func_temp_restore(Macromark_join_positional(arguments), false)
				list_html := Macromark_render_unordered_list_html(body)
				if !class.translated_source {
					list_html = Macromark_render_unordered_list_html("<back_br>"+body) + "<back_br>"
				}
				temp_name := class.Func_temp_save(list_html, m_string)
				class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
			},
			"li": func(class *macromark, macro_name string, macro_data string, m_string string) {
				macro_data = Macromark_unescape_argument(macro_data)
				temp_name := class.Func_temp_save(Macromark_render_list_item_html(macro_data, "", "")+"<back_br>", m_string)
				class.render_data = strings.Replace(class.render_data, m_string, temp_name, 1)
			},
			"a": func(class *macromark, macro_name string, macro_data string, m_string string) {
				Macromark_render_a(class, macro_data, m_string)
			},
			"ex": func(class *macromark, macro_name string, macro_data string, m_string string) {
				Macromark_render_ex(class, macro_data, m_string)
			},
			"b":                       Macromark_render_simple,
			"i":                       simple_html,
			"u":                       simple_html,
			"s":                       Macromark_render_simple,
			"mark":                    simple_html,
			"sup":                     simple_html,
			"sub":                     simple_html,
			"toc_placeholder_removed": nil,
		},
	},
}

// Close_open_folding closes a pending NamuMark heading folding block. The
// translator renders fragments individually, so it flushes the close itself.
func (class *macromark) Close_open_folding() string {
	if !class.open_folding {
		return ""
	}
	class.open_folding = false
	return "</div></details>"
}

func (class *macromark) Render_last() {
	string_data := Macromark_unescape_argument(class.render_data)

	string_data = class.Func_temp_restore(string_data, false)

	// NamuMark keeps leading and trailing blank lines as <br>, so translated
	// source must not be trimmed.
	if !class.translated_source {
		trim_tail := regexp.MustCompile(`(\n| )+$`)
		string_data = trim_tail.ReplaceAllString(string_data, "")
		trim_head := regexp.MustCompile(`^(\n| )+`)
		string_data = trim_head.ReplaceAllString(string_data, "")
	}

	r := regexp.MustCompile(`\n?<front_br>`)
	r = regexp.MustCompile(`\n?<front_br>`)
	string_data = r.ReplaceAllString(string_data, "")

	r = regexp.MustCompile(`<back_br>\n?`)
	string_data = r.ReplaceAllString(string_data, "")

	// The NamuMark renderer keeps plain text directly adjacent to list, rule
	// and quote blocks, so drop the presentation breaks before them.
	string_data = strings.ReplaceAll(string_data, "\n<hr>", "<hr>")
	string_data = strings.ReplaceAll(string_data, "\n<hr class=\"mini_hr\">", `<hr class="mini_hr">`)
	list_break := regexp.MustCompile(`([^>\n])\n<ul>`)
	string_data = list_break.ReplaceAllString(string_data, "${1}<ul>")

	toc_data := ""
	for _, toc_item := range class.toc_items {
		toc_data += "<br>"

		count_comma := strings.Count(toc_item.number, ".")
		toc_space := strings.Repeat(`<span style="margin-left: 10px;"></span>`, count_comma)

		toc_data += toc_space + `<span class="opennamu_TOC_list"><a href="#s-` + shared.Namumark_html_escape(toc_item.number) + `">` + toc_item.number + `. </a>` + toc_item.text + `</span>`
	}

	if toc_data != "" {
		toc_title := "toc"
		if class.db != nil {
			toc_title = tool.Get_language(class.db, "toc", true)
		}
		toc_data = `<details open class="opennamu_TOC" id="toc"><summary class="opennamu_TOC_title">` + shared.Namumark_html_escape(toc_title) + `</summary>` + toc_data + `</details>`
	}

	if class.Get_render_setting("main_css_toc_set") == "off" {
		toc_data = ""
	}

	toc_explicit := strings.Contains(string_data, "<toc_data>")
	r = regexp.MustCompile(`<toc_data>`)
	string_data = r.ReplaceAllString(string_data, toc_data)

	heading_marker := `<details class="opennamu_heading_folding"`
	if toc_data != "" && !toc_explicit && class.Is_view() && class.Get_render_setting("main_css_toc_set") != "half_off" {
		if heading_index := strings.Index(string_data, heading_marker); heading_index >= 0 {
			toc_insert := toc_data + "\n"
			if heading_index == 0 {
				toc_insert = "<br>" + toc_insert
			} else if string_data[heading_index-1] != '\n' {
				toc_insert = "\n" + toc_insert
			}
			string_data = string_data[:heading_index] + toc_insert + string_data[heading_index:]
		}
	}

	string_data = Macromark_flatten_document_lists(string_data)

	string_data = strings.ReplaceAll(string_data, "<br></div></details>", "</div></details>")

	if class.open_folding {
		// The heading body must not leave a break before its close, matching the
		// translated source that trims trailing newlines.
		string_data = strings.TrimRight(string_data, "\n")
		for strings.HasSuffix(string_data, "<br>") {
			string_data = strings.TrimSuffix(string_data, "<br>")
		}
		string_data += "</div></details>"
		class.open_folding = false
	}

	late_blocks := ""
	for {
		late_start := strings.Index(string_data, shared.Macromark_late_block_start)
		if late_start < 0 {
			break
		}
		late_end := strings.Index(string_data[late_start:], shared.Macromark_late_block_end)
		if late_end < 0 {
			break
		}
		late_end += late_start
		late_blocks += string_data[late_start+len(shared.Macromark_late_block_start) : late_end]
		string_data = string_data[:late_start] + string_data[late_end+len(shared.Macromark_late_block_end):]
	}
	if late_blocks != "" {
		had_newline := strings.HasSuffix(string_data, "\n")
		string_data = strings.TrimRight(string_data, "\n")
		for strings.HasSuffix(string_data, "<br>") {
			string_data = strings.TrimSuffix(string_data, "<br>")
		}
		if had_newline && string_data != "" && !strings.HasSuffix(string_data, ">") {
			string_data += "<br>"
		}
	}
	string_data += late_blocks

	if len(class.footnote_markers) > 0 {
		// Markers are created in render order, which is not document order, so
		// pair them with footnote blocks by their position in the document.
		type positioned_marker struct {
			marker   string
			position int
		}
		positioned := []positioned_marker{}
		for _, marker := range class.footnote_markers {
			position := strings.Index(string_data, marker)
			if position < 0 {
				position = 1 << 30
			}
			positioned = append(positioned, positioned_marker{marker: marker, position: position})
		}
		sort.SliceStable(positioned, func(left, right int) bool {
			return positioned[left].position < positioned[right].position
		})
		for index, item := range positioned {
			string_data = strings.ReplaceAll(string_data, item.marker, Macromark_flatten_document_lists(class.Render_footnote_block(index)))
		}
		if rest_block := class.Render_footnote_block(len(class.footnote_markers)); rest_block != "" {
			string_data += Macromark_flatten_document_lists(rest_block)
		}
	} else if footnotes := class.Render_footnotes(); footnotes != "" {
		string_data += Macromark_flatten_document_lists(footnotes)
	}

	// MacroMark processes macros right-to-left, so renumber syntax ids in
	// document order like the NamuMark renderer does.
	syntax_id_regex := regexp.MustCompile(`opennamu_syntax_[0-9]+`)
	syntax_id_order := map[string]string{}
	string_data = syntax_id_regex.ReplaceAllStringFunc(string_data, func(syntax_id string) string {
		if _, ok := syntax_id_order[syntax_id]; !ok {
			syntax_id_order[syntax_id] = "opennamu_syntax_" + strconv.Itoa(len(syntax_id_order))
		}
		return syntax_id_order[syntax_id]
	})

	if class.translated_source {
		// Code blocks keep their literal newlines; the presentation breaks are
		// applied first so they are not converted to <br>.
		string_data = strings.ReplaceAll(string_data, "\n", "<br>")
		string_data = strings.ReplaceAll(string_data, `<div class="opennamu_folding"><br></div>`, `<div class="opennamu_folding"></div>`)
		string_data = strings.ReplaceAll(string_data, "&#10;", "\n")
		string_data = strings.ReplaceAll(string_data, shared.Macromark_literal_newline, "\n")
		string_data = strings.ReplaceAll(string_data, shared.Macromark_literal_backslash, "\\")
		string_data = strings.ReplaceAll(string_data, "&lt;opennamu_literal_backslash_1c7d&gt;", "\\")
		string_data = strings.ReplaceAll(string_data, "\x07", "[")
		string_data = strings.ReplaceAll(string_data, "\ue001", "(")
		string_data = strings.ReplaceAll(string_data, "\ue002", ")")
		string_data = strings.ReplaceAll(string_data, "\ue003", ",")
	} else {
		string_data = strings.Replace(string_data, "\n", "<br>", -1)
		string_data = strings.ReplaceAll(string_data, shared.Macromark_literal_newline, "\n")
		// Both paths must restore the literal backslash sentinel: a heading id
		// and title are built before this point.
		string_data = strings.ReplaceAll(string_data, shared.Macromark_literal_backslash, "\\")
		string_data = strings.ReplaceAll(string_data, "&lt;opennamu_literal_backslash_1c7d&gt;", "\\")
	}

	class.render_data = string_data
}

// Render_result는 렌더러 출력이다.
type Render_result struct {
	Data       string
	Js_data    string
	Backlink   [][]string
	Link_count int
}

func (class macromark) Main() Render_result {
	class.Render_text()
	class.Render_last()

	return Render_result{
		Data:       class.render_data,
		Js_data:    class.render_data_js,
		Backlink:   class.backlink,
		Link_count: class.link_count,
	}
}

// Macromark_macro_aliases maps the short spellings MacroMark documents use to
// the historical handler names. Both spellings stay available.
var Macromark_macro_aliases = map[string]string{
	"iw":   "inter",
	"fold": "folding",
}

func init() {
	html_functions := macro_transform_map["html"].function
	for _, media_name := range Macromark_media_macro_names {
		html_functions[media_name] = Macromark_render_media_macro
	}
	for alias, target := range Macromark_macro_aliases {
		html_functions[alias] = html_functions[target]
	}
}
