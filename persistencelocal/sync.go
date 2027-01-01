package persistencelocal

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"swiki/helpers"
	"swiki/model"
	"swiki/persistence"
	"time"
)

const syncDateFormat = "02-01-2006 15:04:05"

type syncTx struct {
	tx *sql.Tx
}

var syncDropStatements = []string{
	"DROP TABLE IF EXISTS abbreviations",
	"DROP TABLE IF EXISTS links",
	"DROP TABLE IF EXISTS pages",
	"DROP TABLE IF EXISTS pictures",
}

func readLastSync() (string, error) {
	data, err := os.ReadFile("lsync.txt")
	if err != nil {
		return "", fmt.Errorf("could not read lsync.txt: %w", err)
	}

	lastSync := strings.TrimSpace(string(data))
	if _, err := time.Parse(syncDateFormat, lastSync); err != nil {
		return "", fmt.Errorf("invalid lsync.txt timestamp %q: %w", lastSync, err)
	}

	return lastSync, nil
}

func UpdateSync() error {
	start := time.Now()
	setProgress(1, "Laatste sync-tijd lezen...")
	lastSync, err := readLastSync()
	if err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("could not start local sync transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	store := &syncTx{tx: tx}

	if err := updatePages(store, lastSync); err != nil {
		return err
	}
	if err := updateLinks(store); err != nil {
		return err
	}
	if err := updateImages(store, lastSync); err != nil {
		return err
	}
	if err := updateAbbreviations(store); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("could not commit local sync: %w", err)
	}
	committed = true

	setProgress(100, "Update voltooid")
	if err := os.WriteFile("lsync.txt", []byte(helpers.GetCurrentDateTime()), 0644); err != nil {
		return fmt.Errorf("could not update lsync.txt: %w", err)
	}

	elapsed := time.Since(start)
	log.Printf("Sync complete total: %v", elapsed)
	return nil
}

func Sync() error {
	start := time.Now()
	setProgress(1, "Lokale database leegmaken...")

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("could not start local sync transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	store := &syncTx{tx: tx}

	if err := resetLocalTables(tx); err != nil {
		return err
	}
	setProgress(3, "Tabellen aangemaakt")

	if err := addPages(store); err != nil {
		return err
	}
	if err := addImages(store); err != nil {
		return err
	}
	if err := addLinks(store); err != nil {
		return err
	}
	if err := addAbbreviations(store); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("could not commit full sync: %w", err)
	}
	committed = true

	setProgress(100, "Volledige sync voltooid")
	elapsed := time.Since(start)
	log.Printf("Sync complete total: %v", elapsed)

	if err := os.WriteFile("lsync.txt", []byte(helpers.GetCurrentDateTime()), 0644); err != nil {
		return fmt.Errorf("could not update lsync.txt: %w", err)
	}
	return nil
}

func resetLocalTables(tx *sql.Tx) error {
	for _, stmt := range syncDropStatements {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("could not drop local table: %w", err)
		}
	}
	for _, stmt := range []string{abbreviations, links, pages, pictures} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("could not create local table: %w", err)
		}
	}
	return nil
}

func addPages(store *syncTx) error {
	categories, err := persistence.GetCategories()
	if err != nil {
		return fmt.Errorf("could not load categories: %w", err)
	}

	total, err := persistence.GetPagesCount()
	if err != nil || total <= 0 {
		total = 0
	}

	processed := 0
	for ci, category := range categories {
		pages, err := persistence.GetPagesFromCategoryWithContent(category)
		if err != nil {
			return fmt.Errorf("could not load pages for category %q: %w", category, err)
		}

		for _, p := range pages {
			pl := model.PageLocal{Category: p.Category, Title: p.Title, Content: p.Content, Created: p.Created, Updated: p.Updated, TursoId: p.Id}
			i, err := store.addPage(pl)
			if err != nil {
				return fmt.Errorf("could not add page %d: %w", p.Id, err)
			}
			processed++
			if total > 0 {
				setProgress(stepPercent(3, 62, processed, total), fmt.Sprintf("Pagina's: %d/%d", processed, total))
			} else {
				setProgress(stepPercent(3, 62, ci+1, len(categories)), fmt.Sprintf("Categorieën: %d/%d", ci+1, len(categories)))
			}
			log.Printf("Added page %v", i)
		}
	}
	setProgress(65, "Pagina's toegevoegd")
	log.Println("pages added")
	return nil
}

