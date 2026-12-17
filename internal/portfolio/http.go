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
