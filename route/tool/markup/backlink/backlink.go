package backlink

import (
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/dlclark/regexp2"
	"golang.org/x/net/idna"

	"opennamu/route/tool"
)

var namumark_link_regex = regexp2.MustCompile(
	`\[\[(?<link>[^\[\]|]+)(?:\|[^\[\]]*)?\]\]`,
	regexp2.None,
)

// Markdown code-block/inline-code regexes (mirroring markup/markdown.go) are
// used to strip code regions before link extraction, so URLs inside code are
// never collected.
var backlink_fenced_code_regex = regexp2.MustCompile(
	"(?ms)^ {0,3}((?>\\x60{3,}))[^\\n]*\\n(.*?)^ {0,3}\\1\\x60*[ \\t]*(?:\\n|$)",
	0,
)
var backlink_tilde_code_regex = regexp2.MustCompile(
	"(?ms)^ {0,3}((?>~{3,}))[^\\n]*\\n(.*?)^ {0,3}\\1~*[ \\t]*(?:\\n|$)",
	0,
)
var backlink_inline_code_regex = regexp2.MustCompile("(?s)(?<!`)(`+)(?!`)(.*?)(?<!`)\\1(?!`)", 0)

// backlink_autolink_regex extracts autolinked URLs from namumark text. It uses
// the same character class as the namumark renderer (markdown.go) so that a URL
// containing "s" is matched correctly. The V4 raw-string form passed the literal
// "\s" to the regex, which excluded "\" and "s" rather than whitespace.
var backlink_autolink_regex = regexp2.MustCompile("(?i)<(https?://[^<>\\s]+)>", 0)

func Backlink_redirect_target(raw_data string) string {

	for _, line := range strings.Split(raw_data, "\n") {
		line = strings.TrimSpace(line)
		line_lower := strings.ToLower(line)
		prefix := ""
		if strings.HasPrefix(line_lower, "#redirect ") {
			prefix = "#redirect "
		} else if strings.HasPrefix(line_lower, "#넘겨주기 ") {
			prefix = "#넘겨주기 "
		}
		if prefix == "" {
			continue
		}

		target := strings.TrimSpace(line[len(prefix):])
		if strings.HasPrefix(target, "[[") && strings.HasSuffix(target, "]]") {
			target = strings.TrimSuffix(strings.TrimPrefix(target, "[["), "]]")
			if pipe_index := strings.Index(target, "|"); pipe_index >= 0 {
				target = target[:pipe_index]
			}
		}
		return Normalize_link(target)
	}

	return ""
}
func Backlink_redirect_line(line string) bool {
	line = strings.ToLower(strings.TrimSpace(line))
	return strings.HasPrefix(line, "#redirect ") || strings.HasPrefix(line, "#넘겨주기 ")
}

func Get_backlink(raw_data string, markup string) (map[string][]string, int, bool) {
	var link_regex *regexp2.Regexp

	switch markup {
	case "", "namumark", "namumark_beta":
		link_regex = namumark_link_regex
	case "markdown":
	case "macromark":
		return Get_backlink_macromark(raw_data)
	case "raw", "plain":
		return map[string][]string{}, 0, true
	default:
		return map[string][]string{}, 0, false
	}

	backlink_list := map[string][]string{}
	link_count := 0

	// Markdown code masking remains intentionally approximate; bracketed links
	// use a delimiter scanner so nested parentheses match Markdown rendering.
	if markup == "markdown" {
		raw_data = Markdown_exclude_code(raw_data)
		Markdown_extract_autolinks(raw_data, backlink_list)
		return Backlink_get_markdown_links(raw_data, backlink_list)
	}

	if markup == "" || markup == "namumark" || markup == "namumark_beta" {
		if redirect_target := Backlink_redirect_target(raw_data); redirect_target != "" {
			Add_backlink(backlink_list, redirect_target, "redirect")
			lines := strings.Split(raw_data, "\n")
			for index, line := range lines {
				if Backlink_redirect_line(line) {
					lines[index] = ""
				}
			}
			raw_data = strings.Join(lines, "\n")
		}
	}

	match, err := link_regex.FindStringMatch(raw_data)
	for err == nil && match != nil {
		if markup == "markdown" && match.GroupByName("image").String() != "" {
			match, err = link_regex.FindNextMatch(match)
			continue
		}

		raw_link := match.GroupByName("link").String()

		// External extraction applies only to markdown bracketed links. Namumark
		// external links are collected by the renderer's Process_links.
		is_external_macro := markup == "markdown"
		if is_external_macro {
			ext_host := Normalize_external_host(Clean_link(raw_link))
			if ext_host != "" {
				add_external_backlink(backlink_list, raw_link)
				match, err = link_regex.FindNextMatch(match)
				continue
			}
			// markdown: an invalid external target may still be an internal
			// link, so fall through to the internal handling below.
		}

		var link string
		if markup == "markdown" {
			link = Normalize_markdown_link(raw_link)
		} else {
			link = Normalize_link(raw_link)
		}
		if link == "" {
			match, err = link_regex.FindNextMatch(match)
			continue
		}

		link_type := ""
		if strings.HasPrefix(strings.ToLower(link), "category:") {
			link_type = "cat"
		}

		link_count++
		Add_backlink(backlink_list, link, link_type)

		match, err = link_regex.FindNextMatch(match)
	}

	return backlink_list, link_count, true
}

