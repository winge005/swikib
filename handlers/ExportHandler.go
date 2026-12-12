package handlers

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	htmltemplate "html/template"
	"image"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"swiki/helpers"
	"swiki/persistence"
	"swiki/persistencelocal"
	"sync"
	"time"

	"github.com/gomarkdown/markdown"
	mdhtml "github.com/gomarkdown/markdown/html"
	"golang.org/x/image/draw"
)

type ExportResult struct {
	Directory  string `json:"directory"`
	Pages      int    `json:"pages"`
	Categories int    `json:"categories"`
	Images     int    `json:"images"`
}

type exportCategoryLink struct {
	Name  string
	Count int
	File  string
}

type exportPageLink struct {
	Title   string
	File    string
	Created string
}

type exportIndexData struct {
	Directory  string
	TotalPages int
	Categories []exportCategoryLink
}

type exportCategoryData struct {
	Name       string
	IndexFile  string
	TotalPages int
	Pages      []exportPageLink
}

type exportArticleData struct {
	Title        string
	Category     string
	CategoryFile string
	IndexFile    string
	Created      string
	Updated      string
	Content      htmltemplate.HTML
	Prev         *exportPageLink
	Next         *exportPageLink
}

var exportLock sync.Mutex

func ExportHandler(w http.ResponseWriter, r *http.Request) {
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

	if !persistencelocal.TryStartProgress("export") {
		http.Error(w, "Er loopt al een proces", http.StatusConflict)
		return
	}

	result, err := runExport()
	if err != nil {
		persistencelocal.FinishProgress(err)
		log.Printf("export failed: %v", err)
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

func runExport() (result ExportResult, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("export mislukt: %v", rec)
		}
	}()

	persistencelocal.BeginProgressRange(0, 30)

	if err := updateLocalDatabase(); err != nil {
		return result, err
	}

	persistencelocal.BeginProgressRange(30, 100)
	persistencelocal.ResetProgress("Export voorbereiden...")

	return writeMobileExport()
}

func updateLocalDatabase() error {
	if _, statErr := os.Stat("lsync.txt"); statErr != nil {
		persistencelocal.Sync()
		return nil
	}

	persistencelocal.UpdateSync()
	return nil
}

