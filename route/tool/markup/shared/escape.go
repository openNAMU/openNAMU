// Package shared holds the helpers that the NamuMark and MacroMark renderers
// both use: escaping, HTML sanitising, URLs, files, dates and macro arguments.
package shared

import (
	"database/sql"
	"net/url"
	"regexp"
	"strings"

	"opennamu/route/tool"

	"golang.org/x/net/html"
)

// HTML escaping, URL/style validation and the HTML sanitiser shared by the
// NamuMark and MacroMark renderers.

var namumark_html_dimension_regex = regexp.MustCompile(`^[0-9]+(?:px|%)?$`)

var namumark_html_tags = map[string]bool{
	"a": true, "b": true, "br": true, "code": true, "del": true, "div": true, "em": true,
	"i": true, "iframe": true, "s": true, "span": true, "strong": true,
	"sub": true, "sup": true, "bold": true,
}

var namumark_html_tag_regex = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]*$`)

var namumark_html_blocked_tags = map[string]bool{
	"embed": true, "object": true, "script": true, "style": true,
}

var namumark_html_style_properties = map[string]bool{
	"background":       true,
	"background-color": true,
	"background-image": true,
	"border":           true,
	"border-color":     true,
	"border-radius":    true,
	"border-right":     true,
	"border-top":       true,
	"color":            true,
	"display":          true,
	"float":            true,
	"font-size":        true,
	"font-family":      true,
	"font-style":       true,
	"font-weight":      true,
	"height":           true,
	"image-rendering":  true,
	"line-height":      true,
	"letter-spacing":   true,
	"margin":           true,
	"margin-bottom":    true,
	"margin-left":      true,
	"margin-right":     true,
	"margin-top":       true,
	"max-height":       true,
	"max-width":        true,
	"min-height":       true,
	"min-width":        true,
	"opacity":          true,
	"overflow":         true,
	"padding":          true,
	"padding-bottom":   true,
	"padding-left":     true,
	"padding-right":    true,
	"padding-top":      true,
	"text-align":       true,
	"text-decoration":  true,
	"text-shadow":      true,
	"vertical-align":   true,
	"white-space":      true,
	"width":            true,
	"word-break":       true,
}

func Namumark_html_safe_url(value string, iframe bool) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "//") {
		return ""
	}
	for _, char := range value {
		if char < 0x20 || char == 0x7f {
			return ""
		}
	}

	parsed, err := url.Parse(value)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if iframe {
		if (scheme != "http" && scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
			return ""
		}
		switch strings.ToLower(parsed.Hostname()) {
		case "www.youtube.com", "www.google.com", "play-tv.kakao.com":
			return value
		default:
			return ""
		}
	}

	switch scheme {
	case "", "http", "https", "mailto", "tel":
		if (scheme == "http" || scheme == "https") && parsed.Hostname() == "" {
			return ""
		}
		return value
	default:
		return ""
	}
}

func Namumark_html_safe_style(value string) string {
	style_data := []string{}
	for _, declaration := range strings.Split(value, ";") {
		parts := strings.SplitN(declaration, ":", 2)
		if len(parts) != 2 {
			continue
		}

		property := strings.ToLower(strings.TrimSpace(parts[0]))
		if !namumark_html_style_properties[property] {
			continue
		}
		property_value := strings.TrimSpace(parts[1])
		lower_value := strings.ToLower(property_value)
		if property_value == "" || strings.ContainsAny(property_value, "\r\n") {
			continue
		}
		if namumark_style_value_unsafe(lower_value, true) {
			continue
		}
		style_data = append(style_data, declaration)
	}
	if len(style_data) == 0 {
		return ""
	}

	result := strings.Join(style_data, ";")
	if strings.HasSuffix(value, ";") {
		result += ";"
	}
	return result
}

func Namumark_html_dimension(value string) string {
	value = strings.TrimSpace(value)
	if !namumark_html_dimension_regex.MatchString(value) {
		return ""
	}
	return value
}

func Namumark_html_allowed_tags(db *sql.DB) map[string]bool {
	allowed_tags := map[string]bool{}
	for tag_name := range namumark_html_tags {
		allowed_tags[tag_name] = true
	}
	if db == nil {
		return allowed_tags
	}

	rows := tool.Query_DB(db, "select html from html_filter where kind = 'html'")
	defer rows.Close()
	for rows.Next() {
		tag_name := ""
		if rows.Scan(&tag_name) == nil {
			tag_name = strings.ToLower(strings.TrimSpace(tag_name))
			if !namumark_html_tag_regex.MatchString(tag_name) || namumark_html_blocked_tags[tag_name] {
				continue
			}
			allowed_tags[tag_name] = true
		}
	}
	return allowed_tags
}

func Namumark_sanitize_html_node(node *html.Node, allowed_tags map[string]bool) string {
	if node == nil {
		return ""
	}
	if node.Type == html.TextNode {
		return Namumark_html_escape(node.Data)
	}
	if node.Type != html.ElementNode {
		data := ""
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			data += Namumark_sanitize_html_node(child, allowed_tags)
		}
		return data
	}

	tag_name := strings.ToLower(node.Data)
	if !allowed_tags[tag_name] {
		data := ""
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			data += Namumark_sanitize_html_node(child, allowed_tags)
		}
		return data
	}

	attributes := ""
	if tag_name == "div" || tag_name == "span" {
		for _, attr := range node.Attr {
			if strings.EqualFold(attr.Key, "style") {
				if style := Namumark_html_safe_style(attr.Val); style != "" {
					attributes = ` style="` + Namumark_html_escape(style) + `"`
				}
				break
			}
		}
	} else if tag_name == "a" {
		href := ""
		for _, attr := range node.Attr {
			if strings.EqualFold(attr.Key, "href") {
				href = Namumark_html_safe_url(attr.Val, false)
				break
			}
		}
		attributes = ` class="opennamu_link_out" href="` + Namumark_html_escape(href) + `"`
	} else if tag_name == "iframe" {
		src := ""
		width := ""
		height := ""
		for _, attr := range node.Attr {
			switch strings.ToLower(attr.Key) {
			case "src":
				src = Namumark_html_safe_url(attr.Val, true)
			case "width":
				width = Namumark_html_dimension(attr.Val)
			case "height":
				height = Namumark_html_dimension(attr.Val)
			}
		}
		if src == "" {
			return ""
		}
		attributes = ` src="` + Namumark_html_escape(src) + `"`
		if width != "" {
			attributes += ` width="` + Namumark_html_escape(width) + `"`
		}
		if height != "" {
			attributes += ` height="` + Namumark_html_escape(height) + `"`
		}
		attributes += ` allowfullscreen frameborder="0"`
	}

	data := "<" + tag_name + attributes + ">"
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		data += Namumark_sanitize_html_node(child, allowed_tags)
	}
	return data + "</" + tag_name + ">"
}

func Namumark_sanitize_html(data string, allowed_tags map[string]bool) string {
	nodes, err := html.ParseFragment(strings.NewReader(data), nil)
	if err != nil {
		return Namumark_html_escape(data)
	}

	result := ""
	for _, node := range nodes {
		result += Namumark_sanitize_html_node(node, allowed_tags)
	}
	return result
}

func Namumark_html_escape(data string) string {
	data = strings.ReplaceAll(data, "&", "&amp;")
	data = strings.ReplaceAll(data, "<", "&lt;")
	data = strings.ReplaceAll(data, ">", "&gt;")
	data = strings.ReplaceAll(data, `"`, "&quot;")
	return strings.ReplaceAll(data, "'", "&#x27;")
}

func Namumark_escape_value(data string) string {
	return Namumark_html_escape(tool.HTML_unescape(data))
}

// ---- External link icons and host allow-list helpers. ----

// Namumark_outer_link_data resolves the external-link icon configuration for a
// host. It returns the icon markup, the anchor class, and whether the host is
// configured in html_filter.

// namumark_style_value_unsafe rejects CSS values that can run script or fetch an
// external resource. The strict list also blocks "url" without the parenthesis
// so an escaped or entity-encoded form cannot slip through.
func namumark_style_value_unsafe(lower_value string, strict bool) bool {
	blocked := []string{
		"expression", "javascript", "vbscript", "binding", "behavior", "@import",
		"image-set", "cross-fade", "element(", "paint(", "src(",
	}
	if strict {
		blocked = append(blocked, "url")
	} else {
		blocked = append(blocked, "url(")
	}
	for _, value := range blocked {
		if strings.Contains(lower_value, value) {
			return true
		}
	}
	return false
}
