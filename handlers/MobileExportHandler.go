package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"swiki/helpers"
	"swiki/persistence"
	"swiki/persistencelocal"
	"time"

	_ "modernc.org/sqlite"
)

type MobileExportResult struct {
	Directory  string `json:"directory"`
	Database   string `json:"database"`
	Pages      int    `json:"pages"`
	Categories int    `json:"categories"`
	Images     int    `json:"images"`
}

func ExportMobileHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		_, _ = w.Write([]byte("allowed"))
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "only POST allowed", http.StatusMethodNotAllowed)
		return
	}

	if !exportLock.TryLock() {
		http.Error(w, "Er loopt al een export", http.StatusConflict)
		return
	}
	defer exportLock.Unlock()

	if !persistencelocal.TryStartProgress("export-mobile") {
		http.Error(w, "Er loopt al een proces", http.StatusConflict)
		return
	}

	result, err := runMobileExport()
	if err != nil {
		persistencelocal.FinishProgress(err)
		log.Printf("mobile export failed: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	persistencelocal.FinishProgress(nil)

	responseJson, err := json.Marshal(result)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	helpers.WriteResponse(w, string(responseJson))
}

func runMobileExport() (result MobileExportResult, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("mobiele export mislukt: %v", rec)
		}
	}()

	persistencelocal.BeginProgressRange(0, 30)

	if err := updateLocalDatabase(); err != nil {
		return result, err
	}

	persistencelocal.BeginProgressRange(30, 100)
	persistencelocal.ResetProgress("Mobiele export voorbereiden...")

	return writeMobileExportDatabase()
}

const mobileSchema = `
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE categories (id INTEGER PRIMARY KEY, name TEXT NOT NULL, position INTEGER NOT NULL);
CREATE TABLE pages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	category_id INTEGER NOT NULL,
	title TEXT NOT NULL,
	content_html TEXT NOT NULL,
	created TEXT,
	updated TEXT,
	position INTEGER NOT NULL
);
CREATE TABLE images (key TEXT PRIMARY KEY, mime TEXT NOT NULL, data BLOB NOT NULL);
CREATE INDEX idx_pages_category ON pages(category_id, position);
`

const mobileImageMarker = "swiki-image:"

