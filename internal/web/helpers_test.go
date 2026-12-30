package web

import (
	"database/sql"
	"testing"

	"meetmate/internal/filter"
)

// Campuses are blocked by hand in the database; phase 1 has no admin screen.
func blockCampus(t *testing.T, path, domain string) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE campuses SET status = 'blocked' WHERE domain = ?`, domain); err != nil {
		t.Fatal(err)
	}
}

// words loads the starter lists that ship with the project.
func words(t *testing.T) *filter.Filter {
	f, err := filter.Load("../../config/filter")
	if err != nil {
		t.Fatal(err)
	}
	return f
}
