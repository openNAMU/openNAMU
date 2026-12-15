package test

import (
	"database/sql"
	"testing"
)

// hasBacklink reports whether the back table holds a row for the given link
// whose title matches the given title. On SQLite the test DB's BINARY collation
// makes the comparison byte-exact.
func hasBacklink(db *sql.DB, link, title string, t *testing.T) bool {
	var c int
	if err := db.QueryRow(
		"select count(*) from back where link = ? and title = ?",
		link, title,
	).Scan(&c); err != nil {
		t.Fatalf("hasBacklink: %v", err)
	}
	return c > 0
}
