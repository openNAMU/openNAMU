package backlink

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"

	"github.com/dlclark/regexp2"
)

// Namumark_entry is one collected backlink row for a NamuMark document.
type Namumark_entry struct {
	Target string
	Type   string
	Data   string
}

// Normalize_namumark_link canonicalizes NamuMark prefixed link targets.
func Normalize_namumark_link(target string) string {
	target = strings.TrimSpace(target)
	prefix_list := []struct {
		prefix string
		name   string
	}{
		{":category:", "category:"}, {"category:", "category:"}, {":분류:", "category:"}, {"분류:", "category:"},
		{":file:", "file:"}, {"file:", "file:"}, {":파일:", "file:"}, {"파일:", "file:"},
		{"user:", "user:"}, {"사용자:", "user:"},
	}
	lower_target := strings.ToLower(target)
	for _, prefix_data := range prefix_list {
		if strings.HasPrefix(lower_target, strings.ToLower(prefix_data.prefix)) {
			return prefix_data.name + target[len(prefix_data.prefix):]
		}
	}
	return target
}

// Normalize_namumark_target resolves document-relative targets the same way the
// NamuMark renderer does before recording a backlink.
func Normalize_namumark_target(doc_name string, target string) string {
	target = strings.TrimSpace(target)

	base_name := doc_name
	relative_path := false

	for strings.HasPrefix(target, "../") {
		relative_path = true
		target = strings.TrimPrefix(target, "../")
		if slash_index := strings.LastIndex(base_name, "/"); slash_index >= 0 {
			base_name = base_name[:slash_index]
		}
	}

	if relative_path && base_name != "" {
		target = base_name + "/" + target
	}

	if strings.HasPrefix(target, "/") {
		target = strings.TrimPrefix(target, "/")
		if base_name != "" {
			target = base_name + "/" + target
		}
	}

	return Normalize_namumark_link(target)
}

// Find_namumark_document resolves a title honoring the case-insensitive link
// setting. It returns the stored title when the document exists.
func Find_namumark_document(db *sql.DB, name string) (string, bool) {
	if db == nil {
		return name, false
	}

	actual := ""
	query := "select title from data where title = ?"
	case_insensitive := ""
	tool.QueryRow_DB(db, "select data from other where name = 'link_case_insensitive'", []any{&case_insensitive})
	if case_insensitive != "" {
		query += " collate nocase"
	}

	if tool.QueryRow_DB(db, query, []any{&actual}, name) {
		return actual, true
	}
	return name, false
}

var namumark_collect_link_regex = regexp2.MustCompile(
	`\[\[((?:(?!\]\]|\||<|>).)+)(?:\|((?:(?!\[\[|\]\]|\|).)+))?\]\]`,
	regexp2.None,
)
var namumark_collect_include_regex = regexp2.MustCompile(
	`(?i)\[include\(((?:(?!\[include\(|\)\]|</div>).)+)\)\]`,
	regexp2.None,
)
var namumark_collect_youtube_regex = regexp2.MustCompile(
	`(?i)\[youtube\(((?:(?!\)\]).)+)\)\]`,
	regexp2.None,
)

