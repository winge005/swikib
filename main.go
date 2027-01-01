package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"swiki/handlers"
	"swiki/middleware"
	"swiki/model"
	"swiki/persistence"
	"swiki/persistencelocal"
	"swiki/search"
	"syscall"
	"time"

	"gopkg.in/yaml.v2"
)

var config = &model.Config{}

func main() {

	getConfig()
	tursoToken := os.Getenv("SWIKI_TURSO_TOKEN")
	if tursoToken == "" {
		log.Fatal("SWIKI_TURSO_TOKEN is not set: start via run.cmd (which calls set-turso-env.bat) or export the variable yourself")
	}
	persistence.SetConfig(tursoToken)
	if err := persistence.InitDB(); err != nil {
		log.Fatalf("failed to initialize turso db: %v", err)
	}
	if err := persistencelocal.InitDB(); err != nil {
		log.Fatalf("failed to initialize local db: %v", err)
	}
	if err := persistence.CreateTables(); err != nil {
		log.Fatalf("failed to create database tables: %v", err)
	}
	persistencelocal.CreateTables()
	//persistencelocal.Sync()

	// pages
	http.HandleFunc("GET /swiki/pages/categories", handlers.PageHandlerGetCategories)
	http.HandleFunc("GET /swiki/pages/categories/{category}", handlers.PageCategoriesHandler)
	http.HandleFunc("GET /swiki/pages/{id}", handlers.PageViewHandler)
	http.HandleFunc("GET /swiki/pages/edit/{id}", handlers.PageEditHandler)
	http.HandleFunc("PUT /swiki/pages/{id}", handlers.PageUpdateHandler)
	http.HandleFunc("DELETE /swiki/pages/{id}", handlers.PageDeleteHandler)
	http.HandleFunc("POST /swiki/pages", handlers.PageAddHandler)
	http.HandleFunc("POST /swiki/pages/similar", handlers.SimilarPagesHandler)
	http.HandleFunc("GET /swiki/pages/similar/status", handlers.PagesFTSStatusHandler)
	http.HandleFunc("POST /swiki/page/preview", handlers.PreviewHandler)
	http.HandleFunc("POST /swiki/pages/uploadImage", handlers.UploadImageHandler)
	http.HandleFunc("GET /swiki/pages/created", handlers.SpecialsHandler)
	http.HandleFunc("GET /swiki/pages/exist/{title}", handlers.PageAlreadyUsedHandler)

	// pictures
	http.HandleFunc("GET /swiki/pages/imagessize", handlers.ImageSizeHandler)
	http.HandleFunc("GET /swiki/pages/image", handlers.ImageHandler)

	// page Statistics
	http.HandleFunc("GET /swiki/pages/statistics", handlers.PageGetStatistics)

	// prepages
	http.HandleFunc("GET /swiki/prepages", handlers.PrePageGetAllHandler)
	http.HandleFunc("DELETE /swiki/prepages/{id}", handlers.PrePageDeleteHandler)
	http.HandleFunc("POST /swiki/prepages", handlers.PrePageAddHandler)

	// links
	http.HandleFunc("GET /swiki/links/categories", handlers.LinksGetCategoriesHandlerr)
	http.HandleFunc("GET /swiki/links/categoriesoptions", handlers.LinksCategoryOptionsHandler)
	http.HandleFunc("GET /swiki/links/categorie/{category}", handlers.LinksFromCategoryHandler)
	http.HandleFunc("GET /swiki/links/update/{id}", handlers.LinkEditeHandler)
	http.HandleFunc("PUT /swiki/links/{id}", handlers.LinkUpdateHandler)
	http.HandleFunc("POST /swiki/links", handlers.LinkAddHandler)
	http.HandleFunc("GET /swiki/links/{id}", handlers.LinkViewHandler)
	http.HandleFunc("DELETE /swiki/links/{id}", handlers.LinkDeleteHandler)

	// abbreviations
	http.HandleFunc("POST /swiki/abbreviation", handlers.AbbreviationAddHandler)
	http.HandleFunc("GET /swiki/abbreviation/{fl}", handlers.AbbreviationHandler)
	http.HandleFunc("DELETE /swiki/abbreviation/{fl}", handlers.AbbreviationDelete)

	// admin
	http.HandleFunc("POST /swiki/admin-updatefulldb", handlers.AdminHandler)
	http.HandleFunc("POST /swiki/admin-syncfulldb", handlers.AdminHandler)
	http.HandleFunc("POST /swiki/export", handlers.ExportHandler)
	http.HandleFunc("POST /swiki/export-mobile", handlers.ExportMobileHandler)
	http.HandleFunc("POST /swiki/deploy-mobile", handlers.DeployMobileHandler)
	http.HandleFunc("POST /swiki/update-mobile-db", handlers.UpdateMobileDatabaseHandler)
	http.HandleFunc("POST /swiki/analyse", handlers.AnalyzeHandler)
	http.HandleFunc("POST /swiki/analyse/pause", handlers.AnalyzePauseHandler)
	http.HandleFunc("POST /swiki/analyse/resume", handlers.AnalyzeResumeHandler)
	http.HandleFunc("GET /swiki/analyse/state", handlers.AnalyzeStateHandler)
	http.HandleFunc("GET /swiki/analyse/result", handlers.AnalyzeResultHandler)
	http.HandleFunc("GET /swiki/analyse/page/{id}", handlers.AnalyzePageHandler)
	http.HandleFunc("DELETE /swiki/analyse/page/{id}", handlers.AnalyzeDeletePageHandler)
	http.HandleFunc("GET /swiki/progress", handlers.ProgressHandler)

	// search
	http.HandleFunc("POST /swiki/search", handlers.SearchHandler)

	// options
	http.HandleFunc("OPTIONS /swiki/pages/{id}", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/pages", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/pages/similar", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/pages/similar/status", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/links/{id}", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/links", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/prepages", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/prepages/{id}", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/abbreviation", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/abbreviation/{fl}", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/pages/exist/{title}", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/pages/statistics", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/search", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/admin-updatefulldb", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/admin-syncfulldb", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/export", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/export-mobile", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/deploy-mobile", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/update-mobile-db", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/analyse", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/analyse/pause", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/analyse/resume", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/analyse/state", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/analyse/result", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/analyse/page/{id}", handlers.PagePreflightHandler)
	http.HandleFunc("OPTIONS /swiki/progress", handlers.PagePreflightHandler)

	http.Handle("/", spaHandler("./frontend"))

	// go images.CheckUneededImages()

	go search.CreateIndex(false)

	authToken := os.Getenv("SWIKI_AUTH_TOKEN")
	if authToken == "" {
		log.Println("SWIKI_AUTH_TOKEN is not set: API authentication is disabled")
	}

	handler := middleware.New(middleware.Config{
		AuthToken:      authToken,
		AllowedOrigins: middleware.ParseAllowedOrigins(os.Getenv("SWIKI_CORS_ORIGINS")),
	}, http.DefaultServeMux)

	srv := &http.Server{
		Addr:              ":" + config.Server.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	sigs := make(chan os.Signal, 1)

	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigs
		log.Println("got interruption signal")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("server shutdown returned an err: %v\n", err)
		}
	}()

	persistence.PerformCache()

	log.Printf("listening on port: %v\n", config.Server.Port)

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// spaHandler serves static files and falls back to index.html so that
// deep links (Angular routes) keep working after a browser refresh.
func spaHandler(dir string) http.Handler {
	fileServer := http.FileServer(http.Dir(dir))
	indexFile := filepath.Join(dir, "index.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		if strings.HasPrefix(r.URL.Path, "/swiki/") {
			http.NotFound(w, r)
			return
		}

		rel := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		filePath := filepath.Join(dir, filepath.FromSlash(rel))

		if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}

		if ext := path.Ext(rel); ext != "" && ext != ".html" {
			http.NotFound(w, r)
			return
		}

		http.ServeFile(w, r, indexFile)
	})
}

func getConfig() {
	config.Server.Port = "5001"

	file, err := os.Open("config.yml")
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("could not open config.yml, using defaults: %v", err)
		}
		return
	}
	defer file.Close()

	d := yaml.NewDecoder(file)
	if err := d.Decode(&config); err != nil {
		log.Printf("could not parse config.yml, using defaults: %v", err)
		return
	}

	if config.Server.Port == "" {
		config.Server.Port = "5001"
	}
}
