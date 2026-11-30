package test

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Setup_moniwiki_import_dir builds a small MoniWiki data/text tree.
func Setup_moniwiki_import_dir(t *testing.T) string {
	t.Helper()

	root := filepath.Join(t.TempDir(), "moniwiki")
	text_dir := filepath.Join(root, "data", "text")
	for _, dir := range []string{text_dir, filepath.Join(text_dir, "틀")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %q: %v", dir, err)
		}
	}

	pages := map[string]string{
		"FrontPage":              "= 첫 문서 =\n\n * 하나\n * 둘\n\n[http://example.com 라벨] 와 `code`\n",
		"TitledPage":             "#title 커스텀 제목\n\n본문 ^위^ 와 [[Include(FrontPage)]]\n",
		"RedirectPage":           "#redirect FrontPage\n",
		filepath.Join("틀", "상자"): "서브 문서 본문\n",
		"InterMap":               "InterMap data\n",
		".hidden":                "숨김\n",
		"Backup~":                "백업\n",
	}
	for name, body := range pages {
		path := filepath.Join(text_dir, name)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write page %q: %v", name, err)
		}
	}

	return text_dir
}

// Test_moniwiki_import_pragma_and_redirect locks the per-page rewriting used by
// the emergency tool import.
func Test_moniwiki_import_pragma_and_redirect(t *testing.T) {
	body, redirect := route.Moniwiki_import_body("#title 제목\n#format monimarkup\n\n본문\n")
	if redirect != "" {
		t.Fatalf("unexpected redirect: %q", redirect)
	}
	if strings.HasPrefix(body, "\n") || strings.Contains(body, "#title") || strings.Contains(body, "#format") {
		t.Fatalf("page instructions not removed: %q", body)
	}
	if body != "본문" {
		t.Fatalf("body = %q, want %q", body, "본문")
	}

	_, redirect = route.Moniwiki_import_body("#redirect 다른문서\n본문\n")
	if redirect != "다른문서" {
		t.Fatalf("redirect = %q, want 다른문서", redirect)
	}

	// A "#" line after the first content line stays page text.
	body, _ = route.Moniwiki_import_body("본문\n#title 같은 줄은 본문\n")
	if !strings.Contains(body, "#title 같은 줄은 본문") {
		t.Fatalf("content line was removed: %q", body)
	}
}

// Test_moniwiki_import_json checks the dry-run JSON mode that the document
// backup import page accepts.
func Test_moniwiki_import_json(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	text_dir := Setup_moniwiki_import_dir(t)
	output_path := filepath.Join(t.TempDir(), "moniwiki-backup.json")

	reader := bufio.NewReader(strings.NewReader(""))
	if err := route.Emergency_import_moniwiki(db, reader, text_dir, output_path); err != nil {
		t.Fatalf("json import: %v", err)
	}

	raw, err := os.ReadFile(output_path)
	if err != nil {
		t.Fatalf("read json: %v", err)
	}

	backup := struct {
		Version   int `json:"version"`
		Documents []struct {
			Title   string `json:"title"`
			Data    string `json:"data"`
			History []struct {
				ID   string `json:"id"`
				Date string `json:"date"`
				IP   string `json:"ip"`
			} `json:"history"`
		} `json:"documents"`
	}{}
	if err := json.Unmarshal(raw, &backup); err != nil || backup.Version != 1 {
		t.Fatalf("backup json invalid: %v %s", err, raw)
	}

	titles := map[string]string{}
	for _, document := range backup.Documents {
		titles[document.Title] = document.Data
		if len(document.History) != 1 || document.History[0].IP != "moniwiki" {
			t.Fatalf("history not recorded for %q: %+v", document.Title, document.History)
		}
	}

	if len(titles) != 4 {
		t.Fatalf("documents = %d (%v), want 4", len(titles), keys(titles))
	}
	if _, exists := titles["InterMap"]; exists {
		t.Fatalf("InterMap must be skipped: %v", keys(titles))
	}
	if _, exists := titles[".hidden"]; exists {
		t.Fatalf("hidden file must be skipped: %v", keys(titles))
	}
	if started := titles["FrontPage"]; !strings.Contains(started, "[[http://example.com|라벨]]") || !strings.Contains(started, "{{{code}}}") {
		t.Fatalf("FrontPage not converted: %q", started)
	}
	if redirect := titles["RedirectPage"]; redirect != "#redirect FrontPage" {
		t.Fatalf("redirect page = %q", redirect)
	}
	if sub := titles["틀/상자"]; sub != "서브 문서 본문" {
		t.Fatalf("sub page = %q", sub)
	}
	if titled := titles["TitledPage"]; strings.Contains(titled, "#title") || !strings.Contains(titled, "^^위^^") || !strings.Contains(titled, "[include(FrontPage)]") {
		t.Fatalf("TitledPage not converted: %q", titled)
	}
}

// Test_moniwiki_import_apply imports the pages into the wiki and checks the
// stored documents, history, and redirect.
func Test_moniwiki_import_apply(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	text_dir := Setup_moniwiki_import_dir(t)
	reader := bufio.NewReader(strings.NewReader(""))
	if err := route.Emergency_import_moniwiki(db, reader, text_dir, ""); err != nil {
		t.Fatalf("import: %v", err)
	}

	for title, want := range map[string]string{
		"FrontPage":    "[[http://example.com|라벨]]",
		"RedirectPage": "#redirect FrontPage",
		"틀/상자":         "서브 문서 본문",
		"TitledPage":   "[include(FrontPage)]",
	} {
		data := ""
		if err := db.QueryRow("select data from data where title = ?", title).Scan(&data); err != nil {
			t.Fatalf("document %q missing: %v", title, err)
		}
		if !strings.Contains(data, want) {
			t.Fatalf("document %q data = %q, want %q", title, data, want)
		}

		var ip string
		if err := db.QueryRow("select ip from history where title = ?", title).Scan(&ip); err != nil {
			t.Fatalf("history for %q missing: %v", title, err)
		}
		if ip != "moniwiki" {
			t.Fatalf("history author for %q = %q", title, ip)
		}
	}

	// Importing again skips existing documents instead of duplicating them.
	if err := route.Emergency_import_moniwiki(db, bufio.NewReader(strings.NewReader("")), text_dir, ""); err != nil {
		t.Fatalf("second import: %v", err)
	}
	count := 0
	if err := db.QueryRow("select count(*) from data where title = 'FrontPage'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate import created %d documents (%v)", count, err)
	}
}

func keys(values map[string]string) []string {
	list := make([]string, 0, len(values))
	for key := range values {
		list = append(list, key)
	}
	return list
}
