package shared

import (
	"database/sql"
	"net/url"
	"regexp"
	"strings"

	"opennamu/route/tool"
	backlink_parser "opennamu/route/tool/markup/backlink"
)

// File (image/media) rendering options and HTML.

func Namumark_file_option_value(value string) string {
	value = tool.HTML_unescape(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, ";", "")
	value = strings.ReplaceAll(value, "{", "")
	value = strings.ReplaceAll(value, "}", "")
	value = strings.ReplaceAll(value, "\"", "")
	value = strings.ReplaceAll(value, "'", "")
	return value
}

func Namumark_file_px(value string) string {
	value = Namumark_file_option_value(value)
	if regexp.MustCompile(`^[0-9]+$`).MatchString(value) {
		return value + "px"
	}
	return value
}

func Namumark_file_options(raw string, default_alt string) (string, string, string) {
	raw = tool.HTML_unescape(raw)
	alt := default_alt
	style := ""
	theme := ""
	for _, item := range strings.Split(raw, "&") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "=", 2)
		if len(parts) != 2 {
			if alt == default_alt {
				alt = item
			}
			continue
		}

		name := strings.ToLower(strings.TrimSpace(parts[0]))
		value := strings.TrimSpace(parts[1])
		switch name {
		case "alt", "title":
			alt = value
		case "width":
			style += "width:" + Namumark_file_px(value) + ";"
		case "height":
			style += "height:" + Namumark_file_px(value) + ";"
		case "align":
			if value == "left" || value == "right" {
				style += "float:" + value + ";"
			} else if value == "center" {
				style += "display:block;margin-left:auto;margin-right:auto;"
			}
		case "bgcolor":
			style += "background:" + Namumark_file_option_value(value) + ";"
		case "theme":
			value = strings.ToLower(strings.TrimSpace(value))
			if value == "dark" || value == "light" {
				theme = value
			}
		case "border-radius":
			style += "border-radius:" + Namumark_file_px(value) + ";"
		case "rendering":
			if value == "pixelated" {
				style += "image-rendering:pixelated;"
			}
		}
	}
	return alt, style, theme
}

type Namumark_file_render_options struct {
	Db       *sql.DB
	Doc_name string
	Target   string
	Label    string
	VideoSet string
	Darkmode string
}

// Namumark_file_theme_visible reports whether a light/dark themed file is
// visible under the current dark-mode setting.

func Namumark_file_theme_visible(theme string, darkmode string) bool {
	if theme == "" {
		return true
	}
	if darkmode == "" || darkmode == "default" {
		darkmode = "0"
	}
	return (theme == "dark" && darkmode == "1") || (theme == "light" && darkmode != "1")
}

// Namumark_external_image_allowed applies the external_image html_filter
// allowlist. An empty allowlist permits every external image.

func Namumark_external_image_allowed(db *sql.DB, target string) bool {
	if db == nil {
		return true
	}

	parsed, err := url.Parse(target)
	if err != nil || parsed.Hostname() == "" {
		return false
	}

	var domain_count int
	if !tool.QueryRow_DB(db, "select count(*) from html_filter where kind = 'external_image'", []any{&domain_count}) || domain_count == 0 {
		return true
	}

	domain := ""
	return tool.QueryRow_DB(db, "select html from html_filter where kind = 'external_image' and html = ? limit 1", []any{&domain}, strings.ToLower(parsed.Hostname()))
}

// Namumark_file_html renders a NamuMark file or external image reference. It
// performs no backlink collection; callers own that responsibility.

