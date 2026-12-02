package shared

import (
	"database/sql"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"opennamu/route/tool"
)

// Auto_link links plain text to documents that already exist. It is opt-in: the
// site setting "auto_link" must be on, and the requester must be allowed to view
// the target document.

const (
	auto_link_default_text_limit = 100000
	auto_link_default_max_count  = 10
	auto_link_default_min_length = 2
	auto_link_default_skip_over  = 500000
	auto_link_title_limit        = 200000
	auto_link_cache_ttl          = 60 * time.Second
)

// Auto_link_exclude_prefix keeps namespace documents out of the candidate set.
var Auto_link_exclude_prefix = []string{
	"file:", "파일:",
	"category:", "분류:",
	"user:", "사용자:",
	"template:", "틀:",
}

// Auto_link_setting is the resolved configuration of one render.
type Auto_link_setting struct {
	Enabled   bool
	TextLimit int
	MaxCount  int
	MinLength int
	SkipOver  int
}

// Auto_link_setting_get reads the auto link settings with one query.
func Auto_link_setting_get(db *sql.DB) Auto_link_setting {
	setting := Auto_link_setting{
		TextLimit: auto_link_default_text_limit,
		MaxCount:  auto_link_default_max_count,
		MinLength: auto_link_default_min_length,
		SkipOver:  auto_link_default_skip_over,
	}

	values := tool.Get_other_first_rows(db, []string{
		"auto_link",
		"auto_link_text_limit",
		"auto_link_max_count",
		"auto_link_min_length",
		"auto_link_skip_over",
	})

	setting.Enabled = strings.TrimSpace(values["auto_link"]) != ""
	setting.TextLimit = auto_link_setting_number(values["auto_link_text_limit"], setting.TextLimit, 10000, 500000)
	setting.MaxCount = auto_link_setting_number(values["auto_link_max_count"], setting.MaxCount, 1, 50)
	setting.MinLength = auto_link_setting_number(values["auto_link_min_length"], setting.MinLength, 1, 10)
	setting.SkipOver = auto_link_setting_number(values["auto_link_skip_over"], setting.SkipOver, 0, 5000000)

	return setting
}

func auto_link_setting_number(value string, default_value int, min_value int, max_value int) int {
	number, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || number < min_value || number > max_value {
		return default_value
	}

	return number
}

// ---- matcher cache ----

type auto_link_matcher struct {
	patterns []string
	nodes    []auto_link_node
}

type auto_link_node struct {
	next map[rune]int32
	fail int32
	out  []int32
}

var auto_link_cache_mutex sync.RWMutex
var auto_link_cache_matcher *auto_link_matcher
var auto_link_cache_key string
var auto_link_cache_time time.Time

// Auto_link_cache_reset drops the cached matcher (tests and setting changes).
func Auto_link_cache_reset() {
	auto_link_cache_mutex.Lock()
	defer auto_link_cache_mutex.Unlock()

	auto_link_cache_matcher = nil
	auto_link_cache_key = ""
	auto_link_cache_time = time.Time{}
}

func auto_link_matcher_get(db *sql.DB, setting Auto_link_setting) *auto_link_matcher {
	key := tool.DB_identity() + "|" + strconv.Itoa(setting.MinLength)

	auto_link_cache_mutex.RLock()
	matcher := auto_link_cache_matcher
	valid := matcher != nil && auto_link_cache_key == key && time.Since(auto_link_cache_time) < auto_link_cache_ttl
	auto_link_cache_mutex.RUnlock()
	if valid {
		return matcher
	}

	built := auto_link_matcher_build(db, setting)

	auto_link_cache_mutex.Lock()
	auto_link_cache_matcher = built
	auto_link_cache_key = key
	auto_link_cache_time = time.Now()
	auto_link_cache_mutex.Unlock()

	return built
}