// Collect_namumark scans NamuMark source and returns the backlink rows, the
// internal link count, and whether the document redirects. It mirrors the
// NamuMark translator so both collection paths stay interchangeable.
func Collect_namumark(db *sql.DB, doc_name string, raw_data string) ([]Namumark_entry, int, bool) {
	entries := []Namumark_entry{}
	entry_index := map[string]int{}
	link_count := 0
	redirect := false

	add := func(target string, link_type string, data string) {
		if target == "" {
			return
		}
		key := target + "\x00" + link_type
		if index, ok := entry_index[key]; ok {
			if entries[index].Data == "" && data != "" {
				entries[index].Data = data
			}
			return
		}
		entry_index[key] = len(entries)
		entries = append(entries, Namumark_entry{Target: target, Type: link_type, Data: data})
	}

	add_document_link := func(target string, link_type string) {
		target = Normalize_namumark_target(doc_name, target)
		if target == "" {
			return
		}
		actual, exists := Find_namumark_document(db, target)
		if exists {
			target = actual
		}
		add(target, link_type, "")
		if !exists {
			add(target, "no", "")
		}
	}

	add_external_link := func(raw_link string) {
		cleaned := Clean_link(raw_link)
		if Normalize_external_host(cleaned) == "" {
			return
		}
		add(Normalize_external_host(cleaned), "external", "")
		if video_id, ok := tool.Youtube_video_id(cleaned); ok {
			add(tool.Ext_video_check_key_prefix+video_id, "external_video", "")
		}
	}

	handle_file := func(target string) {
		lower_target := strings.ToLower(target)
		if strings.HasPrefix(lower_target, "out:") || strings.HasPrefix(lower_target, "외부:") {
			return
		}
		file_name := target
		if colon_index := strings.Index(file_name, ":"); colon_index >= 0 {
			prefix := strings.ToLower(file_name[:colon_index])
			if prefix == "file" || prefix == "파일" {
				file_name = file_name[colon_index+1:]
			}
		}
		file_name = strings.TrimSpace(tool.HTML_unescape(file_name))
		if file_name == "" {
			return
		}
		file_target := "file:" + file_name
		actual, exists := Find_namumark_document(db, file_target)
		if exists {
			file_target = actual
		}
		add(file_target, "file", "")
		if !exists {
			add(file_target, "no", "")
		}
	}

	handle_category := func(target string, label string) {
		category_name := Normalize_namumark_target(doc_name, target)
		category_name = strings.TrimPrefix(strings.TrimPrefix(category_name, "category:"), "분류:")
		blur := false
		if strings.HasSuffix(strings.ToLower(category_name), "#blur") {
			category_name = category_name[:len(category_name)-5]
			blur = true
		}
		if label == "" {
			label = category_name
		}
		category_target := "category:" + category_name
		actual, exists := Find_namumark_document(db, category_target)
		if exists {
			category_target = actual
		}
		add(category_target, "cat", "")
		if label != category_name {
			add(category_target, "cat_view", label)
		}
		if blur {
			add(category_target, "cat_blur", "")
		}
		if !exists {
			add(category_target, "no", "")
		}
	}

	data := namumark_strip_comments(strings.ReplaceAll(raw_data, "\r", ""))

	// The first non-empty line may redirect. The renderer records the redirect
	// and then treats the remaining lines as normal content.
	if target, is_redirect := namumark_redirect_target(data); is_redirect {
		redirect = true
		main_target, _ := namumark_split_anchor(target)
		switch {
		case Is_external_target(main_target):
			add_external_link(main_target)
		case Is_interwiki_target(main_target):
			// Interwiki redirects record no backlink row.
		case main_target != "":
			add_document_link(main_target, "redirect")
		}
		data = namumark_remove_redirect_line(data)
	}

	// Includes are collected before links are masked out of the body.
	include_count := map[string]int{}
	data = replace_regex2(data, namumark_collect_include_regex, func(match regexp2.Match) string {
		name := ""
		for _, item := range Split_macro_args(match.GroupByNumber(1).String()) {
			if item == "" {
				continue
			}
			if !strings.Contains(item, "=") {
				name = item
				break
			}
		}
		name = tool.HTML_unescape(strings.TrimSpace(name))
		if name == "" {
			return match.String()
		}
		target := Normalize_namumark_target(doc_name, name)
		if target == "" {
			return match.String()
		}
		key := strings.ToLower(target)
		if include_count[key] >= 5 {
			return match.String()
		}
		include_count[key]++
		add_document_link(name, "include")
		return match.String()
	})

	data = namumark_mask_middle_blocks(data)

	data = replace_regex2(data, namumark_collect_youtube_regex, func(match regexp2.Match) string {
		for _, argument := range Split_macro_args(match.GroupByNumber(1).String()) {
			argument = strings.TrimSpace(tool.HTML_unescape(argument))
			if argument == "" {
				continue
			}
			if video_id, ok := tool.Youtube_video_id(argument); ok {
				add(tool.Ext_video_check_key_prefix+video_id, "external_video", "")
				break
			}
			if separator := strings.IndexByte(argument, '='); separator > 0 {
				if video_id, ok := tool.Youtube_video_id(strings.TrimSpace(argument[separator+1:])); ok {
					add(tool.Ext_video_check_key_prefix+video_id, "external_video", "")
					break
				}
			}
		}
		return match.String()
	})

	data = replace_regex2(data, namumark_collect_link_regex, func(match regexp2.Match) string {
		if match.Index > 0 {
			backslash_count := 0
			for index := match.Index - 1; index >= 0 && data[index] == '\\'; index-- {
				backslash_count++
			}
			if backslash_count%2 == 1 {
				return match.String()
			}
		}

		body := strings.TrimSpace(tool.HTML_unescape(match.GroupByNumber(1).String()))
		label := strings.TrimSpace(tool.HTML_unescape(match.GroupByNumber(2).String()))
		lower_body := strings.ToLower(body)

		switch {
		case strings.HasPrefix(lower_body, "file:"), strings.HasPrefix(lower_body, "파일:"),
			strings.HasPrefix(lower_body, "out:"), strings.HasPrefix(lower_body, "외부:"):
			handle_file(body)
			return match.String()
		case strings.HasPrefix(lower_body, "category:"), strings.HasPrefix(lower_body, "분류:"):
			handle_category(body, label)
			return match.String()
		case strings.HasPrefix(lower_body, "inter:"), strings.HasPrefix(lower_body, "인터:"):
			return match.String()
		}

		main_target, _ := namumark_split_anchor(body)
		if strings.HasPrefix(body, "#") {
			return match.String()
		}
		if Is_external_target(main_target) {
			add_external_link(main_target)
			return match.String()
		}
		if main_target == "" {
			return match.String()
		}
		link_count++
		add_document_link(main_target, "")
		return match.String()
	})

	return entries, link_count, redirect
}

