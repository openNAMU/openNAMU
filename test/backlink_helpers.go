package test

import (
	"database/sql"
	"testing"
)

func Has_backlink(db *sql.DB, link, title string, t *testing.T) bool {
	var c int
	if err := db.QueryRow(
		"select count(*) from back where link = ? and title = ?",
		link, title,
	).Scan(&c); err != nil {
		t.Fatalf("hasBacklink: %v", err)
	}
	return c > 0
}