func writeMobileExport() (ExportResult, error) {
	persistencelocal.SetProgress(1, "Categorieën tellen...")

	counts, err := persistencelocal.GetCategoryCounts()
	if err != nil {
		return ExportResult{}, err
	}

	directory := "export" + time.Now().Format("2006-01-02_150405")
	if err := os.MkdirAll(directory, 0755); err != nil {
		return ExportResult{}, err
	}

	if err := os.WriteFile(filepath.Join(directory, "style.css"), []byte(exportStyle), 0644); err != nil {
		return ExportResult{}, err
	}

	categoryLinks := make([]exportCategoryLink, 0, len(counts))
	categoryFiles := make(map[string]string, len(counts))
	totalPages := 0

	for i, category := range counts {
		file := fmt.Sprintf("category-%d.html", i+1)
		categoryFiles[category.Name] = file
		categoryLinks = append(categoryLinks, exportCategoryLink{
			Name:  category.Name,
			Count: category.Count,
			File:  file,
		})
		totalPages += category.Count
	}

	exporter := &imageExporter{directory: directory, mapping: make(map[string]string)}

	persistencelocal.SetProgress(2, "Gebruikte afbeeldingen verzamelen...")

	neededImages := make(map[string]bool)
	for i, category := range counts {
		pages, err := persistencelocal.GetPagesFromCategoryWithContent(category.Name)
		if err != nil {
			return ExportResult{}, err
		}

		for _, page := range pages {
			for _, src := range extractImageSources(renderMarkdown(page.Content)) {
				neededImages[src] = true
			}
		}

		persistencelocal.SetProgress(2+(i+1)*8/len(counts), fmt.Sprintf("Pagina's scannen: categorie %d/%d", i+1, len(counts)))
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

	if err := exporter.ensure(neededImages, imageProgress); err != nil {
		return ExportResult{}, err
	}

	writtenPages := 0
	for _, category := range counts {
		pages, err := persistencelocal.GetPagesFromCategoryWithContent(category.Name)
		if err != nil {
			return ExportResult{}, err
		}

		pageLinks := make([]exportPageLink, len(pages))
		for i, page := range pages {
			pageLinks[i] = exportPageLink{
				Title:   page.Title,
				File:    fmt.Sprintf("page-%d.html", page.Id),
				Created: page.Created,
			}
		}

		for i, page := range pages {
			article := exportArticleData{
				Title:        page.Title,
				Category:     page.Category,
				CategoryFile: categoryFiles[category.Name],
				IndexFile:    "index.html",
				Created:      page.Created,
				Updated:      page.Updated,
				Content:      htmltemplate.HTML(exporter.rewrite(renderMarkdown(page.Content))),
			}
			if i > 0 {
				article.Prev = &pageLinks[i-1]
			}
			if i < len(pageLinks)-1 {
				article.Next = &pageLinks[i+1]
			}

			if err := writeTemplateFile(filepath.Join(directory, pageLinks[i].File), articleTemplate, article); err != nil {
				return ExportResult{}, err
			}

			writtenPages++
			if totalPages > 0 {
				persistencelocal.SetProgress(92+writtenPages*7/totalPages, fmt.Sprintf("Pagina's schrijven: %d/%d", writtenPages, totalPages))
			}
		}

		categoryPage := exportCategoryData{
			Name:       category.Name,
			IndexFile:  "index.html",
			TotalPages: len(pageLinks),
			Pages:      pageLinks,
		}
		if err := writeTemplateFile(filepath.Join(directory, categoryFiles[category.Name]), categoryTemplate, categoryPage); err != nil {
			return ExportResult{}, err
		}
	}

	persistencelocal.SetProgress(99, "Index schrijven...")

	index := exportIndexData{
		Directory:  directory,
		TotalPages: totalPages,
		Categories: categoryLinks,
	}
	if err := writeTemplateFile(filepath.Join(directory, "index.html"), indexTemplate, index); err != nil {
		return ExportResult{}, err
	}

	return ExportResult{
		Directory:  directory,
		Pages:      totalPages,
		Categories: len(counts),
		Images:     len(exporter.mapping),
	}, nil
}

const (
	exportImageDir       = "images"
	exportMaxImageWidth  = 1200
	exportMaxImageHeight = 2400
)

var imageSourceRegexp = regexp.MustCompile(`<img\b[^>]*?\bsrc="([^"]+)"`)

type imageExporter struct {
	directory string
	mapping   map[string]string
}

func (e *imageExporter) ensure(refs map[string]bool, progress func(stage string, done, total int)) error {
	pending := make([]string, 0)
	cached := make(map[string][]byte)
	fetched := make(map[string]bool)

	for src := range refs {
		if _, done := e.mapping[src]; done {
			continue
		}

		data := persistencelocal.GetImageFrom(src)
		if len(data) > 0 {
			cached[src] = data
			continue
		}

		pending = append(pending, src)
	}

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

	imagesDirectory := filepath.Join(e.directory, exportImageDir)
	if err := os.MkdirAll(imagesDirectory, 0755); err != nil {
		return err
	}

	total := len(cached)
	done := 0
	for src, original := range cached {
		data := prepareExportImage(src, original)
		name := exportedImageName(src)
		if err := os.WriteFile(filepath.Join(imagesDirectory, name), data, 0644); err != nil {
			return err
		}
		if fetched[src] {
			persistencelocal.SetImage(src, data)
		}
		e.mapping[src] = exportImageDir + "/" + name

		done++
		if progress != nil {
			progress("write", done, total)
		}
	}

	return nil
}

func (e *imageExporter) rewrite(content string) string {
	if len(e.mapping) == 0 {
		return content
	}

	return imageSourceRegexp.ReplaceAllStringFunc(content, func(tag string) string {
		match := imageSourceRegexp.FindStringSubmatch(tag)
		if match == nil {
			return tag
		}

		replacement, ok := e.mapping[match[1]]
		if !ok {
			return tag
		}

		return strings.Replace(tag, `src="`+match[1]+`"`, `src="`+replacement+`"`, 1)
	})
}

func extractImageSources(content string) []string {
	matches := imageSourceRegexp.FindAllStringSubmatch(content, -1)
	sources := make([]string, 0, len(matches))
	for _, match := range matches {
		if isLocalImageSource(match[1]) {
			sources = append(sources, match[1])
		}
	}
	return sources
}

func isLocalImageSource(src string) bool {
	src = strings.TrimSpace(src)
	if src == "" {
		return false
	}

	lower := strings.ToLower(src)
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "//") ||
		strings.HasPrefix(lower, "/") {
		return false
	}

	return true
}

