package portfolio

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"assessor/internal/exchange"
)

func Handler(db *sql.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/portfolio" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		date := r.URL.Query().Get("date")
		if date != "" {
			if _, err := time.Parse("2006-01-02", date); err != nil {
				http.Error(w, "Data inválida", http.StatusBadRequest)
				return
			}
		}
		result, err := Read(r.Context(), db, date, exchange.Client{})
		if err != nil {
			http.Error(w, "Não foi possível consultar a carteira", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
}

// CachedHandler expõe GET /api/portfolio usando CachedService e aceitando refresh=1/true na visão atual.
func CachedHandler(svc *CachedService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/portfolio" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		date := r.URL.Query().Get("date")
		if date != "" {
			if _, err := time.Parse("2006-01-02", date); err != nil {
				http.Error(w, "Data inválida", http.StatusBadRequest)
				return
			}
		}
		forceRefresh := date == "" && parseRefreshParam(r)
		result, err := svc.Portfolio(r.Context(), date, forceRefresh)
		if err != nil {
			http.Error(w, "Não foi possível consultar a carteira", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
}

// CachedHistoryHandler expõe GET /api/portfolio/history usando CachedService.
func CachedHistoryHandler(svc *CachedService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/portfolio/history" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		before := r.URL.Query().Get("to")
		if before != "" {
			if _, err := time.Parse("2006-01-02", before); err != nil {
				http.Error(w, "Data inválida", http.StatusBadRequest)
				return
			}
		}
		points, err := svc.History(r.Context(), before)
		if err != nil {
			http.Error(w, "Não foi possível consultar o histórico", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(points)
	})
}

// CachedDatesHandler expõe GET /api/dates usando CachedService.
func CachedDatesHandler(svc *CachedService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/dates" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		dates, err := svc.Dates(r.Context())
		if err != nil {
			http.Error(w, "Não foi possível consultar datas", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dates)
	})
}

func parseRefreshParam(r *http.Request) bool {
	v := r.URL.Query().Get("refresh")
	return v == "1" || v == "true"
}
