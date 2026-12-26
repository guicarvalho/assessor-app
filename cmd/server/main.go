package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"assessor/internal/auth"
	"assessor/internal/exchange"
	"assessor/internal/letters"
	"assessor/internal/movements"
	"assessor/internal/pdfimport"
	"assessor/internal/portfolio"
	"assessor/internal/recommendations"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	if err := loadDotEnv(".env"); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := auth.BootstrapOwner(
		context.Background(),
		db,
		os.Getenv("BOOTSTRAP_OWNER_EMAIL"),
		os.Getenv("BOOTSTRAP_OWNER_PASSWORD"),
		os.Getenv("BOOTSTRAP_OWNER_NAME"),
	); err != nil {
		log.Fatal(err)
	}

	exchangeCache := exchange.NewCachedClient(exchange.Client{}, exchange.DefaultCacheTTL, nil)
	portfolioCache := portfolio.NewCachedService(db, exchangeCache, exchange.DefaultCacheTTL, nil)
	recStore := recommendations.NewCachedStore(recommendations.NewSQLStore(db))
	movStore := movements.NewCachedStore(movements.NewSQLStore(db))
	lettersStore := letters.NewSQLStore(db)
	objectStoreCfg, err := letters.LoadObjectStoreConfigFromEnv()
	if err != nil {
		log.Fatalf("configuração de object storage inválida: %v", err)
	}
	lettersObjectStore, err := letters.NewS3ObjectStore(context.Background(), objectStoreCfg)
	if err != nil {
		log.Fatalf("falha ao inicializar object storage: %v", err)
	}
	lettersExtractor := letters.NewAIExtractorFromEnv()

	pdfClient := pdfimport.NewClientFromEnv()
	imp := &imports{db: db, pending: map[string]preview{}, extractPDF: pdfClient.Extract, onConfirm: portfolioCache.Invalidate}
	// auth.Store, /api/auth/*, /api/users/* e /api/letters* permanecem sempre ao vivo sem cache.
	mux := newMux(db, auth.NewSQLStore(db), recStore, movStore, lettersStore, lettersObjectStore, lettersExtractor, portfolioCache, imp, "web")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func newMux(db *sql.DB, authStore auth.Store, recStore recommendations.Store, movStore movements.Store, lettersStore letters.Store, lettersObjectStore letters.ObjectStore, lettersExtractor letters.Extractor, portfolioCache *portfolio.CachedService, imp *imports, webDir string) http.Handler {
	mux := http.NewServeMux()
	authHandler := auth.NewHTTPHandler(authStore)
	recHandler := recommendations.NewHTTPHandler(recStore)
	movHandler := movements.NewHTTPHandler(movStore)
	lettersHandler := letters.NewHTTPHandler(lettersStore, lettersObjectStore, lettersExtractor)

	serveWebFile := func(name string) http.Handler {
		fullPath := filepath.Join(webDir, name)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch name {
			case "lucide-0.468.0-subset.min.js", "chart-4.4.7.umd.min.js":
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			case "tokens.css", "style.css", "mobile.css", "sidebar.js", "password-toggle.js", "login.js",
				"logo-dark.svg", "logo-light.svg", "icon.svg", "apple-touch-icon.png", "icon-192.png", "icon-512.png",
				"manifest.webmanifest":
				w.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=86400")
			case "sw.js":
				w.Header().Set("Cache-Control", "no-cache")
			}
			f, err := os.Open(fullPath)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer f.Close()
			info, err := f.Stat()
			if err != nil {
				http.NotFound(w, r)
				return
			}
			http.ServeContent(w, r, info.Name(), info.ModTime(), f)
		})
	}

	cop := http.NewCrossOriginProtection()
	protectCSRF := func(h http.Handler) http.Handler {
		return cop.Handler(h)
	}
	requireAuth := func(h http.Handler) http.Handler {
		return auth.RequireAuth(authStore, h)
	}
	requireOwner := func(h http.Handler) http.Handler {
		return auth.RequireAuth(authStore, auth.RequireOwner(h))
	}
	requireManager := func(h http.Handler) http.Handler {
		return auth.RequireAuth(authStore, auth.RequireManager(h))
	}

	// MCP permanece aberto e somente leitura.
	mux.Handle("/mcp", portfolio.MCPHandler(db))

	// Rotas públicas de autenticação e assets.
	mux.Handle("GET /login", serveWebFile("login.html"))
	mux.Handle("POST /api/auth/login", protectCSRF(http.HandlerFunc(authHandler.Login)))
	mux.Handle("POST /api/auth/logout", protectCSRF(http.HandlerFunc(authHandler.Logout)))

	publicAssets := []string{
		"tokens.css",
		"style.css",
		"mobile.css",
		"sidebar.js",
		"password-toggle.js",
		"lucide-0.468.0-subset.min.js",
		"chart-4.4.7.umd.min.js",
		"login.js",
		"logo-dark.svg",
		"logo-light.svg",
		"icon.svg",
		"apple-touch-icon.png",
		"icon-192.png",
		"icon-512.png",
		"manifest.webmanifest",
		"sw.js",
	}
	for _, asset := range publicAssets {
		mux.Handle("GET /"+asset, serveWebFile(asset))
	}

	// Rotas autenticadas (owner e manager).
	mux.Handle("GET /api/auth/me", requireAuth(http.HandlerFunc(authHandler.Me)))
	mux.Handle("GET /{$}", requireAuth(serveWebFile("index.html")))
	mux.Handle("GET /index.html", requireAuth(serveWebFile("index.html")))
	mux.Handle("GET /positions", requireAuth(serveWebFile("positions.html")))
	mux.Handle("GET /positions.html", requireAuth(serveWebFile("positions.html")))
	mux.Handle("GET /recommendations", requireAuth(serveWebFile("recommendations.html")))
	mux.Handle("GET /recommendations.html", requireAuth(serveWebFile("recommendations.html")))
	mux.Handle("GET /income", requireAuth(serveWebFile("income.html")))
	mux.Handle("GET /income.html", requireAuth(serveWebFile("income.html")))
	mux.Handle("GET /income.js", requireAuth(serveWebFile("income.js")))
	mux.Handle("GET /movements", requireAuth(serveWebFile("movements.html")))
	mux.Handle("GET /movements.html", requireAuth(serveWebFile("movements.html")))
	mux.Handle("GET /letters", requireAuth(serveWebFile("letters.html")))
	mux.Handle("GET /letters.html", requireAuth(serveWebFile("letters.html")))
	mux.Handle("GET /app.js", requireAuth(serveWebFile("app.js")))
	mux.Handle("GET /import-wizard.js", requireAuth(serveWebFile("import-wizard.js")))
	mux.Handle("GET /recommendations.js", requireAuth(serveWebFile("recommendations.js")))
	mux.Handle("GET /movements.js", requireAuth(serveWebFile("movements.js")))
	mux.Handle("GET /letters.js", requireAuth(serveWebFile("letters.js")))
	mux.Handle("GET /api/movements", requireAuth(http.HandlerFunc(movHandler.List)))
	mux.Handle("GET /api/letters", requireAuth(http.HandlerFunc(lettersHandler.List)))
	mux.Handle("GET /api/letters/{id}", requireAuth(http.HandlerFunc(lettersHandler.GetByID)))
	mux.Handle("GET /api/letters/{first}/{second}", requireAuth(http.HandlerFunc(lettersHandler.GetSubresource)))
	mux.Handle("GET /api/recommendations", requireAuth(http.HandlerFunc(recHandler.List)))
	mux.Handle("POST /api/recommendations", protectCSRF(requireAuth(http.HandlerFunc(recHandler.Create))))
	mux.Handle("PATCH /api/recommendations/{id}", protectCSRF(requireAuth(http.HandlerFunc(recHandler.UpdateStatus))))
	mux.Handle("DELETE /api/recommendations/{id}", protectCSRF(requireAuth(http.HandlerFunc(recHandler.Delete))))
	mux.Handle("GET /api/portfolio", requireAuth(portfolio.CachedHandler(portfolioCache)))
	mux.Handle("GET /api/portfolio/history", requireAuth(portfolio.CachedHistoryHandler(portfolioCache)))
	mux.Handle("GET /api/dates", requireAuth(portfolio.CachedDatesHandler(portfolioCache)))

	// Rotas exclusivas de manager (gestão de cartas mensais).
	mux.Handle("POST /api/letters", protectCSRF(requireManager(http.HandlerFunc(lettersHandler.Create))))
	mux.Handle("PUT /api/letters/{id}", protectCSRF(requireManager(http.HandlerFunc(lettersHandler.Update))))
	mux.Handle("DELETE /api/letters/{id}", protectCSRF(requireManager(http.HandlerFunc(lettersHandler.Delete))))
	mux.Handle("PUT /api/letters/{id}/pdf", protectCSRF(requireManager(http.HandlerFunc(lettersHandler.PutPDF))))
	mux.Handle("DELETE /api/letters/{id}/pdf", protectCSRF(requireManager(http.HandlerFunc(lettersHandler.DeletePDF))))
	mux.Handle("POST /api/letters/extract-pdf", protectCSRF(requireManager(http.HandlerFunc(lettersHandler.ExtractPDFUpload))))
	mux.Handle("POST /api/letters/{id}/extract-pdf", protectCSRF(requireManager(http.HandlerFunc(lettersHandler.ExtractPDFByID))))

	// Rotas exclusivas de owner.
	mux.Handle("GET /carteira.csv", requireOwner(serveWebFile("carteira.csv")))
	mux.Handle("POST /api/import", protectCSRF(requireOwner(http.HandlerFunc(imp.upload))))
	mux.Handle("POST /api/import/{token}/confirm", protectCSRF(requireOwner(http.HandlerFunc(imp.action))))
	mux.Handle("DELETE /api/import/{token}", protectCSRF(requireOwner(http.HandlerFunc(imp.action))))
	mux.Handle("POST /api/movements/import", protectCSRF(requireOwner(http.HandlerFunc(movHandler.Preview))))
	mux.Handle("POST /api/movements/import/{token}/confirm", protectCSRF(requireOwner(http.HandlerFunc(movHandler.Confirm))))
	mux.Handle("DELETE /api/movements/import/{token}", protectCSRF(requireOwner(http.HandlerFunc(movHandler.Discard))))
	mux.Handle("GET /users", requireOwner(serveWebFile("users.html")))
	mux.Handle("GET /users.html", requireOwner(serveWebFile("users.html")))
	mux.Handle("GET /users.js", requireOwner(serveWebFile("users.js")))
	mux.Handle("GET /api/users", requireOwner(http.HandlerFunc(authHandler.ListUsers)))
	mux.Handle("POST /api/users", protectCSRF(requireOwner(http.HandlerFunc(authHandler.CreateUser))))
	mux.Handle("PATCH /api/users/{id}", protectCSRF(requireOwner(http.HandlerFunc(authHandler.UpdateUser))))
	mux.Handle("POST /api/users/{id}/password", protectCSRF(requireOwner(http.HandlerFunc(authHandler.ResetPassword))))
	mux.Handle("DELETE /api/users/{id}", protectCSRF(requireOwner(http.HandlerFunc(authHandler.DeleteUser))))

	return mux
}
