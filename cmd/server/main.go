package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"

	"assessor/internal/pdfimport"
	"assessor/internal/portfolio"
	"assessor/internal/store"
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
	mux := http.NewServeMux()
	mux.Handle("/api/portfolio", portfolio.Handler(db))
	mux.Handle("/api/portfolio/history", portfolio.HistoryHandler(db))
	mux.Handle("/mcp", portfolio.MCPHandler(db))
	mux.HandleFunc("GET /positions", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "web/positions.html") })
	mux.HandleFunc("GET /import", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/positions#import-section", http.StatusPermanentRedirect)
	})
	pdfClient := pdfimport.NewClientFromEnv()
	imports := &imports{db: db, pending: map[string]preview{}, extractPDF: pdfClient.Extract}
	mux.HandleFunc("POST /api/import", imports.upload)
	mux.HandleFunc("POST /api/import/{token}/confirm", imports.action)
	mux.HandleFunc("DELETE /api/import/{token}", imports.action)
	mux.HandleFunc("GET /api/dates", func(w http.ResponseWriter, r *http.Request) {
		dates, err := store.Dates(r.Context(), db)
		if err != nil {
			http.Error(w, "Não foi possível consultar datas", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dates)
	})
	mux.Handle("/", http.FileServer(http.Dir("web")))
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