type backlink_markdown_link struct {
	destination string
	end         int
	image       bool
}

func Backlink_get_markdown_links(raw_data string, backlink_list map[string][]string) (map[string][]string, int, bool) {
	link_count := 0
	for _, link_match := range Backlink_markdown_links(raw_data) {
		if link_match.image {
			continue
		}

		raw_link := Backlink_markdown_unescape(link_match.destination)
		if external_host := Normalize_external_host(Clean_link(raw_link)); external_host != "" {
			add_external_backlink(backlink_list, raw_link)
			continue
		}

		link := Normalize_markdown_link(raw_link)
		if link == "" {
			continue
		}
		link_type := ""
		if strings.HasPrefix(strings.ToLower(link), "category:") {
			link_type = "cat"
		}
		link_count++
		Add_backlink(backlink_list, link, link_type)
	}
	return backlink_list, link_count, true
}

func Backlink_markdown_links(data string) []backlink_markdown_link {
	links := []backlink_markdown_link{}
	for start := 0; start < len(data); {
		link, parsed := Backlink_parse_markdown_link(data, start)
		if !parsed {
			start++
			continue
		}
		links = append(links, link)
		start = link.end
	}
	return links
}

func Backlink_parse_markdown_link(data string, start int) (backlink_markdown_link, bool) {
	link := backlink_markdown_link{end: start}
	if start < 0 || start >= len(data) {
		return link, false
	}

	bracket_start := start
	if data[start] == '!' {
		if Backlink_macromark_is_escaped(data, start) || start+1 >= len(data) || data[start+1] != '[' {
			return link, false
		}
		link.image = true
		bracket_start++
	} else if data[start] != '[' {
		return link, false
	}
	if Backlink_macromark_is_escaped(data, bracket_start) {
		return link, false
	}

	label_end := -1
	for index := bracket_start + 1; index < len(data); index++ {
		if data[index] == '\n' || data[index] == '\r' {
			return link, false
		}
		if data[index] == ']' && !Backlink_macromark_is_escaped(data, index) {
			label_end = index
			break
		}
	}
	if label_end < 0 || label_end+1 >= len(data) || data[label_end+1] != '(' || Backlink_macromark_is_escaped(data, label_end+1) {
		return link, false
	}

	open_parenthesis := label_end + 1
	nesting_depth := 1
	quote := byte(0)
	for index := open_parenthesis + 1; index < len(data); index++ {
		if data[index] == '\n' || data[index] == '\r' {
			return link, false
		}
		if quote != 0 {
			if data[index] == quote && !Backlink_macromark_is_escaped(data, index) {
				quote = 0
			}
			continue
		}
		if (data[index] == '\'' || data[index] == '"') && index > open_parenthesis+1 && (data[index-1] == ' ' || data[index-1] == '\t') && !Backlink_macromark_is_escaped(data, index) {
			quote = data[index]
			continue
		}
		if (data[index] != '(' && data[index] != ')') || Backlink_macromark_is_escaped(data, index) {
			continue
		}
		switch data[index] {
		case '(':
			nesting_depth++
		case ')':
			nesting_depth--
			if nesting_depth == 0 {
				link.destination = data[open_parenthesis+1 : index]
				link.end = index + 1
				return link, true
			}
		}
	}
	return link, false
}