func addImages(store *syncTx) error {
	images, err := persistence.GetAllImages()
	if err != nil {
		return fmt.Errorf("could not load images: %w", err)
	}

	total := len(images)
	for i, img := range images {
		picture := model.Picture{Id: img.Id, ImageBytes: img.ImageBytes, Created: img.Created, Updated: img.Updated}
		if err := store.addImage(picture); err != nil {
			return fmt.Errorf("could not add image %q: %w", img.Id, err)
		}

		setProgress(stepPercent(65, 20, i+1, total), fmt.Sprintf("Afbeeldingen: %d/%d", i+1, total))
		log.Printf("added image %v", picture.Id)
	}
	setProgress(85, "Afbeeldingen toegevoegd")
	log.Println("Images added")
	return nil
}

func addLinks(store *syncTx) error {
	categories, err := persistence.GetLinkCategories()
	if err != nil {
		return fmt.Errorf("could not load link categories: %w", err)
	}

	for ci, category := range categories {
		links, err := persistence.GetLinksFromCategory(category)
		if err != nil {
			return fmt.Errorf("could not load links for category %q: %w", category, err)
		}

		for _, l := range links {
			nl := model.LinkLocal{Category: l.Category, Url: l.Url, Description: l.Description, Created: l.Created, Updated: l.Updated, TursoId: l.Id}
			i, err := store.addLink(nl)
			if err != nil {
				return fmt.Errorf("could not add link %d: %w", l.Id, err)
			}
			log.Printf("Added link %v", i)
		}

		setProgress(stepPercent(85, 10, ci+1, len(categories)), fmt.Sprintf("Links: categorie %d/%d", ci+1, len(categories)))
	}
	setProgress(95, "Links toegevoegd")
	log.Println("links added")
	return nil
}

func addAbbreviations(store *syncTx) error {
	abbreviations, err := persistence.GetAllAbbreviations()
	if err != nil {
		return fmt.Errorf("could not load abbreviations: %w", err)
	}

	total := len(abbreviations)
	for i, abr := range abbreviations {
		abrLocal := model.AbbreviationLocal{Name: abr.Name, Description: abr.Description, TursoId: abr.Id}
		added, err := store.addAbbreviation(abrLocal)
		if err != nil {
			return fmt.Errorf("could not add abbreviation %q: %w", abr.Name, err)
		}
		setProgress(stepPercent(95, 5, i+1, total), fmt.Sprintf("Afkortingen: %d/%d", i+1, total))
		log.Printf("Added abbreviation %v, %v", abrLocal.TursoId, abr.Name)
		_ = added
	}
	setProgress(100, "Afkortingen toegevoegd")
	log.Println("abbreviations added")
	return nil
}

// updated in this context means pages that have been added after last sync. Also all pages that have bene updated after last sync.
func updatePages(store *syncTx, lastSync string) error {
	setProgress(5, "Nieuwe pagina's ophalen...")
	pages, err := persistence.GetPagesFromDateAndAfterWithContent(lastSync)
	if err != nil {
		return fmt.Errorf("could not load new pages: %w", err)
	}
	total := len(pages)
	for i, p := range pages {
		pl := model.PageLocal{Category: p.Category, Title: p.Title, Content: p.Content, Created: p.Created, Updated: p.Updated, TursoId: p.Id}
		if err := store.upsertPage(pl); err != nil {
			return fmt.Errorf("could not add page %d: %w", p.Id, err)
		}
		setProgress(stepPercent(5, 25, i+1, total), fmt.Sprintf("Nieuwe pagina's: %d/%d", i+1, total))
		log.Printf("Added page %v", p.Id)
	}

	setProgress(30, "Gewijzigde pagina's ophalen...")
	pages, err = persistence.GetUpdatedPagesFromDateAndAfterWithContent(lastSync)
	if err != nil {
		return fmt.Errorf("could not load updated pages: %w", err)
	}
	total = len(pages)
	for i, p := range pages {
		pl := model.PageLocal{Category: p.Category, Title: p.Title, Content: p.Content, Created: p.Created, Updated: p.Updated, TursoId: p.Id}
		if err := store.upsertPage(pl); err != nil {
			return fmt.Errorf("could not update page %d: %w", p.Id, err)
		}
		setProgress(stepPercent(30, 25, i+1, total), fmt.Sprintf("Gewijzigde pagina's: %d/%d", i+1, total))
		log.Printf("Updated page %v", p.Id)
	}
	setProgress(55, "Pagina's bijgewerkt")
	return nil
}

