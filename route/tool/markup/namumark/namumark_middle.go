package namumark

import (
	"regexp"
	"strings"

	"opennamu/route/tool/markup/shared"
)

// NamuMark-only middle (inline styling) helpers: list fragment source, the
// colour/size style parsers, and the backlink entry point.

var namumark_list_regex = regexp.MustCompile(`^([ \t]*)(\*|(?:1|a|A|i|I)\.(?:#[0-9]+)?)[ \t]*(.*)$`)

var namumark_if_regex = regexp.MustCompile(`^\s*([^\s]+)\s*(==|!=)\s*(.*?)\s*$`)

func Namumark_middle_color_style(name string, body string, darkmode string) (string, string, bool) {
	color_parts, background, style_body, ok := shared.Namumark_middle_color_parts(name, body)
	if !ok {
		return "", body, false
	}
	property := "color"
	if background {
		property = "background-color"
	}
	return property + ":" + shared.Namumark_dark_mode_value(color_parts, darkmode), style_body, true
}

func Namumark_middle_size_style(name string, body string) (string, string, bool) {
	sizes := map[string]string{
		"+5": "200", "+4": "180", "+3": "160", "+2": "140", "+1": "120",
		"-1": "90", "-2": "80", "-3": "70", "-4": "60", "-5": "50",
	}
	size, ok := sizes[name]
	if !ok {
		return "", body, false
	}
	return "font-size:" + size + "%", strings.TrimLeft(body, " \t\n"), true
}

type namumark_list_line struct {
	depth int
	body  string
}

// Namumark_list_fragment_source converts flat NamuMark list lines with their
// nesting depths into nested MacroMark list source. Ordered lists use the raw
// attribute because NamuMark bakes the item numbers into the line bodies.

func Namumark_list_fragment_source(list_name string, raw bool, items []namumark_list_line) string {
	type open_tag struct {
		name  string
		depth int
	}
	level_close := ")]"
	if raw {
		level_close = ",prenumbered=true)]"
	}
	close_tag := func(tag open_tag) string {
		if tag.name == list_name {
			return level_close
		}
		return ")]"
	}
	source := "[" + list_name + "("
	open_tags := []open_tag{{list_name, 0}}
	for _, item := range items {
		target_depth := item.depth
		if target_depth > 0 {
			target_depth--
		}
		for len(open_tags) > 0 {
			top := open_tags[len(open_tags)-1]
			if top.name == "li" {
				if top.depth == target_depth {
					source += ")]"
					open_tags = open_tags[:len(open_tags)-1]
					break
				}
				if top.depth > target_depth {
					source += ")]"
					open_tags = open_tags[:len(open_tags)-1]
					continue
				}
			} else if top.depth == target_depth {
				break
			} else if top.depth < target_depth {
				source += "[" + list_name + "("
				open_tags = append(open_tags, open_tag{list_name, top.depth + 1})
				continue
			}
			source += close_tag(top)
			open_tags = open_tags[:len(open_tags)-1]
		}
		// item.body is already MacroMark source: literal text escaped itself and
		// nested macros must stay expandable, so only argument commas need
		// protection here.
		source += "[li(" + namu_ast_escape_argument_commas(item.body)
		open_tags = append(open_tags, open_tag{"li", target_depth})
	}
	if len(open_tags) == 1 {
		return ""
	}
	for len(open_tags) > 0 {
		source += close_tag(open_tags[len(open_tags)-1])
		open_tags = open_tags[:len(open_tags)-1]
	}
	return source
}