func Namumark_file_html(options Namumark_file_render_options) string {
	target := options.Target
	label := options.Label

	lower_target := strings.ToLower(target)
	external := strings.HasPrefix(lower_target, "out:") || strings.HasPrefix(lower_target, "외부:")
	file_name := target
	if external {
		file_name = target[strings.Index(target, ":")+1:]
	}
	if !external {
		if colon_index := strings.Index(file_name, ":"); colon_index >= 0 {
			prefix := strings.ToLower(file_name[:colon_index])
			if prefix == "file" || prefix == "파일" {
				file_name = file_name[colon_index+1:]
			}
		}
	}
	file_name = tool.HTML_unescape(strings.TrimSpace(file_name))
	if file_name == "" {
		return ""
	}

	_, style, theme := Namumark_file_options_parse(label, file_name)
	alt := strings.TrimSpace(target)
	if external {
		if !Namumark_file_theme_visible(theme, options.Darkmode) {
			return ""
		}
		if !strings.HasPrefix(strings.ToLower(file_name), "http://") && !strings.HasPrefix(strings.ToLower(file_name), "https://") {
			return Namumark_html_escape(alt)
		}
		if !Namumark_external_image_allowed(options.Db, file_name) {
			return Namumark_html_escape(alt)
		}
		image := `<img style="` + Namumark_html_escape(style) + `" alt="` + Namumark_html_escape(alt) + `" src="` + Namumark_html_escape(file_name) + `">`
		return `<a title="` + Namumark_html_escape(alt) + `" href="` + Namumark_html_escape(file_name) + `">` + image + `</a>`
	}

	file_target := "file:" + file_name
	extension := "jpg"
	base_name := file_name
	if dot_index := strings.LastIndex(file_name, "."); dot_index > 0 && dot_index < len(file_name)-1 {
		base_name = file_name[:dot_index]
		extension = strings.ToLower(file_name[dot_index+1:])
	}
	actual, exists := backlink_parser.Find_namumark_document(options.Db, file_target)
	if exists {
		file_target = actual
	}
	if !exists {
		return `<a class="opennamu_not_exist_link" title="` + Namumark_html_escape(alt) + `" href="/upload/` + Namumark_url_parser(base_name) + `">(` + Namumark_html_escape(alt) + `)</a>`
	}
	if !Namumark_file_theme_visible(theme, options.Darkmode) {
		return ""
	}

	storage_name := tool.File_name_to_dir(base_name, extension)
	rev := "1"
	tool.QueryRow_DB(options.Db, "select id from history where title = ? order by date desc limit 1", []any{&rev}, file_target)
	image_url := "/image/" + Namumark_url_parser(storage_name) + ".cache_v" + Namumark_url_parser(rev)
	file_url := "/w/file:" + Namumark_url_parser(file_name)
	if tool.Is_audio_extension(extension) {
		return `<audio controls title="` + Namumark_html_escape(alt) + `" style="` + Namumark_html_escape(style) + `" src="` + Namumark_html_escape(image_url) + `"></audio>`
	}
	if tool.Is_video_extension(extension) {
		video_set := options.VideoSet
		if video_set == "off" {
			return ""
		}
		if video_set == "click" {
			return `<a title="` + Namumark_html_escape(alt) + `" href="` + Namumark_html_escape(file_url) + `">` + Namumark_html_escape(file_name) + `</a>`
		}
		preload := "metadata"
		if video_set == "new_click" {
			preload = "none"
		}
		return `<video controls preload="` + preload + `" title="` + Namumark_html_escape(alt) + `" style="` + Namumark_html_escape(style) + `" src="` + Namumark_html_escape(image_url) + `"></video>`
	}
	image := `<img style="` + Namumark_html_escape(style) + `" alt="` + Namumark_html_escape(alt) + `" src="` + Namumark_html_escape(image_url) + `">`
	return `<a title="` + Namumark_html_escape(alt) + `" href="` + Namumark_html_escape(file_url) + `">` + image + `</a>`
}

// Namumark_file_options_parse splits the NamuMark file option string used in the
// label position (& separated key=value pairs). It mirrors the translator option
// parser so both rendering paths accept exactly the same options.

func Namumark_file_options_parse(raw string, default_alt string) (string, string, string) {
	raw = tool.HTML_unescape(raw)
	alt := default_alt
	style := ""
	theme := ""
	for _, item := range strings.Split(raw, "&") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "=", 2)
		if len(parts) != 2 {
			if alt == default_alt {
				alt = item
			}
			continue
		}

		name := strings.ToLower(strings.TrimSpace(parts[0]))
		value := strings.TrimSpace(parts[1])
		switch name {
		case "alt", "title":
			alt = value
		case "width":
			style += "width:" + Namumark_file_px(value) + ";"
		case "height":
			style += "height:" + Namumark_file_px(value) + ";"
		case "align":
			if value == "left" || value == "right" {
				style += "float:" + value + ";"
			} else if value == "center" {
				style += "display:block;margin-left:auto;margin-right:auto;"
			}
		case "bgcolor":
			style += "background:" + Namumark_file_option_value(value) + ";"
		case "theme":
			value = strings.ToLower(strings.TrimSpace(value))
			if value == "dark" || value == "light" {
				theme = value
			}
		case "border-radius":
			style += "border-radius:" + Namumark_file_px(value) + ";"
		case "rendering":
			if value == "pixelated" {
				style += "image-rendering:pixelated;"
			}
		}
	}
	return alt, style, theme
}

// Find_namumark_document_db resolves a document title to the stored title.
