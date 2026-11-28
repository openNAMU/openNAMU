package test

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
	"opennamu/route/tool/markup/backlink"
)

// setup_backlink_db creates a full schema plus the documents the collector uses
// for existence checks.
func setup_backlink_db(t *testing.T) *sql.DB {
	t.Helper()

	db_dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(db_dir, 0755); err != nil {
		t.Fatalf("mkdir db dir: %v", err)
	}
	os.Setenv("NAMU_DB", db_dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")

	tool.DB_init()
	db := tool.DB_connect()

	for _, title := range []string{"Existing", "file:pic.png", "category:Cat", "Included", "user:Bob"} {
		if _, err := db.Exec("insert into data (title, data) values (?, 'x')", title); err != nil {
			t.Fatalf("seed %s: %v", title, err)
		}
	}
	return db
}

func collect_backlink_rows(t *testing.T, entries []backlink.Namumark_entry) []string {
	t.Helper()

	rows := []string{}
	for _, entry := range entries {
		rows = append(rows, entry.Target+"|"+entry.Type+"|"+entry.Data)
	}
	sort.Strings(rows)
	return rows
}

func assert_backlink_rows(t *testing.T, entries []backlink.Namumark_entry, want_rows []string) {
	t.Helper()

	got := collect_backlink_rows(t, entries)
	want := append([]string{}, want_rows...)
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	for index := range got {
		if got[index] != want[index] {
			t.Fatalf("rows = %v, want %v", got, want)
		}
	}
}

func Test_Collect_namumark_internal_and_external_links(t *testing.T) {
	db := setup_backlink_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name      string
		input     string
		want_rows []string
		want_link int
	}{
		{
			name:      "existing internal link",
			input:     "[[Existing]]",
			want_rows: []string{"Existing||"},
			want_link: 1,
		},
		{
			name:      "missing internal link records a red link",
			input:     "[[Missing]]",
			want_rows: []string{"Missing||", "Missing|no|"},
			want_link: 1,
		},
		{
			name:      "case differs without the insensitive setting",
			input:     "[[existing]]",
			want_rows: []string{"existing||", "existing|no|"},
			want_link: 1,
		},
		{
			name:      "external link records the host without counting",
			input:     "[[https://Example.COM/path|ext]]",
			want_rows: []string{"example.com|external|"},
			want_link: 0,
		},
		{
			name:      "anchor link records nothing",
			input:     "[[#section|skip]]",
			want_rows: []string{},
			want_link: 0,
		},
		{
			name:      "interwiki link records nothing",
			input:     "[[inter:wikipedia:Test]]",
			want_rows: []string{},
			want_link: 0,
		},
		{
			name:      "relative parent link is resolved against the document path",
			input:     "[[../Sibling]]",
			want_rows: []string{"Doc/Sibling||", "Doc/Sibling|no|"},
			want_link: 1,
		},
		{
			name:      "escaped link is skipped",
			input:     `\[[Escaped]] [[Existing]]`,
			want_rows: []string{"Existing||"},
			want_link: 1,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			entries, link_count, redirect := backlink.Collect_namumark(db, "Doc", test_case.input)
			if redirect {
				t.Fatalf("unexpected redirect flag")
			}
			assert_backlink_rows(t, entries, test_case.want_rows)
			if link_count != test_case.want_link {
				t.Fatalf("link_count = %d, want %d", link_count, test_case.want_link)
			}
		})
	}
}

func Test_Collect_namumark_category_and_file_links(t *testing.T) {
	db := setup_backlink_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name      string
		input     string
		want_rows []string
		want_link int
	}{
		{
			name:      "category",
			input:     "[[분류:Cat]]",
			want_rows: []string{"category:Cat|cat|"},
			want_link: 0,
		},
		{
			name:      "category with display label",
			input:     "[[분류:Cat|display]]",
			want_rows: []string{"category:Cat|cat|", "category:Cat|cat_view|display"},
			want_link: 0,
		},
		{
			name:      "missing category",
			input:     "[[분류:Ghost]]",
			want_rows: []string{"category:Ghost|cat|", "category:Ghost|no|"},
			want_link: 0,
		},
		{
			name:      "blurred category",
			input:     "[[분류:Ghost#blur]]",
			want_rows: []string{"category:Ghost|cat|", "category:Ghost|cat_blur|", "category:Ghost|no|"},
			want_link: 0,
		},
		{
			name:      "existing file",
			input:     "[[file:pic.png]]",
			want_rows: []string{"file:pic.png|file|"},
			want_link: 0,
		},
		{
			name:      "missing file",
			input:     "[[file:gone.png]]",
			want_rows: []string{"file:gone.png|file|", "file:gone.png|no|"},
			want_link: 0,
		},
		{
			name:      "external image records nothing",
			input:     "[[out:https://example.com/i.png]]",
			want_rows: []string{},
			want_link: 0,
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			entries, link_count, _ := backlink.Collect_namumark(db, "Doc", test_case.input)
			assert_backlink_rows(t, entries, test_case.want_rows)
			if link_count != test_case.want_link {
				t.Fatalf("link_count = %d, want %d", link_count, test_case.want_link)
			}
		})
	}
}