func exportedImageName(src string) string {
	sum := sha1.Sum([]byte(src))
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(src)), ".")
	extension = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, extension)
	if extension == "" {
		extension = "img"
	}

	return hex.EncodeToString(sum[:])[:16] + "." + extension
}

func prepareExportImage(src string, data []byte) []byte {
	extension := strings.ToLower(filepath.Ext(src))
	if extension != ".png" && extension != ".jpg" && extension != ".jpeg" {
		return data
	}

	source, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}

	bounds := source.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= exportMaxImageWidth && height <= exportMaxImageHeight {
		return data
	}

	scale := math.Min(
		float64(exportMaxImageWidth)/float64(width),
		float64(exportMaxImageHeight)/float64(height),
	)
	newWidth := int(float64(width) * scale)
	newHeight := int(float64(height) * scale)
	if newWidth < 1 {
		newWidth = 1
	}
	if newHeight < 1 {
		newHeight = 1
	}

	destination := image.NewRGBA(image.Rect(0, 0, newWidth, newHeight))
	draw.CatmullRom.Scale(destination, destination.Bounds(), source, bounds, draw.Src, nil)

	var buffer bytes.Buffer
	switch format {
	case "jpeg":
		if err := jpeg.Encode(&buffer, destination, &jpeg.Options{Quality: 80}); err != nil {
			return data
		}
	case "png":
		if err := png.Encode(&buffer, destination); err != nil {
			return data
		}
	default:
		return data
	}

	if buffer.Len() == 0 || buffer.Len() >= len(data) {
		return data
	}

	return buffer.Bytes()
}

func writeTemplateFile(path string, tmpl *htmltemplate.Template, data any) error {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}

func renderMarkdown(content string) string {
	flags := mdhtml.CommonFlags | mdhtml.HrefTargetBlank
	renderer := mdhtml.NewRenderer(mdhtml.RendererOptions{Flags: flags})
	return string(markdown.ToHTML([]byte(content), nil, renderer))
}

var indexTemplate = htmltemplate.Must(htmltemplate.New("index").Parse(`<!doctype html>
<html lang="nl">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Swiki export</title>
<link rel="stylesheet" href="style.css">
</head>
<body>
<header class="topbar">
<span class="brand">SWiki</span>
<span class="muted">{{.Directory}}</span>
</header>
<main>
<h1>Categorieën</h1>
<p class="muted">{{.TotalPages}} pagina's in {{len .Categories}} categorieën</p>
<ul class="list">
{{range .Categories}}
<li><a href="{{.File}}"><span>{{.Name}}</span><span class="count">{{.Count}}</span></a></li>
{{end}}
</ul>
</main>
</body>
</html>
`))

var categoryTemplate = htmltemplate.Must(htmltemplate.New("category").Parse(`<!doctype html>
<html lang="nl">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Name}} - SWiki export</title>
<link rel="stylesheet" href="style.css">
</head>
<body>
<header class="topbar">
<a class="nav-button" href="{{.IndexFile}}">&larr; Categorieën</a>
<a class="nav-button" href="{{.IndexFile}}">Home</a>
</header>
<main>
<h1>{{.Name}}</h1>
<p class="muted">{{.TotalPages}} pagina's</p>
<ul class="list">
{{range .Pages}}
<li><a href="{{.File}}"><span>{{.Title}}</span></a></li>
{{end}}
</ul>
</main>
</body>
</html>
`))

