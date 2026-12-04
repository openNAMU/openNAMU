package route

import (
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

var view_image_file_cache_regex = regexp.MustCompile(`\.cache_v[0-9]+$`)

func Get_image_file_document(db *sql.DB, stored_file_name string) (string, bool) {
	if stored_file_name == "" || filepath.Base(stored_file_name) != stored_file_name || strings.ContainsAny(stored_file_name, `/\\`) {
		return "", false
	}

	rows := tool.Get_file_rows(db)
	defer rows.Close()

	matched_document := ""
	for rows.Next() {
		document_name := ""
		document_type := sql.NullString{}
		if err := rows.Scan(&document_name, &document_type); err != nil {
			continue
		}

		storage_path, valid := File_storage_path("", document_name)
		if !valid || filepath.Base(storage_path) != stored_file_name {
			continue
		}
		if matched_document != "" && matched_document != document_name {
			return "", false
		}
		matched_document = document_name
	}
	if rows.Err() != nil || matched_document == "" {
		return "", false
	}

	return matched_document, true
}

func View_image_file_mime_type(file_name string) string {
	mime_type := "application/octet-stream"
	parts := strings.Split(file_name, ".")
	if len(parts) < 2 {
		return mime_type
	}

	ext := strings.ToLower(parts[len(parts)-1])
	switch ext {
	// Images
	case "jpeg", "jpg":
		mime_type = "image/jpeg"
	case "png":
		mime_type = "image/png"
	case "gif":
		mime_type = "image/gif"
	case "webp":
		mime_type = "image/webp"
	case "bmp":
		mime_type = "image/bmp"
	case "tif", "tiff":
		mime_type = "image/tiff"
	case "ico":
		mime_type = "image/x-icon"
	case "svg":
		mime_type = "image/svg+xml"
	case "avif":
		mime_type = "image/avif"
	case "heic":
		mime_type = "image/heic"

	// Video
	case "mp4", "m4v":
		mime_type = "video/mp4"
	case "webm":
		mime_type = "video/webm"
	case "mkv":
		mime_type = "video/x-matroska"
	case "mov":
		mime_type = "video/quicktime"
	case "avi":
		mime_type = "video/x-msvideo"
	case "mpeg", "mpg":
		mime_type = "video/mpeg"
	case "ts":
		mime_type = "video/mp2t"
	case "3gp":
		mime_type = "video/3gpp"
	case "3g2":
		mime_type = "video/3gpp2"

	// Audio
	case "mp3":
		mime_type = "audio/mpeg"
	case "wav":
		mime_type = "audio/wav"
	case "flac":
		mime_type = "audio/flac"
	case "aac":
		mime_type = "audio/aac"
	case "m4a":
		mime_type = "audio/mp4"
	case "ogg", "oga":
		mime_type = "audio/ogg"
	case "opus":
		mime_type = "audio/opus"
	case "amr":
		mime_type = "audio/amr"
	case "weba":
		mime_type = "audio/webm"

	// Docs / text / code
	case "txt":
		mime_type = "text/plain; charset=utf-8"
	case "html", "htm":
		mime_type = "text/html; charset=utf-8"
	case "css":
		mime_type = "text/css; charset=utf-8"
	case "csv":
		mime_type = "text/csv; charset=utf-8"
	case "tsv":
		mime_type = "text/tab-separated-values; charset=utf-8"
	case "js":
		mime_type = "application/javascript; charset=utf-8"
	case "json":
		mime_type = "application/json"
	case "xml":
		mime_type = "application/xml"
	case "pdf":
		mime_type = "application/pdf"
	case "wasm":
		mime_type = "application/wasm"

	// Fonts
	case "woff":
		mime_type = "font/woff"
	case "woff2":
		mime_type = "font/woff2"
	case "ttf":
		mime_type = "font/ttf"
	case "otf":
		mime_type = "font/otf"
	case "eot":
		mime_type = "application/vnd.ms-fontobject"

	// Archives / binaries
	case "zip":
		mime_type = "application/zip"
	case "7z":
		mime_type = "application/x-7z-compressed"
	case "rar":
		mime_type = "application/vnd.rar"
	case "tar":
		mime_type = "application/x-tar"
	case "gz":
		mime_type = "application/gzip"
	case "bz2":
		mime_type = "application/x-bzip2"
	case "xz":
		mime_type = "application/x-xz"
	case "zst":
		mime_type = "application/zstd"
	}
	return mime_type
}

func View_view_image_file(c *gin.Context) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	c.Header("X-Content-Type-Options", "nosniff")
	config := tool.Config{
		IP:      tool.Get_IP(c),
		Cookies: tool.Get_Cookies(c),
		Session: tool.Get_session(c),
	}
	if !tool.Check_permission(db, "image_view", config.IP) {
		c.Data(http.StatusForbidden, "text/html; charset=utf-8", []byte(tool.Get_error_page(db, config, "auth")))
		return
	}

	raw_path := strings.TrimPrefix(c.Param("name"), "/")
	if raw_path == "" {
		c.String(http.StatusOK, "")
		return
	}

	raw_path = strings.ReplaceAll(raw_path, "\\", "/")
	file_name := path.Base(raw_path)

	if file_name == "." || file_name == ".." || file_name == "/" || strings.ContainsAny(file_name, `/\`) {
		c.String(http.StatusBadRequest, "")
		return
	}

	has_cache_version := view_image_file_cache_regex.MatchString(file_name)
	file_name = view_image_file_cache_regex.ReplaceAllString(file_name, "")
	if file_name == "" || file_name == "." || file_name == ".." || file_name == "/" || strings.ContainsAny(file_name, `/\\`) {
		c.String(http.StatusBadRequest, "")
		return
	}

	document_name, found := Get_image_file_document(db, file_name)
	if !found {
		Image_file_error(c, http.StatusNotFound, "")
		return
	}
	if !tool.Check_acl(db, document_name, "", "render", config.IP) {
		Image_file_error(c, http.StatusForbidden, "")
		return
	}

	mime_type := View_image_file_mime_type(file_name)

	is_inline := mime_type == "application/pdf" || (strings.HasPrefix(mime_type, "image/") && mime_type != "image/svg+xml") || strings.HasPrefix(mime_type, "video/") || strings.HasPrefix(mime_type, "audio/")
	if is_inline {
		c.Header("Content-Type", mime_type)
	} else {
		if mime_type == "image/svg+xml" {
			c.Header("Content-Type", mime_type)
		} else {
			c.Header("Content-Type", "application/octet-stream")
		}
		content_disposition := mime.FormatMediaType("attachment", map[string]string{"filename": file_name})
		if content_disposition != "" {
			c.Header("Content-Disposition", content_disposition)
		}
	}

	if tool.File_blob_available(db) {
		blob_reader, open_err := tool.File_blob_open(db, document_name)
		if open_err != nil {
			if errors.Is(open_err, sql.ErrNoRows) {
				// DB 저장 모드로 바꾸기 전에 저장된 로컬 파일은 그대로 제공한다.
				if local_path, found := File_local_path(db, document_name); found {
					Image_file_set_cache(c, has_cache_version)
					c.File(local_path)
					return
				}

				Image_file_error(c, http.StatusNotFound, "")
				return
			}

			Image_file_error(c, http.StatusInternalServerError, "read error")
			return
		}
		defer blob_reader.Close()

		Image_file_set_cache(c, has_cache_version)
		c.Header("ETag", `"`+blob_reader.Etag()+`"`)
		http.ServeContent(c.Writer, c.Request, file_name, time.Time{}, blob_reader)
		return
	}

	final_path := filepath.Join(tool.Get_file_main_dir(db), file_name)
	file_info, err := os.Stat(final_path)
	if err != nil {
		if os.IsNotExist(err) {
			// 로컬로 되돌린 뒤에도 DB에 남아 있는 파일은 계속 제공한다.
			blob_reader, open_err := tool.File_blob_open(db, document_name)
			if open_err == nil {
				defer blob_reader.Close()

				Image_file_set_cache(c, has_cache_version)
				c.Header("ETag", `"`+blob_reader.Etag()+`"`)
				http.ServeContent(c.Writer, c.Request, file_name, time.Time{}, blob_reader)
				return
			}

			Image_file_error(c, http.StatusNotFound, "")
			return
		}

		Image_file_error(c, http.StatusInternalServerError, "read error")
		return
	}
	if file_info.IsDir() {
		Image_file_error(c, http.StatusNotFound, "")
		return
	}

	Image_file_set_cache(c, has_cache_version)
	c.File(final_path)
}

func Image_file_set_cache(c *gin.Context, has_cache_version bool) {
	if has_cache_version {
		c.Header("Cache-Control", "private, max-age=31536000, immutable")
	}
}

func Image_file_error(c *gin.Context, status int, body string) {
	c.Header("Cache-Control", "no-store")
	if body == "" {
		c.Status(status)
		return
	}
	c.String(status, body)
}
