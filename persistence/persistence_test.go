package persistence

import (
	"database/sql"
	"strconv"
	"swiki/model"
	"testing"

	_ "modernc.org/sqlite"
)

func TestNormalizeSyncDate(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "valid", input: "27-12-2026 20:43:52", want: "2026-12-27 20:43:52"},
		{name: "valid with whitespace", input: " 27-12-2026 20:43:52 ", want: "2026-12-27 20:43:52"},
		{name: "empty", input: "", wantErr: true},
		{name: "malformed", input: "2026-12-27 20:43:52", wantErr: true},
		{name: "partial", input: "27-12-2026", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeSyncDate(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tt.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("normalizeSyncDate(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func setupAbbreviationTestDB(t *testing.T) {
	t.Helper()

	originalDB := db
	testDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	testDB.SetMaxOpenConns(1)
	db = testDB

	if _, err := db.Exec("CREATE TABLE abbreviations(id INTEGER PRIMARY KEY, name varchar(100) UNIQUE, description varchar(300))"); err != nil {
		t.Fatalf("create abbreviations table: %v", err)
	}

	abbrMu.Lock()
	abbreviationsInCache = make(map[string][]model.Abbreviation)
	abbrMu.Unlock()

	t.Cleanup(func() {
		testDB.Close()
		db = originalDB
		abbrMu.Lock()
		abbreviationsInCache = make(map[string][]model.Abbreviation)
		abbrMu.Unlock()
	})
}

func TestGetImageFromMissingReturnsNil(t *testing.T) {
	originalDB := db
	testDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	testDB.SetMaxOpenConns(1)
	db = testDB
	t.Cleanup(func() {
		testDB.Close()
		db = originalDB
	})

	if _, err := db.Exec("CREATE TABLE pictures(id varchar(200), image BLOB, created varchar(19), updated varchar(19))"); err != nil {
		t.Fatalf("create pictures table: %v", err)
	}

	if got := GetImageFrom("missing.png"); got != nil {
		t.Fatalf("GetImageFrom(missing.png) = %#v, want nil", got)
	}
}

func TestAbbreviationCacheReloadReplacesMap(t *testing.T) {
	setupAbbreviationTestDB(t)

	id, err := AddAbbreviation(model.Abbreviation{Name: "go", Description: "language"})
	if err != nil {
		t.Fatalf("add abbreviation: %v", err)
	}

	cached, err := GetAbbreviationsForLetter("G")
	if err != nil {
		t.Fatalf("get cached abbreviations: %v", err)
	}
	if len(cached) != 1 || cached[0].Name != "GO" || cached[0].Id != id {
		t.Fatalf("cached after add = %+v, want one GO with id %d", cached, id)
	}

	setAbbreviationInCache()
	setAbbreviationInCache()

	cached, err = GetAbbreviationsForLetter("g")
	if err != nil {
		t.Fatalf("get cached abbreviations after reload: %v", err)
	}
	if len(cached) != 1 {
		t.Fatalf("got %d cached abbreviations after reload, want 1: %+v", len(cached), cached)
	}

	if err := DeleteAbbreviation(strconv.Itoa(id)); err != nil {
		t.Fatalf("delete abbreviation: %v", err)
	}
	cached, err = GetAbbreviationsForLetter("G")
	if err != nil {
		t.Fatalf("get cached abbreviations after delete: %v", err)
	}
	if len(cached) != 0 {
		t.Fatalf("got %d cached abbreviations after delete, want 0: %+v", len(cached), cached)
	}
}