func namumark_strip_comments(data string) string {
	lines := strings.Split(data, "\n")
	if len(lines) == 0 {
		return data
	}
	result := []string{lines[0]}
	for index := 1; index < len(lines); index++ {
		if strings.HasPrefix(lines[index], "##") && len(lines[index]) > 2 {
			continue
		}
		result = append(result, lines[index])
	}
	return strings.Join(result, "\n")
}

func namumark_redirect_target(data string) (string, bool) {
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		lower := strings.ToLower(line)
		prefix := ""
		if strings.HasPrefix(lower, "#redirect ") {
			prefix = "#redirect "
		} else if strings.HasPrefix(lower, "#넘겨주기 ") {
			prefix = "#넘겨주기 "
		}
		if prefix == "" {
			return "", false
		}
		target := strings.TrimSpace(line[len(prefix):])
		if strings.HasPrefix(target, "[[") && strings.HasSuffix(target, "]]") {
			target = strings.TrimSuffix(strings.TrimPrefix(target, "[["), "]]")
			if pipe_index := strings.Index(target, "|"); pipe_index >= 0 {
				target = target[:pipe_index]
			}
		}
		return tool.HTML_unescape(target), true
	}
	return "", false
}

func namumark_remove_redirect_line(data string) string {
	lines := strings.Split(data, "\n")
	for index, line := range lines {
		trimmed := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(trimmed, "#redirect ") || strings.HasPrefix(trimmed, "#넘겨주기 ") {
			lines[index] = ""
		}
	}
	return strings.Join(lines, "\n")
}

func namumark_split_anchor(target string) (string, string) {
	if hash_index := strings.Index(target, "#"); hash_index >= 0 {
		return strings.TrimSpace(target[:hash_index]), target[hash_index:]
	}
	return strings.TrimSpace(target), ""
}

func namumark_mask_middle_blocks(data string) string {
	var result strings.Builder
	index := 0
	for index < len(data) {
		open := strings.Index(data[index:], "{{{")
		if open < 0 {
			result.WriteString(data[index:])
			break
		}
		open += index
		result.WriteString(data[index:open])
		close_offset := strings.Index(data[open+3:], "}}}")
		if close_offset < 0 {
			index = len(data)
			break
		}
		close_index := open + 3 + close_offset + 3
		body := data[open+3 : open+3+close_offset]
		masked := namumark_middle_block_hidden(body)
		if masked {
			result.WriteString(strings.Repeat(" ", close_index-open))
		} else {
			result.WriteString(data[open:close_index])
		}
		index = close_index
	}
	return result.String()
}

func replace_regex2(data string, regex *regexp2.Regexp, fn func(regexp2.Match) string) string {
	result, err := regex.ReplaceFunc(data, fn, -1, -1)
	if err != nil {
		return data
	}
	return result
}

// Is_external_target reports whether the target is an absolute external URL.
func Is_external_target(target string) bool {
	lower := strings.ToLower(strings.TrimSpace(target))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// Is_interwiki_target reports whether the target uses the interwiki prefix.
func Is_interwiki_target(target string) bool {
	parts := strings.SplitN(target, ":", 3)
	return len(parts) == 3 && (strings.EqualFold(parts[0], "inter") || strings.EqualFold(parts[0], "인터"))
}

// Split_macro_args splits NamuMark macro arguments on commas, keeping escaped
// double commas literal.
func Split_macro_args(data string) []string {
	data = strings.ReplaceAll(data, ",,", "\x00")
	parts := strings.Split(data, ",")
	for index := range parts {
		parts[index] = strings.ReplaceAll(parts[index], "\x00", ",")
		parts[index] = strings.TrimSpace(parts[index])
	}
	return parts
}

// namumark_middle_block_hidden reports whether the NamuMark translator drops
// a middle block's content during backlink collection. Collection runs with an
// empty parameter map and the default dark-mode setting, so #!if and the
// dark/white blocks resolve deterministically.
func namumark_middle_block_hidden(body string) bool {
	trimmed := strings.TrimSpace(body)
	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasPrefix(lower, "#!syntax"), strings.HasPrefix(lower, "#!html"), strings.HasPrefix(lower, "#!dark"):
		return true
	case strings.HasPrefix(lower, "#!white"):
		return false
	case strings.HasPrefix(lower, "#!if"):
		return !namumark_if_matches(trimmed)
	}
	return false
}

var namumark_if_regex = regexp2.MustCompile(`^\s*([^\s]+)\s*(==|!=)\s*(.*?)\s*$`, regexp2.None)

func namumark_if_matches(data string) bool {
	condition := data
	if newline_index := strings.IndexByte(data, '\n'); newline_index >= 0 {
		condition = data[:newline_index]
	}
	condition = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(condition), "#!if"))
	match, err := namumark_if_regex.FindStringMatch(condition)
	if err != nil || match == nil {
		return false
	}
	expected := strings.Trim(strings.TrimSpace(match.GroupByNumber(3).String()), "\"'")
	// The backlink pass has no renderer parameters, so only "null" can match.
	matches := strings.EqualFold(expected, "null")
	if match.GroupByNumber(2).String() == "!=" {
		matches = !matches
	}
	return matches
}