// auto_link_matcher_build reads the candidate titles and builds the automaton.
func auto_link_matcher_build(db *sql.DB, setting Auto_link_setting) *auto_link_matcher {
	rows := tool.Query_DB(db, "select title from data order by title limit ?", auto_link_title_limit)
	defer rows.Close()

	titles := make([]string, 0, 1024)
	for rows.Next() {
		title := ""
		if rows.Scan(&title) != nil {
			continue
		}
		if !Auto_link_title_candidate(title, setting.MinLength) {
			continue
		}
		titles = append(titles, title)
	}

	matcher := &auto_link_matcher{patterns: titles, nodes: []auto_link_node{{next: map[rune]int32{}}}}
	for index, title := range titles {
		state := int32(0)
		for _, letter := range auto_link_fold([]rune(title)) {
			next, exists := matcher.nodes[state].next[letter]
			if !exists {
				matcher.nodes = append(matcher.nodes, auto_link_node{next: map[rune]int32{}})
				next = int32(len(matcher.nodes) - 1)
				matcher.nodes[state].next[letter] = next
			}
			state = next
		}
		matcher.nodes[state].out = append(matcher.nodes[state].out, int32(index))
	}

	queue := make([]int32, 0, len(matcher.nodes))
	for _, child := range matcher.nodes[0].next {
		queue = append(queue, child)
	}
	for len(queue) > 0 {
		state := queue[0]
		queue = queue[1:]
		for letter, child := range matcher.nodes[state].next {
			fail := matcher.nodes[state].fail
			for {
				next, exists := matcher.nodes[fail].next[letter]
				if exists {
					matcher.nodes[child].fail = next
					matcher.nodes[child].out = append(matcher.nodes[child].out, matcher.nodes[next].out...)
					break
				}
				if fail == 0 {
					break
				}
				fail = matcher.nodes[fail].fail
			}
			queue = append(queue, child)
		}
	}

	return matcher
}

// Auto_link_title_candidate reports whether a title may be auto linked.
func Auto_link_title_candidate(title string, min_length int) bool {
	title = strings.TrimSpace(title)
	if title == "" || !utf8_length_at_least(title, min_length) {
		return false
	}

	lower := strings.ToLower(title)
	for _, prefix := range Auto_link_exclude_prefix {
		if strings.HasPrefix(lower, prefix) {
			return false
		}
	}

	// A title made only of digits and punctuation is too generic to link.
	has_letter := false
	for _, letter := range title {
		if (letter >= '0' && letter <= '9') || letter == ' ' || letter == '.' || letter == '-' || letter == '_' || letter == ',' || letter == '·' {
			continue
		}
		has_letter = true
		break
	}

	return has_letter
}

func utf8_length_at_least(data string, length int) bool {
	count := 0
	for range data {
		count++
		if count >= length {
			return true
		}
	}

	return false
}

func auto_link_fold(runes []rune) []rune {
	folded := make([]rune, len(runes))
	for index, letter := range runes {
		if letter >= 'A' && letter <= 'Z' {
			letter += 'a' - 'A'
		}
		folded[index] = letter
	}

	return folded
}

func auto_link_is_word(letter rune) bool {
	return (letter >= '0' && letter <= '9') || (letter >= 'a' && letter <= 'z') || (letter >= 'A' && letter <= 'Z')
}

type auto_link_match struct {
	start   int
	end     int
	pattern int
}

// matches returns non overlapping matches, longest first at each position.
func (matcher *auto_link_matcher) matches(text []rune) []auto_link_match {
	folded := auto_link_fold(text)
	found := make([]auto_link_match, 0, 8)

	state := int32(0)
	for position, letter := range folded {
		for {
			next, exists := matcher.nodes[state].next[letter]
			if exists {
				state = next
				break
			}
			if state == 0 {
				break
			}
			state = matcher.nodes[state].fail
		}

		for _, pattern := range matcher.nodes[state].out {
			length := len([]rune(matcher.patterns[pattern]))
			start := position - length + 1
			if start < 0 {
				continue
			}
			if start > 0 && auto_link_is_word(text[start-1]) {
				continue
			}
			if position+1 < len(text) && auto_link_is_word(text[position+1]) {
				continue
			}
			found = append(found, auto_link_match{start: start, end: position + 1, pattern: int(pattern)})
		}
	}

	sort.Slice(found, func(left int, right int) bool {
		if found[left].start != found[right].start {
			return found[left].start < found[right].start
		}
		return found[left].end > found[right].end
	})

	result := make([]auto_link_match, 0, len(found))
	last_end := 0
	for _, match := range found {
		if match.start < last_end {
			continue
		}
		result = append(result, match)
		last_end = match.end
	}

	return result
}