var articleTemplate = htmltemplate.Must(htmltemplate.New("article").Parse(`<!doctype html>
<html lang="nl">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} - SWiki export</title>
<link rel="stylesheet" href="style.css">
</head>
<body>
<header class="topbar">
<a class="nav-button" href="{{.CategoryFile}}">&larr; {{.Category}}</a>
<a class="nav-button" href="{{.IndexFile}}">Categorieën</a>
</header>
<main>
<p class="muted">{{.Category}}</p>
<article class="content">
{{.Content}}
</article>
<nav class="pager">
{{if .Prev}}<a class="nav-button" href="{{.Prev.File}}">&larr; {{.Prev.Title}}</a>{{end}}
{{if .Next}}<a class="nav-button" href="{{.Next.File}}">{{.Next.Title}} &rarr;</a>{{end}}
</nav>
</main>
</body>
</html>
`))

const exportStyle = `:root {
  color-scheme: dark;
  --bg: #111111;
  --panel: #1e1e1e;
  --border: #333333;
  --text: #eeeeee;
  --muted: #9e9e9e;
  --accent: #64b5f6;
}

* {
  box-sizing: border-box;
}

body {
  margin: 0;
  font-family: system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
  line-height: 1.6;
  background: var(--bg);
  color: var(--text);
}

.topbar {
  position: sticky;
  top: 0;
  z-index: 10;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  padding: 0.6rem 0.8rem;
  background: rgba(17, 17, 17, 0.95);
  border-bottom: 1px solid var(--border);
  backdrop-filter: blur(6px);
}

.brand {
  font-weight: 700;
  margin-right: auto;
}

main {
  max-width: 52rem;
  margin: 0 auto;
  padding: 1rem;
}

h1, h2, h3 {
  line-height: 1.25;
}

a {
  color: var(--accent);
}

.muted {
  color: var(--muted);
  font-size: 0.85em;
}

.list {
  list-style: none;
  padding: 0;
  margin: 0;
}

.list li a {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 1rem;
  margin-bottom: 0.5rem;
  padding: 0.85rem 0.9rem;
  border: 1px solid var(--border);
  border-radius: 0.6rem;
  background: var(--panel);
  color: inherit;
  text-decoration: none;
}

.list li a:active,
.nav-button:active {
  background: #2a2a2a;
}

.count {
  min-width: 2.5rem;
  padding: 0.1rem 0.5rem;
  border-radius: 999px;
  background: #2b2b2b;
  text-align: center;
  font-weight: 600;
}

.nav-button {
  display: inline-block;
  padding: 0.5rem 0.8rem;
  border: 1px solid var(--border);
  border-radius: 0.5rem;
  background: var(--panel);
  color: var(--text);
  text-decoration: none;
  font-size: 0.95rem;
}

.content {
  overflow-wrap: anywhere;
}

.content img {
  max-width: 100%;
  height: auto;
}

.content pre {
  overflow-x: auto;
  padding: 0.75rem;
  border-radius: 0.5rem;
  background: #000000;
}

.content code {
  background: #000000;
  padding: 0.1rem 0.3rem;
  border-radius: 0.25rem;
}

.content pre code {
  padding: 0;
}

.content blockquote {
  margin-left: 0;
  padding-left: 1rem;
  border-left: 3px solid var(--border);
  color: var(--muted);
}

.content table {
  display: block;
  overflow-x: auto;
  border-collapse: collapse;
}

.content th,
.content td {
  padding: 0.35rem 0.6rem;
  border: 1px solid var(--border);
}

.pager {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 0.5rem;
  margin-top: 2rem;
  padding-top: 1rem;
  border-top: 1px solid var(--border);
}
`
