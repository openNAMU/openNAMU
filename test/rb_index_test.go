package test

import (
	"testing"

	"opennamu/route/tool"
)

// Test_DB_create_index_rb_band_ongoing locks the rb (band, ongoing) index that
// keeps ban/auth checks from scanning the whole rb history table. Existing
// installs get the index on the next startup because DB_create_index ignores
// duplicate-index errors.
func Test_DB_create_index_rb_band_ongoing(t *testing.T) {
	db := Setup_rss_db(t, false)
	defer tool.DB_close(db)

	name := ""
	if err := db.QueryRow("select name from sqlite_master where type = 'index' and name = 'rb_band_ongoing_index'").Scan(&name); err != nil {
		t.Fatalf("rb_band_ongoing_index was not created: %v", err)
	}
	if name != "rb_band_ongoing_index" {
		t.Fatalf("index name = %q, want rb_band_ongoing_index", name)
	}
}