func updateLinks(store *syncTx) error {
	setProgress(55, "Links ophalen...")
	categories, err := persistence.GetLinkCategories()
	if err != nil {
		return fmt.Errorf("could not load link categories: %w", err)
	}

	var remoteLinks []model.Link
	for _, category := range categories {
		links, err := persistence.GetLinksFromCategory(category)
		if err != nil {
			return fmt.Errorf("could not load links for category %q: %w", category, err)
		}
		remoteLinks = append(remoteLinks, links...)
	}

	remoteURLs := make(map[string]struct{}, len(remoteLinks))
	total := len(remoteLinks)
	for i, link := range remoteLinks {
		remoteURLs[link.Url] = struct{}{}
		localLink := model.LinkLocal{Category: link.Category, Url: link.Url, Description: link.Description, Created: link.Created, Updated: link.Updated, TursoId: link.Id}

		existing, found, err := store.linkByURL(link.Url)
		if err != nil {
			return fmt.Errorf("could not read link %q: %w", link.Url, err)
		}
		if !found {
			if _, err := store.addLink(localLink); err != nil {
				return fmt.Errorf("could not add link %q: %w", link.Url, err)
			}
		} else if linkNeedsUpdate(existing, localLink) {
			localLink.Id = existing.Id
			if err := store.updateLink(localLink); err != nil {
				return fmt.Errorf("could not update link %q: %w", link.Url, err)
			}
		}
		setProgress(stepPercent(57, 11, i+1, total), fmt.Sprintf("Links: %d/%d", i+1, total))
	}

	localLinks, err := store.allLinks()
	if err != nil {
		return fmt.Errorf("could not read local links: %w", err)
	}
	for _, localLink := range localLinks {
		if _, ok := remoteURLs[localLink.Url]; ok {
			continue
		}
		if err := store.deleteLink(localLink.Id); err != nil {
			return fmt.Errorf("could not delete local link %q: %w", localLink.Url, err)
		}
	}
	setProgress(70, "Links bijgewerkt")
	return nil
}

func linkNeedsUpdate(existing, remote model.LinkLocal) bool {
	return existing.Category != remote.Category ||
		existing.Url != remote.Url ||
		existing.Description != remote.Description ||
		existing.Created != remote.Created ||
		existing.Updated != remote.Updated ||
		existing.TursoId != remote.TursoId
}

func updateImages(store *syncTx, lastSync string) error {
	setProgress(70, "Nieuwe afbeeldingen ophalen...")
	images, err := persistence.GetImagesFromDateAfter(lastSync)
	if err != nil {
		return fmt.Errorf("could not load new images: %w", err)
	}
	total := len(images)
	for i, img := range images {
		picture := model.Picture{Id: img.Id, ImageBytes: img.ImageBytes, Created: img.Created, Updated: img.Updated}
		if err := store.upsertImage(picture); err != nil {
			return fmt.Errorf("could not add image %q: %w", img.Id, err)
		}
		setProgress(stepPercent(70, 8, i+1, total), fmt.Sprintf("Afbeeldingen: %d/%d", i+1, total))
		log.Printf("Added image %v", img.Id)
	}

	setProgress(78, "Gewijzigde afbeeldingen ophalen...")
	images, err = persistence.GetImagesFromDateAfterUpdated(lastSync)
	if err != nil {
		return fmt.Errorf("could not load updated images: %w", err)
	}
	total = len(images)
	for i, img := range images {
		picture := model.Picture{Id: img.Id, ImageBytes: img.ImageBytes, Created: img.Created, Updated: img.Updated}
		if err := store.upsertImage(picture); err != nil {
			return fmt.Errorf("could not update image %q: %w", img.Id, err)
		}
		setProgress(stepPercent(78, 7, i+1, total), fmt.Sprintf("Gewijzigde afbeeldingen: %d/%d", i+1, total))
		log.Printf("Updated image %v", img.Id)
	}
	setProgress(85, "Afbeeldingen bijgewerkt")
	return nil
}