// ---- per render state ----

// Auto_link_state tracks the link budget of one document render.
type Auto_link_state struct {
	setting   Auto_link_setting
	matcher   *auto_link_matcher
	db        *sql.DB
	requester string
	page_name string
	auth_info map[string]bool

	seen    map[string]bool
	count   int
	scanned int
	skip    bool
}

// New_auto_link_state returns nil when auto linking is off for this render, so
// the caller can skip the work entirely.
func New_auto_link_state(db *sql.DB, requester string, page_name string) *Auto_link_state {
	if db == nil || requester == "" || requester == tool.Invalid_remote_address {
		return nil
	}

	setting := Auto_link_setting_get(db)
	if !setting.Enabled {
		return nil
	}

	return &Auto_link_state{
		setting:   setting,
		db:        db,
		requester: requester,
		page_name: page_name,
		seen:      map[string]bool{},
	}
}

// Auto_link_skip reports whether the document is too large for auto linking.
func (state *Auto_link_state) Skip_document(length int) bool {
	return state != nil && state.setting.SkipOver > 0 && length > state.setting.SkipOver
}

// Segment links documents inside one already HTML-escaped text segment. The
// empty result means nothing was linked.
func (state *Auto_link_state) Segment(data string) string {
	if state == nil || state.skip || data == "" {
		return ""
	}

	runes := []rune(data)
	if state.scanned >= state.setting.TextLimit || state.count >= state.setting.MaxCount {
		return ""
	}

	limit := state.setting.TextLimit - state.scanned
	state.scanned += len(runes)
	search := runes
	if len(search) > limit {
		search = search[:limit]
	}

	if state.matcher == nil {
		state.matcher = auto_link_matcher_get(state.db, state.setting)
	}
	matches := state.matcher.matches(search)
	if len(matches) == 0 {
		return ""
	}

	protected := auto_link_entity_spans(search)
	var builder strings.Builder
	linked := 0
	index := 0
	for _, match := range matches {
		if state.count >= state.setting.MaxCount {
			break
		}
		if auto_link_span_overlaps(match.start, match.end, protected) {
			continue
		}

		title := state.matcher.patterns[match.pattern]
		if title == state.page_name || state.seen[title] {
			continue
		}
		if !state.allowed(title) {
			continue
		}

		builder.WriteString(string(runes[index:match.start]))
		builder.WriteString(`<a class="opennamu_auto_link" href="/w/` + Namumark_url_parser(title) + `" title="` + Namumark_html_escape(title) + `">` + string(runes[match.start:match.end]) + `</a>`)

		state.seen[title] = true
		state.count++
		linked++
		index = match.end
	}
	if linked == 0 {
		return ""
	}

	builder.WriteString(string(runes[index:]))

	return builder.String()
}

// auto_link_entity_spans marks the HTML entity ranges in one text segment, so a
// match never starts or ends inside "&amp;".
func auto_link_entity_spans(runes []rune) [][2]int {
	spans := make([][2]int, 0, 4)
	for index := 0; index < len(runes); index++ {
		if runes[index] != '&' {
			continue
		}
		end := index + 1
		for end < len(runes) && end-index <= 10 && runes[end] != ';' && (runes[end] == '#' || runes[end] == 'x' || (runes[end] >= '0' && runes[end] <= '9') || (runes[end] >= 'a' && runes[end] <= 'z') || (runes[end] >= 'A' && runes[end] <= 'Z')) {
			end++
		}
		if end < len(runes) && runes[end] == ';' {
			spans = append(spans, [2]int{index, end + 1})
			index = end
		}
	}

	return spans
}

func auto_link_span_overlaps(start int, end int, spans [][2]int) bool {
	for _, span := range spans {
		if start < span[1] && end > span[0] {
			return true
		}
	}

	return false
}