const backlink_markdown_escapable_characters = "\\`*_{}[]()#+-.!<>~|"

func Backlink_markdown_unescape(data string) string {
	var result strings.Builder
	result.Grow(len(data))
	for index := 0; index < len(data); {
		if data[index] == '\\' && index+1 < len(data) && strings.ContainsRune(backlink_markdown_escapable_characters, rune(data[index+1])) {
			index++
			result.WriteByte(data[index])
			index++
			continue
		}
		result.WriteByte(data[index])
		index++
	}
	return result.String()
}

// add_external_backlink records an external host and, for YouTube links, the
// video key consumed by the video availability checker.
func add_external_backlink(backlink_list map[string][]string, raw_link string) {
	cleaned := Clean_link(raw_link)
	external_host := Normalize_external_host(cleaned)
	if external_host == "" {
		return
	}
	Add_backlink(backlink_list, external_host, "external")
	if video_id, ok := tool.Youtube_video_id(cleaned); ok {
		Add_backlink(backlink_list, tool.Ext_video_check_key_prefix+video_id, "external_video")
	}
}

// add_youtube_macro_backlink records the video key of a [youtube(...)] macro.
func add_youtube_macro_backlink(backlink_list map[string][]string, macro_data string) {
	for _, argument := range Backlink_macromark_split_arguments(macro_data) {
		argument = strings.TrimSpace(tool.HTML_unescape(argument))
		if argument == "" {
			continue
		}
		if video_id, ok := tool.Youtube_video_id(argument); ok {
			Add_backlink(backlink_list, tool.Ext_video_check_key_prefix+video_id, "external_video")
			return
		}
		if separator := strings.IndexByte(argument, '='); separator > 0 {
			if video_id, ok := tool.Youtube_video_id(strings.TrimSpace(argument[separator+1:])); ok {
				Add_backlink(backlink_list, tool.Ext_video_check_key_prefix+video_id, "external_video")
				return
			}
		}
	}
}

func Add_backlink(
	backlink_list map[string][]string,
	link string,
	link_type string,
) {
	for _, saved_type := range backlink_list[link] {
		if saved_type == link_type {
			return
		}
	}

	backlink_list[link] = append(backlink_list[link], link_type)
}

func Get_backlink_macromark(raw_data string) (map[string][]string, int, bool) {
	backlink_list := map[string][]string{}
	link_count := 0

	for start := 0; start < len(raw_data); start++ {
		if raw_data[start] != '[' || Backlink_macromark_is_escaped(raw_data, start) {
			continue
		}

		macro_name, macro_data, _, parsed := Backlink_macromark_parse_call_at(raw_data, start)
		if !parsed || (macro_name != "a" && macro_name != "ex" && macro_name != "include" && macro_name != "youtube") {
			continue
		}
		target, valid := Backlink_macromark_target(macro_data, macro_name)
		if !valid {
			continue
		}

		if macro_name == "ex" {
			add_external_backlink(backlink_list, target)
			continue
		}

		if macro_name == "youtube" {
			add_youtube_macro_backlink(backlink_list, macro_data)
			continue
		}

		link := Normalize_link(target)
		if link == "" {
			continue
		}
		link_type := ""
		if strings.HasPrefix(strings.ToLower(link), "category:") {
			link_type = "cat"
		}
		if macro_name == "include" {
			link_type = "include"
		}
		link_count++
		Add_backlink(backlink_list, link, link_type)
	}

	return backlink_list, link_count, true
}

func Backlink_macromark_is_escaped(data string, index int) bool {
	backslash_count := 0
	for index > 0 && data[index-1] == '\\' {
		backslash_count++
		index--
	}
	return backslash_count%2 == 1
}

func Backlink_macromark_parse_call_at(data string, start int) (string, string, int, bool) {
	if start < 0 || start >= len(data) || data[start] != '[' || Backlink_macromark_is_escaped(data, start) {
		return "", "", start, false
	}

	open := start + 1
	for open < len(data) && !strings.ContainsRune("[]() \t\r\n", rune(data[open])) {
		open++
	}
	if open == start+1 || open >= len(data) || data[open] != '(' {
		return "", "", start, false
	}

	depth := 1
	for index := open + 1; index < len(data); index++ {
		if data[index] == '\\' && index+1 < len(data) && strings.ContainsRune(`\,()[]`, rune(data[index+1])) {
			index++
			continue
		}
		switch data[index] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				if index+1 < len(data) && data[index+1] == ']' {
					return data[start+1 : open], data[open+1 : index], index + 2, true
				}
				return "", "", start, false
			}
		}
	}
	return "", "", start, false
}