func updateAbbreviations(store *syncTx) error {
	setProgress(85, "Afkortingen ophalen...")
	abbreviations, err := persistence.GetAllAbbreviations()
	if err != nil {
		return fmt.Errorf("could not load abbreviations: %w", err)
	}

	remoteNames := make(map[string]struct{}, len(abbreviations))
	total := len(abbreviations)
	for i, abr := range abbreviations {
		name := abbreviationKey(abr.Name)
		if name == "" {
			setProgress(stepPercent(85, 13, i+1, total), fmt.Sprintf("Afkortingen: %d/%d", i+1, total))
			continue
		}
		remoteNames[name] = struct{}{}

		existing, found, err := store.abbreviationByName(name)
		if err != nil {
			return fmt.Errorf("could not read abbreviation %q: %w", abr.Name, err)
		}

		if !found {
			localAbbr := model.AbbreviationLocal{Name: name, Description: abr.Description, TursoId: abr.Id}
			if _, err := store.addAbbreviation(localAbbr); err != nil {
				return fmt.Errorf("could not add abbreviation %q: %w", abr.Name, err)
			}
			log.Printf("Added abbreviation %v", abr.Name)
		} else if existing.Name != name || existing.Description != abr.Description || existing.TursoId != abr.Id {
			existing.Name = name
			existing.Description = abr.Description
			existing.TursoId = abr.Id
			if err := store.updateAbbreviation(existing); err != nil {
				return fmt.Errorf("could not update abbreviation %q: %w", abr.Name, err)
			}
			log.Printf("Updated abbreviation %v", abr.Name)
		}
		setProgress(stepPercent(85, 13, i+1, total), fmt.Sprintf("Afkortingen: %d/%d", i+1, total))
	}

	localAbbreviations, err := store.allAbbreviations()
	if err != nil {
		return fmt.Errorf("could not read local abbreviations: %w", err)
	}
	for _, localAbbr := range localAbbreviations {
		if _, ok := remoteNames[abbreviationKey(localAbbr.Name)]; ok {
			continue
		}
		if err := store.deleteAbbreviation(localAbbr.Id); err != nil {
			return fmt.Errorf("could not delete local abbreviation %q: %w", localAbbr.Name, err)
		}
	}
	setProgress(100, "Afkortingen bijgewerkt")
	return nil
}

func abbreviationKey(name string) string {
	return strings.ToUpper(strings.TrimSpace(name))
}

func normalizedCreated(created string) string {
	created = strings.TrimSpace(created)
	if created == "" {
		return helpers.GetCurrentDateTime()
	}
	return created
}

func (s *syncTx) addPage(page model.PageLocal) (int, error) {
	var id int
	err := s.tx.QueryRow(
		"INSERT INTO pages (title, category, content, created, updated, tursoid) VALUES (?,?,?,?,?,?) RETURNING id",
		page.Title, strings.ToLower(page.Category), page.Content, normalizedCreated(page.Created), page.Updated, page.TursoId,
	).Scan(&id)
	return id, err
}

func (s *syncTx) updatePage(page model.PageLocal) error {
	res, err := s.tx.Exec(
		"UPDATE pages SET category=?, title=?, content=?, created=?, updated=? WHERE tursoid=?",
		strings.ToLower(page.Category), page.Title, page.Content, normalizedCreated(page.Created), page.Updated, page.TursoId,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("page %d not found in local database", page.TursoId)
	}
	return nil
}

func (s *syncTx) pageExistsByTursoID(tursoID int) (bool, error) {
	var exists bool
	err := s.tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pages WHERE tursoid=?)", tursoID).Scan(&exists)
	return exists, err
}

func (s *syncTx) upsertPage(page model.PageLocal) error {
	exists, err := s.pageExistsByTursoID(page.TursoId)
	if err != nil {
		return err
	}
	if exists {
		return s.updatePage(page)
	}
	_, err = s.addPage(page)
	return err
}

func (s *syncTx) addImage(picture model.Picture) error {
	_, err := s.tx.Exec(
		"INSERT INTO pictures (id, image, created, updated) VALUES (?,?,?,?)",
		picture.Id, picture.ImageBytes, normalizedCreated(picture.Created), picture.Updated,
	)
	return err
}

func (s *syncTx) updateImage(picture model.Picture) error {
	res, err := s.tx.Exec(
		"UPDATE pictures SET image=?, created=?, updated=? WHERE id=?",
		picture.ImageBytes, normalizedCreated(picture.Created), picture.Updated, picture.Id,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("image %q not found in local database", picture.Id)
	}
	return nil
}

func (s *syncTx) imageExists(id string) (bool, error) {
	var exists bool
	err := s.tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pictures WHERE id=?)", id).Scan(&exists)
	return exists, err
}