func Test_Collect_namumark_redirect_and_include(t *testing.T) {
	db := setup_backlink_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name          string
		input         string
		want_rows     []string
		want_redirect bool
	}{
		{
			name:          "internal redirect",
			input:         "#redirect Existing",
			want_rows:     []string{"Existing|redirect|"},
			want_redirect: true,
		},
		{
			name:          "missing redirect target records a red link",
			input:         "#redirect Missing",
			want_rows:     []string{"Missing|redirect|", "Missing|no|"},
			want_redirect: true,
		},
		{
			name:          "external redirect records the host",
			input:         "#redirect https://example.com/x",
			want_rows:     []string{"example.com|external|"},
			want_redirect: true,
		},
		{
			name:          "pipeless redirect link",
			input:         "#redirect [[Existing|label]]",
			want_rows:     []string{"Existing|redirect|"},
			want_redirect: true,
		},
		{
			name:      "include",
			input:     "[include(Included)]",
			want_rows: []string{"Included|include|"},
		},
		{
			name:      "missing include",
			input:     "[include(GhostDoc)]",
			want_rows: []string{"GhostDoc|include|", "GhostDoc|no|"},
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			entries, _, redirect := backlink.Collect_namumark(db, "Doc", test_case.input)
			if redirect != test_case.want_redirect {
				t.Fatalf("redirect = %v, want %v", redirect, test_case.want_redirect)
			}
			assert_backlink_rows(t, entries, test_case.want_rows)
		})
	}
}

func Test_Collect_namumark_skips_comments_and_code(t *testing.T) {
	db := setup_backlink_db(t)
	defer tool.DB_close(db)

	for _, test_case := range []struct {
		name      string
		input     string
		want_rows []string
	}{
		{
			name:      "comment line",
			input:     "\n## [[Commented]]\n[[Real]]",
			want_rows: []string{"Real||", "Real|no|"},
		},
		{
			name:  "syntax block hides links",
			input: "{{{#!syntax go\n[[InsideCode]]\n}}}",
		},
		{
			name:      "html block hides links",
			input:     "{{{#!html [[RawLink]] }}}",
			want_rows: []string{},
		},
		{
			name:      "dark block hides links in light mode",
			input:     "{{{#!dark [[DarkLink]]}}}",
			want_rows: []string{},
		},
		{
			name:      "if block keeps only the matching branch",
			input:     "{{{#!if a == b\n[[IfYes]]\n}}}{{{#!if a != b\n[[IfNo]]\n}}}",
			want_rows: []string{"IfNo||", "IfNo|no|"},
		},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			entries, _, _ := backlink.Collect_namumark(db, "Doc", "[[Existing]] "+test_case.input)
			want := append([]string{"Existing||"}, test_case.want_rows...)
			assert_backlink_rows(t, entries, want)
		})
	}
}

func Test_Collect_namumark_deduplicates_repeated_targets(t *testing.T) {
	db := setup_backlink_db(t)
	defer tool.DB_close(db)

	entries, link_count, _ := backlink.Collect_namumark(db, "Doc", "[[A]][[A]][[A]]")
	if len(entries) != 2 || link_count != 3 {
		t.Fatalf("entries = %d link_count = %d, want 2 entries and 3 links", len(entries), link_count)
	}
}

func Test_namumark_backlink_collection_persists_and_is_idempotent(t *testing.T) {
	db := setup_backlink_db(t)
	defer tool.DB_close(db)

	doc := "[[Existing]] [[Missing]] [[https://Example.COM/x|e]] [[분류:Cat|label]] [[파일:pic.png]] [[file:gone.png]] [include(Included)]"
	markup.Get_render_direct(db, "Doc", doc, "namumark", "n", "backlink")

	read_rows := func() []string {
		rows, err := db.Query("select title, type, data from back where link = 'Doc' order by type, title, data")
		if err != nil {
			t.Fatalf("query rows: %v", err)
		}
		defer rows.Close()
		result := []string{}
		for rows.Next() {
			var title, kind, data string
			if err := rows.Scan(&title, &kind, &data); err != nil {
				t.Fatalf("scan row: %v", err)
			}
			result = append(result, title+"|"+kind+"|"+data)
		}
		return result
	}

	first := read_rows()
	if len(first) != 10 {
		t.Fatalf("rows = %v, want 10 rows", first)
	}
	var link_count string
	if err := db.QueryRow("select set_data from data_set where doc_name = 'Doc' and set_name = 'link_count'").Scan(&link_count); err != nil {
		t.Fatalf("link_count missing: %v", err)
	}
	if link_count != "2" {
		t.Fatalf("link_count = %q, want 2", link_count)
	}

	markup.Get_render_direct(db, "Doc", doc, "namumark", "n", "backlink")
	second := read_rows()
	if len(second) != len(first) {
		t.Fatalf("second run produced %d rows, want %d", len(second), len(first))
	}
	for index := range first {
		if first[index] != second[index] {
			t.Fatalf("second run rows = %v, want %v", second, first)
		}
	}
}

func Test_namumark_backlink_collection_records_doc_type(t *testing.T) {
	db := setup_backlink_db(t)
	defer tool.DB_close(db)

	markup.Get_render_direct(db, "file:pic.png", "[[Existing]]", "namumark", "n", "backlink")
	var doc_type string
	if err := db.QueryRow("select set_data from data_set where doc_name = 'file:pic.png' and set_name = 'doc_type'").Scan(&doc_type); err != nil {
		t.Fatalf("doc_type missing: %v", err)
	}
	if doc_type != "file" {
		t.Fatalf("doc_type = %q, want file", doc_type)
	}
}

func Test_Collect_namumark_case_insensitive_setting_resolves_stored_title(t *testing.T) {
	db := setup_backlink_db(t)
	defer tool.DB_close(db)

	if _, err := db.Exec("insert into other (name, data) values ('link_case_insensitive', '1')"); err != nil {
		t.Fatalf("enable case-insensitive links: %v", err)
	}

	entries, link_count, _ := backlink.Collect_namumark(db, "Doc", "[[existing]]")
	assert_backlink_rows(t, entries, []string{"Existing||"})
	if link_count != 1 {
		t.Fatalf("link_count = %d, want 1", link_count)
	}
}