// allowed checks the render permission of the target document. The auth info is
// resolved once per render, and only for candidates that actually link.
func (state *Auto_link_state) allowed(title string) bool {
	if state.auth_info == nil {
		state.auth_info = tool.Get_auth_info(state.db, state.requester)
	}

	return tool.Check_acl_with_auth(state.db, title, "", "render", state.requester, state.auth_info)
}

// auto_link_escape matches the escaping of a plain text node.
func auto_link_escape(data string) string {
	return strings.ReplaceAll(Namumark_html_escape(data), "\\", Macromark_literal_backslash)
}

// Auto_link_html applies auto linking to the finished HTML of a render, so every
// markup (NamuMark, MacroMark, Markdown, ...) shares one implementation.
// Text inside links, code, preformatted blocks and attributes is never touched.
func Auto_link_html(db *sql.DB, requester string, page_name string, html string) string {
	state := New_auto_link_state(db, requester, page_name)
	if state == nil || html == "" {
		return html
	}
	if state.Skip_document(len([]rune(html))) {
		return html
	}

	var builder strings.Builder
	builder.Grow(len(html) + 64)

	skip_depth := map[string]int{}
	index := 0
	text_start := 0
	in_skip := func() bool {
		for _, depth := range skip_depth {
			if depth > 0 {
				return true
			}
		}
		return false
	}

	for index < len(html) {
		next := strings.IndexByte(html[index:], '<')
		if next < 0 {
			break
		}
		next += index

		// Flush the text in front of the tag.
		if next > text_start {
			segment := html[text_start:next]
			if in_skip() {
				builder.WriteString(segment)
			} else if linked := state.Segment(segment); linked != "" {
				builder.WriteString(linked)
			} else {
				builder.WriteString(segment)
			}
		}

		tag_end := auto_link_tag_end(html, next)
		if tag_end < 0 {
			// Not a tag: treat the rest as text.
			builder.WriteString(html[text_start:])
			text_start = len(html)
			break
		}

		tag := html[next:tag_end]
		builder.WriteString(tag)

		name, closing, self_closing := auto_link_tag_name(tag)
		if name != "" && !self_closing {
			if closing {
				if skip_depth[name] > 0 {
					skip_depth[name]--
				}
			} else if auto_link_skip_tag(name) {
				skip_depth[name]++
			}
		}

		index = tag_end
		text_start = tag_end
	}

	if text_start < len(html) {
		tail := html[text_start:]
		if in_skip() {
			builder.WriteString(tail)
		} else if linked := state.Segment(tail); linked != "" {
			builder.WriteString(linked)
		} else {
			builder.WriteString(tail)
		}
	}

	return builder.String()
}

// auto_link_skip_tag lists the elements whose text must stay literal.
func auto_link_skip_tag(name string) bool {
	switch name {
	case "a", "code", "pre", "syntax", "textarea", "script", "style", "option", "title",
		"button", "select", "label", "svg", "math", "iframe", "canvas", "audio", "video",
		"object", "noscript", "template":
		return true
	}

	return false
}

// auto_link_tag_end returns the index after the tag that starts at start.
func auto_link_tag_end(html string, start int) int {
	if strings.HasPrefix(html[start:], "<!--") {
		if end := strings.Index(html[start:], "-->"); end >= 0 {
			return start + end + 3
		}
		return -1
	}

	quote := byte(0)
	for index := start + 1; index < len(html); index++ {
		letter := html[index]
		if quote != 0 {
			if letter == quote {
				quote = 0
			}
			continue
		}
		switch letter {
		case '\'', '"':
			quote = letter
		case '>':
			return index + 1
		}
	}

	return -1
}

// auto_link_tag_name reads the tag name and direction of one tag.
func auto_link_tag_name(tag string) (string, bool, bool) {
	body := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(tag, "<"), ">"))
	closing := strings.HasPrefix(body, "/")
	body = strings.TrimPrefix(body, "/")
	self_closing := strings.HasSuffix(body, "/")

	name := ""
	for index := 0; index < len(body); index++ {
		letter := body[index]
		if (letter >= 'a' && letter <= 'z') || (letter >= 'A' && letter <= 'Z') || (letter >= '0' && letter <= '9') {
			name += string(letter)
			continue
		}
		break
	}

	return strings.ToLower(name), closing, self_closing
}
