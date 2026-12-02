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
func New_auto_link_state(db *sql.DB, requester string, page_name string, data string) *Auto_link_state {
	if db == nil || requester == "" || requester == tool.Invalid_remote_address {
		return nil
	}

	setting := Auto_link_setting_get(db)
	if !setting.Enabled {
		return nil
	}

	state := &Auto_link_state{
		setting:   setting,
		db:        db,
		requester: requester,
		page_name: page_name,
		seen:      map[string]bool{},
	}
	if setting.SkipOver > 0 && len([]rune(data)) > setting.SkipOver {
		state.skip = true
	}

	return state
}

// Text returns the auto linked HTML for one text node. The second result is
// false when nothing was linked and the caller should keep the normal path.
func (state *Auto_link_state) Text(data string) (string, bool) {
	if state == nil || state.skip || data == "" {
		return "", false
	}

	runes := []rune(data)
	if state.scanned >= state.setting.TextLimit {
		return "", false
	}
	if state.count >= state.setting.MaxCount {
		return "", false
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
		return "", false
	}

	var builder strings.Builder
	linked := 0
	index := 0
	for _, match := range matches {
		if state.count >= state.setting.MaxCount {
			break
		}

		title := state.matcher.patterns[match.pattern]
		if title == state.page_name || state.seen[title] {
			continue
		}
		if !state.allowed(title) {
			continue
		}

		builder.WriteString(auto_link_escape(string(runes[index:match.start])))
		builder.WriteString(`<a class="opennamu_auto_link" href="/w/` + Namumark_url_parser(title) + `" title="` + Namumark_html_escape(title) + `">` + Namumark_html_escape(string(runes[match.start:match.end])) + `</a>`)

		state.seen[title] = true
		state.count++
		linked++
		index = match.end
	}
	if linked == 0 {
		return "", false
	}

	builder.WriteString(auto_link_escape(string(runes[index:])))

	return builder.String(), true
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
