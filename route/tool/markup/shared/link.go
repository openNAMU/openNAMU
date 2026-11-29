package shared

import (
	"database/sql"
	"net/url"
	"regexp"
	"strings"

	"opennamu/route/tool"
	backlink_parser "opennamu/route/tool/markup/backlink"
)

// Link target helpers and the HTML fragments the translators delegate to.

func Namumark_split_anchor(target string) (string, string) {
	hash_index := strings.LastIndex(target, "#")
	if hash_index < 0 || hash_index == len(target)-1 {
		return target, ""
	}

	anchor := strings.TrimSpace(target[hash_index+1:])
	if anchor == "" {
		return target[:hash_index], ""
	}
	return target[:hash_index], "#" + Namumark_url_parser(anchor)
}

// Namumark_normalize_target normalizes a NamuMark link target for a document name.
// Slash-token restoration stays in the NamuMark translator because it owns
// that token state.

func Namumark_normalize_target(doc_name string, target string) string {
	return backlink_parser.Normalize_namumark_target(doc_name, target)
}

// Namumark_find_document resolves a document title honoring the case-insensitive
// link setting without any renderer cache.

func Namumark_find_document(db *sql.DB, name string) (string, bool) {
	return backlink_parser.Find_namumark_document(db, name)
}

func Namumark_is_external_link(target string) bool {
	target_lower := strings.ToLower(strings.TrimSpace(target))
	return strings.HasPrefix(target_lower, "http://") ||
		strings.HasPrefix(target_lower, "https://")
}

func Namumark_is_interwiki_link(target string) bool {
	parts := strings.SplitN(target, ":", 3)
	return len(parts) == 3 && (strings.EqualFold(parts[0], "inter") || strings.EqualFold(parts[0], "인터"))
}

func Namumark_url_parser(data string) string {
	if strings.HasPrefix(data, ".") {
		data = "\\" + data
	}
	return strings.ReplaceAll(url.QueryEscape(data), "+", "%20")
}

func Namumark_outer_link_data(db *sql.DB, target string, label string) (string, string, bool) {
	if db == nil {
		return "", "", false
	}
	parsed, err := url.Parse(target)
	if err != nil || parsed.Host == "" {
		return "", "", false
	}

	domain := strings.ToLower(parsed.Host)
	link_name := ""
	icon := ""
	if !tool.QueryRow_DB(db, "select html, plus_t from html_filter where kind = 'outer_link' and plus = ?", []any{&link_name, &icon}, domain) {
		return "", "", false
	}

	if icon == "" {
		return Namumark_escape_value(link_name + ":"), "opennamu_link_inter", true
	}
	if strings.ContainsAny(icon, "<>") {
		return icon, "opennamu_link_inter", true
	}
	if strings.Contains(label, `"`+icon+`"`) {
		return "", "opennamu_link_inter", true
	}
	return `<img src="` + Namumark_html_escape(icon) + `">`, "opennamu_link_inter", true
}

// Namumark_interwiki_link builds the interwiki URL for an `inter:name:page`
// target using the html_filter configuration.

func Namumark_interwiki_link(db *sql.DB, name string, page string, anchor string) (string, bool) {
	if db == nil {
		return "", false
	}
	plus := ""
	icon := ""
	if !tool.QueryRow_DB(db, "select plus, plus_t from html_filter where kind = 'inter_wiki' and html = ?", []any{&plus, &icon}, name) {
		return "", false
	}

	link := plus + Namumark_url_parser(page) + anchor
	inter_sub_mode := ""
	tool.QueryRow_DB(db, "select plus_t from html_filter where kind = 'inter_wiki_sub' and html = ?", []any{&inter_sub_mode}, name)
	if inter_sub_mode == "under_bar" {
		link = strings.ReplaceAll(link, "%20", "_")
	}
	return link, true
}

// ---- HTML fragment builders the translator delegates to. ----

// This file holds the HTML fragment builders the NamuMark translator delegates
// to, so output construction stays on the MacroMark side.

// Macromark_simple_link_html builds a plain anchor with an optional class.

func Macromark_simple_link_html(href string, label string, class_name string) string {
	class_attribute := ""
	if class_name != "" {
		class_attribute = ` class="` + Namumark_html_escape(class_name) + `"`
	}
	return `<a` + class_attribute + ` href="` + Namumark_html_escape(href) + `">` + Namumark_escape_value(label) + `</a>`
}

// Macromark_icon_image_html builds the configured external-link icon image.

func Macromark_icon_image_html(icon string) string {
	return `<img src="` + Namumark_html_escape(icon) + `">`
}

// Macromark_footnote_reference_html builds a footnote reference for the given
// skin mode (default, spread/popup, popover).

func Macromark_footnote_reference_html(mode string, title string, label string, ref_id string, footnote_id string) string {
	switch mode {
	case "spread", "popup":
		return `<sup><a title="` + title + `" id="` + ref_id + `" href="javascript:void(0);">(` + label + `)</a></sup><span class="opennamu_spead_footnote" id="` + ref_id + `_load" style="display: none;"></span>`
	case "popover":
		return `<span id="` + ref_id + `_over" onclick="opennamu_do_footnote_popover('` + ref_id + `', '` + footnote_id + `', undefined, 'open');"><sup><a title="` + title + `" id="` + ref_id + `" href="javascript:void(0);">(` + label + `)</a></sup><span class="opennamu_popup_footnote" id="` + ref_id + `_load" style="display: none;"></span></span>`
	default:
		return `<sup><a title="` + title + `" id="` + ref_id + `" href="#` + footnote_id + `">(` + label + `)</a></sup>`
	}
}

const (
	Macromark_late_block_start = "<opennamu_late_block_7d21>"
	Macromark_late_block_end   = "</opennamu_late_block_7d21>"
)

// Rendered label markers let the renderer sanitize translator-generated label
// markup while still escaping raw HTML that the user typed.

const (
	Macromark_rendered_label_start = "\x01"
	Macromark_rendered_label_end   = "\x02"
)

// Namumark_mark_rendered_label wraps translator-rendered label HTML.

func Namumark_mark_rendered_label(label string) string {
	if !strings.Contains(label, "<") {
		return label
	}
	// A label cannot hold another link, so nested anchors collapse to their text
	// like the NamuMark renderer did.
	label = namumark_nested_anchor_regex.ReplaceAllString(label, "")
	return Macromark_rendered_label_start + label + Macromark_rendered_label_end
}

var namumark_nested_anchor_regex = regexp.MustCompile(`</?a(?:\s[^>]*)?>`)

// Namumark_file_options configures NamuMark file rendering. Both the translator
// and the MacroMark file macros use it so the output stays identical.

func Find_namumark_document_db(db *sql.DB, name string) (string, bool) {
	return backlink_parser.Find_namumark_document(db, name)
}

// Namumark_language_regex accepts the language names used by #!syntax.

// Namumark_wiki_tag_allowed reports whether a #!wiki tag may replace the default
// div. Only container tags are accepted so a document cannot inject arbitrary
// elements.
func Namumark_wiki_tag_allowed(tag string) bool {
	switch strings.ToLower(strings.TrimSpace(tag)) {
	case "div", "span", "section", "article", "aside", "header", "footer", "main", "figure", "figcaption":
		return true
	}
	return false
}