func writeMobileExportDatabase() (MobileExportResult, error) {
	persistencelocal.SetProgress(1, "Categorieën tellen...")

	counts, err := persistencelocal.GetCategoryCounts()
	if err != nil {
		return MobileExportResult{}, err
	}

	directory := "export-mobile" + time.Now().Format("2006-01-02_150405")
	if err := os.MkdirAll(directory, 0755); err != nil {
		return MobileExportResult{}, err
	}

	dbPath := filepath.Join(directory, "swiki.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return MobileExportResult{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if _, err := db.Exec("PRAGMA journal_mode=DELETE"); err != nil {
		return MobileExportResult{}, err
	}
	if _, err := db.Exec(mobileSchema); err != nil {
		return MobileExportResult{}, err
	}

	neededImages := make(map[string]bool)
	for i, category := range counts {
		pages, err := persistencelocal.GetPagesFromCategoryWithContent(category.Name)
		if err != nil {
			return MobileExportResult{}, err
		}

		for _, page := range pages {
			for _, src := range extractImageSources(renderMarkdown(page.Content)) {
				neededImages[src] = true
			}
		}

		if len(counts) > 0 {
			persistencelocal.SetProgress(2+(i+1)*8/len(counts), fmt.Sprintf("Pagina's scannen: categorie %d/%d", i+1, len(counts)))
		}
	}

	imageProgress := func(stage string, done, total int) {
		if total <= 0 {
			return
		}

		if stage == "download" {
			persistencelocal.SetProgress(10+done*45/total, fmt.Sprintf("Afbeeldingen ophalen: %d/%d", done, total))
			return
		}

		persistencelocal.SetProgress(55+done*37/total, fmt.Sprintf("Afbeeldingen opslaan: %d/%d", done, total))
	}

	exporter := &mobileImageExporter{db: db, mapping: make(map[string]string)}
	if err := exporter.ensure(neededImages, imageProgress); err != nil {
		return MobileExportResult{}, err
	}

	persistencelocal.SetProgress(92, "Categorieën en pagina's schrijven...")

	tx, err := db.Begin()
	if err != nil {
		return MobileExportResult{}, err
	}

	categoryStmt, err := tx.Prepare("INSERT INTO categories(id, name, position) VALUES (?,?,?)")
	if err != nil {
		_ = tx.Rollback()
		return MobileExportResult{}, err
	}

	pageStmt, err := tx.Prepare("INSERT INTO pages(category_id, title, content_html, created, updated, position) VALUES (?,?,?,?,?,?)")
	if err != nil {
		_ = categoryStmt.Close()
		_ = tx.Rollback()
		return MobileExportResult{}, err
	}

	totalPages := 0
	for _, category := range counts {
		pages, err := persistencelocal.GetPagesFromCategoryWithContent(category.Name)
		if err != nil {
			_ = tx.Rollback()
			return MobileExportResult{}, err
		}
		totalPages += len(pages)
	}

	writtenPages := 0
	for i, category := range counts {
		categoryID := i + 1
		if _, err := categoryStmt.Exec(categoryID, category.Name, i); err != nil {
			_ = tx.Rollback()
			return MobileExportResult{}, err
		}

		pages, err := persistencelocal.GetPagesFromCategoryWithContent(category.Name)
		if err != nil {
			_ = tx.Rollback()
			return MobileExportResult{}, err
		}

		for j, page := range pages {
			content := helpers.SanitizeHTML(helpers.ReplaceImageSources(renderMarkdown(page.Content), exporter.mapping))
			if _, err := pageStmt.Exec(categoryID, page.Title, content, page.Created, page.Updated, j); err != nil {
				_ = tx.Rollback()
				return MobileExportResult{}, err
			}

			writtenPages++
			if totalPages > 0 {
				persistencelocal.SetProgress(92+writtenPages*7/totalPages, fmt.Sprintf("Pagina's schrijven: %d/%d", writtenPages, totalPages))
			}
		}
	}

	_ = pageStmt.Close()
	_ = categoryStmt.Close()

	if err := tx.Commit(); err != nil {
		return MobileExportResult{}, err
	}

	result := MobileExportResult{
		Directory:  directory,
		Database:   filepath.ToSlash(dbPath),
		Pages:      totalPages,
		Categories: len(counts),
		Images:     len(exporter.mapping),
	}

	metaStmt, err := db.Prepare("INSERT INTO meta(key, value) VALUES (?,?)")
	if err != nil {
		return MobileExportResult{}, err
	}
	defer metaStmt.Close()

	meta := map[string]string{
		"exported_at": time.Now().Format(time.RFC3339),
		"directory":   directory,
		"pages":       fmt.Sprintf("%d", result.Pages),
		"categories":  fmt.Sprintf("%d", result.Categories),
		"images":      fmt.Sprintf("%d", result.Images),
		"version":     "1",
	}
	for key, value := range meta {
		if _, err := metaStmt.Exec(key, value); err != nil {
			return MobileExportResult{}, err
		}
	}

	persistencelocal.SetProgress(100, "Mobiele export klaar")

	return result, nil
}

type mobileImageExporter struct {
	db      *sql.DB
	mapping map[string]string
}

func (e *mobileImageExporter) ensure(refs map[string]bool, progress func(stage string, done, total int)) error {
	pending := make([]string, 0)
	cached := make(map[string][]byte)
	fetched := make(map[string]bool)

	for src := range refs {
		data := persistencelocal.GetImageFrom(src)
		if len(data) > 0 {
			cached[src] = data
			continue
		}
		pending = append(pending, src)
	}
	sort.Strings(pending)

	if len(pending) > 0 {
		const chunkSize = 100
		for start := 0; start < len(pending); start += chunkSize {
			end := start + chunkSize
			if end > len(pending) {
				end = len(pending)
			}

			remote, err := persistence.GetImagesByIDs(pending[start:end])
			if err != nil {
				return err
			}
			for _, src := range pending[start:end] {
				if data, ok := remote[src]; ok && len(data) > 0 {
					cached[src] = data
					fetched[src] = true
				}
			}

			if progress != nil {
				progress("download", end, len(pending))
			}
		}
	}

	if len(cached) == 0 {
		return nil
	}

	stmt, err := e.db.Prepare("INSERT OR REPLACE INTO images(key, mime, data) VALUES (?,?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()

	sources := make([]string, 0, len(cached))
	for src := range cached {
		sources = append(sources, src)
	}
	sort.Strings(sources)

	total := len(sources)
	done := 0
	for _, src := range sources {
		original := cached[src]
		data := prepareExportImage(src, original)
		key := exportedImageName(src)
		if _, err := stmt.Exec(key, mimeTypeForImage(key), data); err != nil {
			return err
		}
		if fetched[src] {
			persistencelocal.SetImage(src, data)
		}
		e.mapping[src] = mobileImageMarker + key

		done++
		if progress != nil {
			progress("write", done, total)
		}
	}

	return nil
}

func mimeTypeForImage(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	default:
		return "application/octet-stream"
	}
}