func (s *syncTx) upsertImage(picture model.Picture) error {
	exists, err := s.imageExists(picture.Id)
	if err != nil {
		return err
	}
	if exists {
		return s.updateImage(picture)
	}
	return s.addImage(picture)
}

func (s *syncTx) addLink(link model.LinkLocal) (int, error) {
	var id int
	err := s.tx.QueryRow(
		"INSERT INTO links(category, url, description, created, updated, tursoid) VALUES (?,?,?,?,?,?) RETURNING id",
		link.Category, link.Url, link.Description, normalizedCreated(link.Created), link.Updated, link.TursoId,
	).Scan(&id)
	return id, err
}

func (s *syncTx) updateLink(link model.LinkLocal) error {
	res, err := s.tx.Exec(
		"UPDATE links SET category=?, url=?, description=?, created=?, updated=?, tursoid=? WHERE id=?",
		link.Category, link.Url, link.Description, normalizedCreated(link.Created), link.Updated, link.TursoId, link.Id,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("link %d not found in local database", link.Id)
	}
	return nil
}

func (s *syncTx) linkByURL(url string) (model.LinkLocal, bool, error) {
	var link model.LinkLocal
	err := s.tx.QueryRow(
		"SELECT id, category, url, description, IFNULL(created, ''), IFNULL(updated, ''), tursoid FROM links WHERE url=? LIMIT 1",
		url,
	).Scan(&link.Id, &link.Category, &link.Url, &link.Description, &link.Created, &link.Updated, &link.TursoId)
	if errors.Is(err, sql.ErrNoRows) {
		return link, false, nil
	}
	if err != nil {
		return link, false, err
	}
	return link, true, nil
}

func (s *syncTx) allLinks() ([]model.LinkLocal, error) {
	rows, err := s.tx.Query("SELECT id, category, url, description, IFNULL(created, ''), IFNULL(updated, ''), tursoid FROM links ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var links []model.LinkLocal
	for rows.Next() {
		var link model.LinkLocal
		if err := rows.Scan(&link.Id, &link.Category, &link.Url, &link.Description, &link.Created, &link.Updated, &link.TursoId); err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return links, nil
}

func (s *syncTx) deleteLink(id int) error {
	_, err := s.tx.Exec("DELETE FROM links WHERE id=?", id)
	return err
}

func (s *syncTx) addAbbreviation(abbreviation model.AbbreviationLocal) (int, error) {
	var id int
	err := s.tx.QueryRow(
		"INSERT INTO abbreviations (name, description, tursoid) VALUES (?,?,?) RETURNING id",
		abbreviationKey(abbreviation.Name), abbreviation.Description, abbreviation.TursoId,
	).Scan(&id)
	return id, err
}

func (s *syncTx) updateAbbreviation(abbreviation model.AbbreviationLocal) error {
	res, err := s.tx.Exec(
		"UPDATE abbreviations SET name=?, description=?, tursoid=? WHERE id=?",
		abbreviationKey(abbreviation.Name), abbreviation.Description, abbreviation.TursoId, abbreviation.Id,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("abbreviation %d not found in local database", abbreviation.Id)
	}
	return nil
}

func (s *syncTx) abbreviationByName(name string) (model.AbbreviationLocal, bool, error) {
	var abbreviation model.AbbreviationLocal
	err := s.tx.QueryRow(
		"SELECT id, name, description, tursoid FROM abbreviations WHERE name=? LIMIT 1",
		name,
	).Scan(&abbreviation.Id, &abbreviation.Name, &abbreviation.Description, &abbreviation.TursoId)
	if errors.Is(err, sql.ErrNoRows) {
		return abbreviation, false, nil
	}
	if err != nil {
		return abbreviation, false, err
	}
	return abbreviation, true, nil
}

func (s *syncTx) allAbbreviations() ([]model.AbbreviationLocal, error) {
	rows, err := s.tx.Query("SELECT id, name, description, tursoid FROM abbreviations ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var abbreviations []model.AbbreviationLocal
	for rows.Next() {
		var abbreviation model.AbbreviationLocal
		if err := rows.Scan(&abbreviation.Id, &abbreviation.Name, &abbreviation.Description, &abbreviation.TursoId); err != nil {
			return nil, err
		}
		abbreviations = append(abbreviations, abbreviation)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return abbreviations, nil
}

func (s *syncTx) deleteAbbreviation(id int) error {
	_, err := s.tx.Exec("DELETE FROM abbreviations WHERE id=?", id)
	return err
}