func Backlink_macromark_target(macro_data string, macro_name string) (string, bool) {
	parts := Backlink_macromark_split_arguments(macro_data)
	if len(parts) == 0 {
		return "", false
	}

	named_target := ""
	named_href := ""
	has_named_target := false
	has_named_href := false
	for _, part := range parts[1:] {
		separator := strings.IndexByte(part, '=')
		if separator <= 0 {
			continue
		}
		key := strings.TrimSpace(part[:separator])
		switch key {
		case "target":
			if has_named_target {
				return "", false
			}
			named_target = part[separator+1:]
			has_named_target = true
		case "href":
			if macro_name == "a" {
				continue
			}
			if has_named_href {
				return "", false
			}
			named_href = part[separator+1:]
			has_named_href = true
		}
	}

	if has_named_target && named_target != "" {
		return Backlink_macromark_unescape(named_target), true
	}
	if has_named_href {
		return Backlink_macromark_unescape(named_href), true
	}
	if has_named_target {
		return Backlink_macromark_unescape(named_target), true
	}
	return Backlink_macromark_unescape(parts[0]), true
}

func Backlink_macromark_split_arguments(data string) []string {
	parts := []string{}
	start := 0
	depth := 0
	for index := 0; index < len(data); index++ {
		if data[index] == '\\' && index+1 < len(data) && strings.ContainsRune(`\,()[]`, rune(data[index+1])) {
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
	return append(parts, data[start:])
}

func Backlink_macromark_unescape(data string) string {
	data = strings.ReplaceAll(data, ",,", ",")
	return strings.NewReplacer("\\\\", "\\", "\\,", ",", "\\(", "(", "\\)", ")", "\\[", "[", "\\]", "]").Replace(data)
}

// Clean_link strips markdown-style URL wrappers and surrounding whitespace so a
// single raw target can be normalized for either external or internal links.
func Clean_link(raw_link string) string {
	link := strings.TrimSpace(raw_link)
	if strings.HasPrefix(link, "<") && strings.Contains(link, ">") {
		link = link[1:strings.Index(link, ">")]
	} else if index := strings.IndexAny(link, " \t\r\n"); index >= 0 {
		link = link[:index]
	}
	return strings.TrimSpace(link)
}

func Normalize_markdown_link(raw_link string) string {
	link := Clean_link(raw_link)
	if strings.HasPrefix(link, "./") || strings.HasPrefix(link, "../") {
		return ""
	}
	return Normalize_link(link)
}

func Normalize_link(raw_link string) string {
	link := strings.TrimSpace(raw_link)
	link = strings.TrimPrefix(link, "<")
	link = strings.TrimSuffix(link, ">")
	link = strings.TrimSpace(link)

	if hash_index := strings.Index(link, "#"); hash_index >= 0 {
		link = strings.TrimSpace(link[:hash_index])
	}

	link_lower := strings.ToLower(link)
	if link == "" ||
		strings.HasPrefix(link, "/") ||
		strings.HasPrefix(link, "//") ||
		strings.HasPrefix(link_lower, "http://") ||
		strings.HasPrefix(link_lower, "https://") ||
		strings.HasPrefix(link_lower, "mailto:") {
		return ""
	}

	if strings.HasPrefix(link, "분류:") {
		link = "category:" + strings.TrimPrefix(link, "분류:")
	}

	return link
}

// Normalize_external_host converts a raw external URL into the external backlink
// title: the lower-cased, scheme- and path-less hostname. IDN host names are
// converted to ASCII via golang.org/x/net/idna (Punycode).
//
// V5 rules:
//
//   - only http/https schemes are accepted;
//   - the host is lower-cased and the trailing DNS dot is stripped;
//   - scheme, path, query, fragment, and port are not stored;
//   - the port, when present, must be a valid value in 1..65535;
//   - user info is rejected;
//   - the stored value is the full hostname (including subdomains);
//   - IP addresses (IPv4/IPv6) and single-label names (for example localhost)
//     are rejected;
//   - no external HTTP/DNS lookup is performed.
//
// It returns "" for anything that is not a valid external hostname.
func Normalize_external_host(raw_link string) string {
	link := strings.TrimSpace(raw_link)
	host := ""
	if strings.Contains(link, "://") {
		parsed, err := url.Parse(link)
		if err != nil {
			return ""
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return ""
		}
		if parsed.User != nil {
			return ""
		}
		if port := parsed.Port(); port != "" {
			if n, parse_err := strconv.Atoi(port); parse_err != nil || n < 1 || n > 65535 {
				return ""
			}
		}
		host = parsed.Hostname()
	} else {
		// Bare hostname input (query path). The stored value is already
		// scheme-free, so re-normalize and validate it as a plain name.
		host = link
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" {
		return ""
	}
	// Reject IP addresses (IPv4, IPv6, ::1, etc.).
	if net.ParseIP(host) != nil {
		return ""
	}
	// Normalize IDN to ASCII Punycode. idna.ToASCII does not lowercase, so the
	// input is lower-cased above; ASCII input is returned verbatim.
	ascii_host, err := idna.ToASCII(host)
	if err != nil {
		return ""
	}
	if !Is_valid_dns_host(ascii_host) {
		return ""
	}
	return ascii_host
}

// Is_valid_dns_host reports whether host (ASCII, as returned by idna) is a valid
// fully qualified DNS hostname: at least one dot, no leading/trailing dot, no
// consecutive dots, every label uses [a-z0-9-] with [a-z0-9] at each end,
// each label at most 63 bytes, and the whole name at most 253 bytes.
func Is_valid_dns_host(host string) bool {
	if host == "" {
		return false
	}
	// Whole-name length limit (byte count, ASCII/Punycode input).
	if len(host) > 253 {
		return false
	}
	// Must be a fully qualified name: at least one dot. This also rejects
	// single-label names (for example localhost).
	if strings.Index(host, ".") < 0 {
		return false
	}
	// No leading or trailing dot.
	if host[0] == '.' || host[len(host)-1] == '.' {
		return false
	}
	// No consecutive dots (empty label).
	if strings.Contains(host, "..") {
		return false
	}
	// Each label must be non-empty, at most 63 bytes, and use [a-z0-9-] with
	// [a-z0-9] at each end.
	for _, part := range strings.Split(host, ".") {
		if part == "" {
			return false
		}
		if len(part) > 63 {
			return false
		}
		if !Is_label_end(part[0]) || !Is_label_end(part[len(part)-1]) {
			return false
		}
		for i := 1; i < len(part)-1; i++ {
			if !Is_label_char(part[i]) {
				return false
			}
		}
	}
	return true
}

// Is_label_char reports whether ch is a byte valid inside a DNS label.
func Is_label_char(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-'
}

// Is_label_end reports whether ch is a byte valid at the start or end of a DNS label.
func Is_label_end(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')
}

// Markdown_exclude_code returns data with fenced, tilde, and inline code
// regions replaced by an inert placeholder so their URLs are not collected.
func Markdown_exclude_code(data string) string {
	placeholder := "\x00CODE\x00"
	fn := func(_ regexp2.Match) string {
		return placeholder
	}
	data, _ = backlink_fenced_code_regex.ReplaceFunc(data, fn, -1, -1)
	data, _ = backlink_tilde_code_regex.ReplaceFunc(data, fn, -1, -1)
	data, _ = backlink_inline_code_regex.ReplaceFunc(data, fn, -1, -1)
	return data
}

// Markdown_extract_autolinks collects raw autolinks (<https://…>) as external
// backlinks. They are matched before the bracketed-link pass so they do not
// double-count.
func Markdown_extract_autolinks(data string, backlink_list map[string][]string) {
	match, err := backlink_autolink_regex.FindStringMatch(data)
	for err == nil && match != nil {
		raw_link := match.GroupByNumber(1).String()
		if ext_host := Normalize_external_host(raw_link); ext_host != "" {
			add_external_backlink(backlink_list, raw_link)
		}
		match, err = backlink_autolink_regex.FindNextMatch(match)
	}
}
