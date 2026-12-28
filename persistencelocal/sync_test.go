package persistencelocal

import (
	"database/sql"
	"swiki/model"
	"testing"
)

func newTestSyncTx(t *testing.T) *syncTx {
	t.Helper()

	testDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	testDB.SetMaxOpenConns(1)
	t.Cleanup(func() { testDB.Close() })

	tx, err := testDB.Begin()
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	t.Cleanup(func() { tx.Rollback() })

	if err := resetLocalTables(tx); err != nil {
		t.Fatalf("reset tables: %v", err)
	}
	return &syncTx{tx: tx}
}

func countRows(t *testing.T, store *syncTx, table string) int {
	t.Helper()
	var count int
	if err := store.tx.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func TestSyncTxUpsertPagePreservesTimestamps(t *testing.T) {
	store := newTestSyncTx(t)

	page := model.PageLocal{
		Category: "Go",
		Title:    "Title",
		Content:  "v1",
		Created:  "27-12-2026 20:00:00",
		Updated:  "27-12-2026 20:01:00",
		TursoId:  7,
	}
	if err := store.upsertPage(page); err != nil {
		t.Fatalf("insert page: %v", err)
	}

	page.Content = "v2"
	page.Category = "GO"
	page.Updated = "27-12-2026 20:02:00"
	if err := store.upsertPage(page); err != nil {
		t.Fatalf("update page: %v", err)
	}

	if got := countRows(t, store, "pages"); got != 1 {
		t.Fatalf("got %d page rows, want 1", got)
	}

	var category, title, content, created, updated string
	if err := store.tx.QueryRow(
		"SELECT category, title, content, created, updated FROM pages WHERE tursoid=?",
		page.TursoId,
	).Scan(&category, &title, &content, &created, &updated); err != nil {
		t.Fatalf("read page: %v", err)
	}
	if category != "go" {
		t.Fatalf("category = %q, want go", category)
	}
	if title != "Title" || content != "v2" {
		t.Fatalf("title/content = %q/%q, want Title/v2", title, content)
	}
	if created != "27-12-2026 20:00:00" {
		t.Fatalf("created = %q, want preserved timestamp", created)
	}
	if updated != "27-12-2026 20:02:00" {
		t.Fatalf("updated = %q, want updated timestamp", updated)
	}
}

func TestSyncTxUpsertImage(t *testing.T) {
	store := newTestSyncTx(t)

	picture := model.Picture{Id: "img-1", ImageBytes: []byte("one"), Created: "27-12-2026 20:00:00", Updated: "27-12-2026 20:01:00"}
	if err := store.upsertImage(picture); err != nil {
		t.Fatalf("insert image: %v", err)
	}

	picture.ImageBytes = []byte("two")
	picture.Updated = "27-12-2026 20:02:00"
	if err := store.upsertImage(picture); err != nil {
		t.Fatalf("update image: %v", err)
	}

	if got := countRows(t, store, "pictures"); got != 1 {
		t.Fatalf("got %d image rows, want 1", got)
	}

	var image []byte
	var created, updated string
	if err := store.tx.QueryRow(
		"SELECT image, created, updated FROM pictures WHERE id=?",
		picture.Id,
	).Scan(&image, &created, &updated); err != nil {
		t.Fatalf("read image: %v", err)
	}
	if string(image) != "two" {
		t.Fatalf("image = %q, want two", string(image))
	}
	if created != "27-12-2026 20:00:00" || updated != "27-12-2026 20:02:00" {
		t.Fatalf("created/updated = %q/%q, want preserved/updated timestamps", created, updated)
	}
}

func TestSyncTxLinks(t *testing.T) {
	store := newTestSyncTx(t)

	link := model.LinkLocal{Category: "go", Url: "https://example.com", Description: "old", Created: "27-12-2026 20:00:00", TursoId: 3}
	id, err := store.addLink(link)
	if err != nil {
		t.Fatalf("add link: %v", err)
	}

	found, exists, err := store.linkByURL(link.Url)
	if err != nil || !exists {
		t.Fatalf("lookup link: exists=%v err=%v", exists, err)
	}
	if found.Id != id {
		t.Fatalf("found id = %d, want %d", found.Id, id)
	}

	link.Id = found.Id
	link.Description = "new"
	link.Updated = "27-12-2026 20:05:00"
	if err := store.updateLink(link); err != nil {
		t.Fatalf("update link: %v", err)
	}
	if links, err := store.allLinks(); err != nil || len(links) != 1 || links[0].Description != "new" {
		t.Fatalf("all links after update: %+v err=%v", links, err)
	}

	if err := store.deleteLink(id); err != nil {
		t.Fatalf("delete link: %v", err)
	}
	if _, exists, err := store.linkByURL(link.Url); err != nil || exists {
		t.Fatalf("link should be deleted: exists=%v err=%v", exists, err)
	}
}

func TestSyncTxAbbreviations(t *testing.T) {
	store := newTestSyncTx(t)

	abbr := model.AbbreviationLocal{Name: " go ", Description: "old", TursoId: 4}
	id, err := store.addAbbreviation(abbr)
	if err != nil {
		t.Fatalf("add abbreviation: %v", err)
	}

	found, exists, err := store.abbreviationByName(abbreviationKey(abbr.Name))
	if err != nil || !exists {
		t.Fatalf("lookup abbreviation: exists=%v err=%v", exists, err)
	}
	if found.Name != "GO" || found.Id != id {
		t.Fatalf("found abbreviation = %+v, want id %d name GO", found, id)
	}

	found.Description = "new"
	found.TursoId = 5
	if err := store.updateAbbreviation(found); err != nil {
		t.Fatalf("update abbreviation: %v", err)
	}
	if all, err := store.allAbbreviations(); err != nil || len(all) != 1 || all[0].Description != "new" || all[0].TursoId != 5 {
		t.Fatalf("all abbreviations after update: %+v err=%v", all, err)
	}

	if err := store.deleteAbbreviation(id); err != nil {
		t.Fatalf("delete abbreviation: %v", err)
	}
	if _, exists, err := store.abbreviationByName("GO"); err != nil || exists {
		t.Fatalf("abbreviation should be deleted: exists=%v err=%v", exists, err)
	}
}

func TestResetLocalTablesClearsAndRecreates(t *testing.T) {
	store := newTestSyncTx(t)

	if _, err := store.addLink(model.LinkLocal{Category: "go", Url: "https://example.com", Created: "27-12-2026 20:00:00", TursoId: 1}); err != nil {
		t.Fatalf("add link: %v", err)
	}
	if err := store.upsertPage(model.PageLocal{Category: "go", Title: "Title", Created: "27-12-2026 20:00:00", TursoId: 1}); err != nil {
		t.Fatalf("add page: %v", err)
	}

	if err := resetLocalTables(store.tx); err != nil {
		t.Fatalf("reset tables: %v", err)
	}
	for _, table := range []string{"pages", "pictures", "links", "abbreviations"} {
		if got := countRows(t, store, table); got != 0 {
			t.Fatalf("got %d rows in %s after reset, want 0", got, table)
		}
	}
}
