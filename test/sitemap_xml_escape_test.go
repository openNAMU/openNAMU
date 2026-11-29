package test

import (
	"database/sql"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

// Setup_sitemap_xml_db seeds documents whose titles contain XML special
// characters and returns the working directory holding the generated files.
func Setup_sitemap_xml_db(t *testing.T) *sql.DB {
	t.Helper()

	// Make_sitemap writes the sitemap files into the working directory.
	t.Chdir(t.TempDir())

	db_dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(db_dir, 0755); err != nil {
		t.Fatalf("mkdir %q: %v", db_dir, err)
	}

	os.Setenv("NAMU_DB", db_dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")

	tool.DB_init()
	db := tool.DB_connect()

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec("insert into other (name, data, coverage) values ('domain', 'wiki.test', '')")
	for _, title := range []string{
		"AT&T 재구성",
		"Q&A",
		"A<B>C",
		`인용"과'따옴표`,
		"PublicDoc",
	} {
		exec("insert into data (title, data) values (?, 'body')", title)
	}

	return db
}

// Sitemap_xml_parse walks the document and returns the first parse error.
func Sitemap_xml_parse(t *testing.T, data string) error {
	t.Helper()

	decoder := xml.NewDecoder(strings.NewReader(data))
	for {
		if _, err := decoder.Token(); err != nil {
			if err.Error() == "EOF" {
				return nil
			}

			return err
		}
	}
}

// Test_sitemap_escapes_xml_special_characters locks the fix for the generated
// sitemap XML that broke on document titles containing "&".
func Test_sitemap_escapes_xml_special_characters(t *testing.T) {
	db := Setup_sitemap_xml_db(t)
	defer tool.DB_close(db)

	count, total, err := tool.Make_sitemap(db)
	if err != nil {
		t.Fatalf("Make_sitemap: %v", err)
	}
	if count != 1 || total != 5 {
		t.Fatalf("sitemap count=%d total=%d, want 1 and 5", count, total)
	}

	for _, name := range []string{"sitemap.xml", "sitemap_0.xml"} {
		raw, ok := route.Read_sitemap_file(name)
		if !ok {
			t.Fatalf("%s was not written", name)
		}
		if err := Sitemap_xml_parse(t, raw); err != nil {
			t.Fatalf("%s is not valid XML: %v\n%s", name, err, raw)
		}
	}

	part, _ := route.Read_sitemap_file("sitemap_0.xml")
	for _, want := range []string{
		"AT&amp;T",
		"Q&amp;A",
		"A%3CB%3EC",
	} {
		if !strings.Contains(part, want) {
			t.Fatalf("sitemap_0.xml missing %q\n%s", want, part)
		}
	}

	// 이스케이프되지 않은 & 가 다시 들어가면 XML 파싱이 실패해야 한다.
	broken := strings.Replace(part, "AT&amp;T", "AT&T", 1)
	if err := Sitemap_xml_parse(t, broken); err == nil {
		t.Fatalf("expected a parse error for an unescaped &")
	}
}

// Test_sitemap_without_domain_stays_valid covers the relative URL mode used
// when the domain setting is excluded from the sitemap.
func Test_sitemap_without_domain_stays_valid(t *testing.T) {
	db := Setup_sitemap_xml_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into other (name, data, coverage) values ('sitemap_auto_exclude_domain', '1', '')"); err != nil {
		t.Fatalf("seed setting: %v", err)
	}

	if _, _, err := tool.Make_sitemap(db); err != nil {
		t.Fatalf("Make_sitemap: %v", err)
	}

	part, ok := route.Read_sitemap_file("sitemap_0.xml")
	if !ok {
		t.Fatalf("sitemap_0.xml was not written")
	}
	if err := Sitemap_xml_parse(t, part); err != nil {
		t.Fatalf("sitemap_0.xml is not valid XML: %v\n%s", err, part)
	}
	if !strings.Contains(part, "/w/AT&amp;T") {
		t.Fatalf("relative sitemap URL missing: %s", part)
	}
}
