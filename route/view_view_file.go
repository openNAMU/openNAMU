package route

import (
	"errors"
	"io/fs"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

var view_file_cache_regex = regexp.MustCompile(`\.cache_v[0-9]+$`)

func View_view_file(c *gin.Context) {
	raw_path := strings.TrimPrefix(c.Param("name"), "/")
	if raw_path == "" {
		c.String(http.StatusOK, "")
		return
	}

	dir_name := path.Dir(raw_path)
	file_name := path.Base(raw_path)

	if file_name == "." || file_name == "/" || file_name == ".." {
		c.String(http.StatusOK, "")
		return
	}

	has_cache_version := view_file_cache_regex.MatchString(file_name)
	file_name = view_file_cache_regex.ReplaceAllString(file_name, "")

	re_dots := regexp.MustCompile(`\.{2,}`)
	dir_name = re_dots.ReplaceAllString(dir_name, "")
	dir_name = filepath.ToSlash(filepath.Clean(dir_name))

	if strings.HasPrefix(dir_name, "../") || strings.Contains(dir_name, "/../") {
		c.String(http.StatusBadRequest, "bad path")
		return
	}

	parts := strings.Split(file_name, ".")
	mime_type := "text/plain"
	if len(parts) >= 2 {
		ext := strings.ToLower(parts[len(parts)-1])
		switch ext {
		case "jpeg", "jpg", "gif", "png", "webp", "ico":
			mime_type = "image/" + ext
		case "svg":
			mime_type = "image/svg+xml"
		case "js":
			mime_type = "text/javascript"
		case "txt":
			mime_type = "text/plain"
		default:
			mime_type = "text/" + ext
		}
	}

	final_path := path.Join(dir_name, file_name)
	lower_final_path := strings.ToLower(final_path)

	// A directly requested SCSS/Sass file is compiled; the source is never
	// served. CSS files still take precedence over SCSS siblings.
	if strings.HasSuffix(lower_final_path, ".scss") || strings.HasSuffix(lower_final_path, ".sass") {
		file_data, ok := tool.Scss_cached_css(final_path)
		if !ok {
			c.String(http.StatusOK, "")
			return
		}
		if has_cache_version {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		}
		c.Data(http.StatusOK, "text/css; charset=utf-8", file_data)
		return
	}

	file_data, err := tool.Read_view_file(final_path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if strings.HasSuffix(lower_final_path, ".css") {
				if scss_path, ok := tool.Scss_css_fallback(final_path); ok {
					if scss_data, ok := tool.Scss_cached_css(scss_path); ok {
						file_data = scss_data
						mime_type = "text/css"
						err = nil
					}
				}
			}
			if err != nil {
				c.String(http.StatusOK, "")
				return
			}
		} else {
			c.String(http.StatusInternalServerError, "read error")
			return
		}
	}

	content_type := mime_type
	if strings.HasPrefix(mime_type, "image/") && mime_type != "image/svg+xml" {
		content_type = mime_type
	} else {
		content_type = mime_type + "; charset=utf-8"
	}
	if has_cache_version {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	}

	c.Data(http.StatusOK, content_type, file_data)
}
