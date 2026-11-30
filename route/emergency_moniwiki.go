package route

import (
	"bufio"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"opennamu/route/tool/markup"
)

// moniwiki_import_skip keeps MoniWiki configuration files out of the wiki.
var moniwiki_import_skip = map[string]bool{
	"InterMap":  true,
	"InterWiki": true,
}

// moniwiki_import_pragma lists the page instructions MoniWiki reads at the very
// top of a page. They have no NamuMark equivalent, so they are stripped.
var moniwiki_import_pragma = []string{
	"#title", "#action", "#notitle", "#keywords", "#noindex", "#format",
	"#filter", "#postfilter", "#twinpages", "#notwins", "#nocomment",
	"#comment", "#language", "#camelcase", "#nocamelcase", "#cache",
	"#nocache", "#alias", "#linenum", "#nolinenum", "#pragma",
}

// Emergency_import_moniwiki imports a MoniWiki data directory. Each page is
// converted from MoniMark to NamuMark and stored through the document backup
// import path, so history, backlinks, and the search index are handled in one
// place. When output_path is given the backup JSON is written instead.
func Emergency_import_moniwiki(db *sql.DB, reader *bufio.Reader, source_path string, output_path string) error {
	text_dir := strings.TrimSpace(source_path)
	if text_dir == "" {
		text_dir = Emergency_input(reader, "MoniWiki data/text path (EX : ./moniwiki/data/text) : ")
	}
	text_dir = filepath.Clean(text_dir)
	info, err := os.Stat(text_dir)
	if err != nil {
		return fmt.Errorf("moniwiki path: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("moniwiki path %q is not a directory", text_dir)
	}

	backup := document_backup_file{Version: 1, Documents: []document_backup_document{}}
	page_count := 0

	err = filepath.WalkDir(text_dir, func(path string, entry fs.DirEntry, walk_err error) error {
		if walk_err != nil {
			return walk_err
		}
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") && path != text_dir {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") || strings.HasSuffix(entry.Name(), "~") {
			return nil
		}

		relative, rel_err := filepath.Rel(text_dir, path)
		if rel_err != nil {
			return rel_err
		}
		title := strings.ReplaceAll(relative, string(filepath.Separator), "/")
		if moniwiki_import_skip[title] {
			return nil
		}

		raw, read_err := os.ReadFile(path)
		if read_err != nil {
			return read_err
		}
		body, redirect := Moniwiki_import_body(string(raw))
		if redirect == "" {
			body = markup.Monimark(body)
		} else {
			body = "#redirect " + redirect
		}

		date := time.Now().Format("2006-01-02 15:04:05")
		if file_info, stat_err := entry.Info(); stat_err == nil {
			date = file_info.ModTime().Format("2006-01-02 15:04:05")
		}

		backup.Documents = append(backup.Documents, document_backup_document{
			Title: title,
			Data:  body,
			Type:  "",
			History: []document_backup_history{{
				ID:     "1",
				Data:   body,
				Date:   date,
				IP:     "moniwiki",
				Send:   "MoniWiki import",
				Length: "",
				Hide:   "",
				Type:   "",
			}},
		})
		page_count++

		return nil
	})
	if err != nil {
		return err
	}

	if output_path != "" {
		return Document_backup_write_json(output_path, backup)
	}

	result := Document_backup_apply(db, backup)
	if response, _ := result["response"].(string); response != "ok" {
		return fmt.Errorf("import failed: %v", result)
	}

	imported, _ := result["imported"].(int)
	skipped, _ := result["skipped"].(int)
	fmt.Printf("MoniWiki import: pages=%d imported=%d skipped=%d\n", page_count, imported, skipped)

	return nil
}

// Moniwiki_import_body removes the page instructions at the top of a MoniWiki
// page and returns the body plus a redirect target when the page is a redirect.
func Moniwiki_import_body(raw string) (string, string) {
	raw = strings.TrimPrefix(raw, "\ufeff")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")

	lines := strings.Split(raw, "\n")
	index := 0
	redirect := ""
	for index < len(lines) {
		trimmed := strings.TrimSpace(lines[index])
		lower := strings.ToLower(trimmed)

		if strings.HasPrefix(lower, "#redirect") {
			target := strings.TrimSpace(trimmed[len("#redirect"):])
			target = strings.Trim(target, "[]")
			target = strings.TrimSpace(strings.TrimPrefix(target, ":"))
			redirect = target
			index++
			continue
		}

		matched := false
		for _, pragma := range moniwiki_import_pragma {
			if strings.HasPrefix(lower, pragma) && (len(lower) == len(pragma) || lower[len(pragma)] == ' ' || lower[len(pragma)] == '\t') {
				matched = true
				break
			}
		}
		if !matched {
			break
		}
		index++
	}

	body := strings.TrimRight(strings.Join(lines[index:], "\n"), "\n")
	body = strings.TrimLeft(body, "\n")

	return body, redirect
}
