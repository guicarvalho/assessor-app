package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"assessor/internal/csvimport"
	"assessor/internal/exchange"
	"assessor/internal/money"
	"assessor/internal/pdfimport"
	"assessor/internal/store"
)

type preview struct {
	date, hash string
	version    int64
	created    time.Time
	positions  []store.Position
	rates      []store.Rate
}
type imports struct {
	db         *sql.DB
	mu         sync.Mutex
	pending    map[string]preview
	extractPDF func(ctx context.Context, filename string, pdfData []byte) ([][]string, error)
	onConfirm  func()
}

func jsonReply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func previewFields(headers, row []string) map[string]string {
	fields := make(map[string]string, len(headers))
	for i, header := range headers {
		if i < len(row) {
			fields[header] = row[i]
		} else {
			fields[header] = ""
		}
	}
	return fields
}
func previewRows(rows [][]string) []map[string]string {
	if len(rows) < 2 {
		return []map[string]string{}
	}
	out := make([]map[string]string, 0, len(rows)-1)
	for _, row := range rows[1:] {
		out = append(out, previewFields(rows[0], row))
	}
	return out
}
func pdfErrorStatus(err error) int {
	switch {
	case errors.Is(err, pdfimport.ErrMissingConfig):
		return http.StatusServiceUnavailable
	case errors.Is(err, pdfimport.ErrUnreadablePDF):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusBadGateway
	}
}
func rateUnavailable(rate exchange.Rate, err error) bool { return err != nil || rate.Value == nil }
func (s *imports) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	file, header, err := r.FormFile("arquivo")
	if err != nil {
		jsonReply(w, 400, map[string]any{"error": "Selecione um arquivo válido"})
		return
	}
	defer file.Close()

	var rows [][]string
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(header.Filename))) {
	case ".csv":
		rows, err = csvimport.Read(file)
		if err != nil {
			jsonReply(w, 400, map[string]any{"error": err.Error()})
			return
		}
	case ".pdf":
		pdfData, err := io.ReadAll(file)
		if err != nil {
			jsonReply(w, 400, map[string]any{"error": "Selecione um arquivo válido"})
			return
		}
		if s.extractPDF == nil {
			jsonReply(w, http.StatusServiceUnavailable, map[string]any{"error": pdfimport.ErrMissingConfig.Error()})
			return
		}
		rows, err = s.extractPDF(r.Context(), header.Filename, pdfData)
		if err != nil {
			log.Printf("import: pdf extraction failed filename=%q status=%d err=%v", header.Filename, pdfErrorStatus(err), err)
			jsonReply(w, pdfErrorStatus(err), map[string]any{"error": err.Error()})
			return
		}
		original := previewRows(rows)
		if err := csvimport.ValidateRows(rows); err != nil {
			log.Printf("import: pdf validation failed filename=%q err=%v", header.Filename, err)
			jsonReply(w, http.StatusOK, map[string]any{
				"token":       "",
				"rows":        original,
				"warnings":    []string{},
				"errors":      []string{err.Error()},
				"totals":      map[string]any{},
				"replacement": false,
			})
			return
		}
	default:
		jsonReply(w, 400, map[string]any{"error": "Formato de arquivo inválido: envie um arquivo .csv ou .pdf"})
		return
	}
	s.respondPreview(w, r, rows)
}
func (s *imports) respondPreview(w http.ResponseWriter, r *http.Request, rows [][]string) {
	indexes := map[string]int{}
	for i, h := range rows[0] {
		indexes[h] = i
	}
	get := func(row []string, k string) string {
		if i, ok := indexes[k]; ok {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	optional := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	p := preview{date: get(rows[1], "data_base"), created: time.Now()}
	original := []map[string]string{}
	currencies := map[string]bool{}
	totals := map[string][]string{}
	for _, row := range rows[1:] {
		v := strings.ReplaceAll(get(row, "valor_mercado"), ",", ".")
		pos := store.Position{Institution: get(row, "instituicao"), Account: get(row, "conta"), AssetID: get(row, "ativo_id"), Asset: get(row, "ativo"), Class: get(row, "classe"), Currency: get(row, "moeda"), MarketValue: v, Issuer: optional(get(row, "emissor")), Country: optional(get(row, "pais")), Quantity: optional(strings.ReplaceAll(get(row, "quantidade"), ",", ".")), AveragePrice: optional(strings.ReplaceAll(get(row, "preco_medio"), ",", "."))}
		p.positions = append(p.positions, pos)
		currencies[pos.Currency] = true
		totals[pos.Institution+" / "+pos.Account] = append(totals[pos.Institution+" / "+pos.Account], pos.Currency+" "+pos.MarketValue)
		original = append(original, previewFields(rows[0], row))
	}
	sort.Slice(p.positions, func(i, j int) bool {
		a, b := p.positions[i], p.positions[j]
		return a.Institution+"\x00"+a.Account+"\x00"+a.AssetID < b.Institution+"\x00"+b.Account+"\x00"+b.AssetID
	})
	b, _ := json.Marshal(p.positions)
	hash := sha256.Sum256(b)
	p.hash = hex.EncodeToString(hash[:])
	warnings := []string{}
	if s.db != nil {
		err := s.db.QueryRowContext(r.Context(), "SELECT version FROM portfolio_snapshots WHERE data_base=$1", p.date).Scan(&p.version)
		if err != nil && err != sql.ErrNoRows {
			jsonReply(w, 500, map[string]string{"error": "Erro ao consultar carteira"})
			return
		}
		previous, err := s.db.QueryContext(r.Context(), `SELECT DISTINCT institution, account FROM portfolio_positions WHERE data_base = (SELECT max(data_base) FROM portfolio_snapshots WHERE data_base <= $1)`, p.date)
		if err != nil {
			jsonReply(w, 500, map[string]string{"error": "Erro ao verificar contas anteriores"})
			return
		}
		for previous.Next() {
			var institution, account string
			if err := previous.Scan(&institution, &account); err != nil {
				previous.Close()
				jsonReply(w, 500, map[string]string{"error": "Erro ao verificar contas anteriores"})
				return
			}
			if _, ok := totals[institution+" / "+account]; !ok {
				warnings = append(warnings, "Conta ausente: "+institution+" / "+account)
			}
		}
		if err := previous.Err(); err != nil {
			previous.Close()
			jsonReply(w, 500, map[string]string{"error": "Erro ao verificar contas anteriores"})
			return
		}
		previous.Close()
	}
	date, _ := time.Parse("2006-01-02", p.date)
	for currency := range currencies {
		rate, e := (exchange.Client{}).Latest(r.Context(), currency, date)
		if rateUnavailable(rate, e) {
			warnings = append(warnings, "Cotação indisponível para "+currency)
		}
		p.rates = append(p.rates, store.Rate{Currency: currency, Source: rate.Source, Value: rate.Value, EffectiveDate: rate.EffectiveDate})
	}
	accountTotals := map[string]*big.Rat{}
	accountPending := map[string]bool{}
	for _, pos := range p.positions {
		key := pos.Institution + " / " + pos.Account
		if accountTotals[key] == nil {
			accountTotals[key] = new(big.Rat)
		}
		var rate *string
		for _, item := range p.rates {
			if item.Currency == pos.Currency {
				rate = item.Value
				break
			}
		}
		if rate == nil {
			accountPending[key] = true
			continue
		}
		converted, err := money.Convert(pos.MarketValue, *rate)
		if err != nil {
			jsonReply(w, 500, map[string]string{"error": "Erro ao calcular totais"})
			return
		}
		value, ok := new(big.Rat).SetString(converted)
		if !ok {
			jsonReply(w, 500, map[string]string{"error": "Erro ao calcular totais"})
			return
		}
		accountTotals[key].Add(accountTotals[key], value)
	}
	summary := map[string]any{}
	for key, value := range accountTotals {
		summary[key] = map[string]any{"subtotal_conhecido_brl": value.FloatString(2), "completo": !accountPending[key]}
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		jsonReply(w, 500, map[string]string{"error": "Erro ao criar prévia"})
		return
	}
	token := hex.EncodeToString(tokenBytes)
	s.mu.Lock()
	for key, item := range s.pending {
		if time.Since(item.created) > time.Hour {
			delete(s.pending, key)
		}
	}
	s.pending[token] = p
	s.mu.Unlock()
	jsonReply(w, 200, map[string]any{"token": token, "rows": original, "warnings": warnings, "errors": []string{}, "rates": p.rates, "totals": summary, "replacement": p.version > 0})
}
func (s *imports) action(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pending[token]
	if !ok || time.Since(p.created) > time.Hour {
		delete(s.pending, token)
		jsonReply(w, 404, map[string]string{"error": "Prévia não encontrada"})
		return
	}
	if r.Method == http.MethodDelete {
		delete(s.pending, token)
		jsonReply(w, 200, map[string]bool{"ok": true})
		return
	}
	var req struct {
		Replace bool   `json:"replace"`
		Mode    string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonReply(w, 400, map[string]string{"error": "Confirmação inválida"})
		return
	}
	var err error
	if req.Mode == "append" {
		err = store.Append(r.Context(), s.db, p.date, p.hash, p.version, p.positions, p.rates)
	} else {
		err = store.Confirm(r.Context(), s.db, p.date, p.hash, p.version, req.Replace || req.Mode == "replace", p.positions, p.rates)
	}
	if err != nil {
		jsonReply(w, 409, map[string]string{"error": fmt.Sprint(err)})
		return
	}
	delete(s.pending, token)
	if s.onConfirm != nil {
		s.onConfirm()
	}
	jsonReply(w, 200, map[string]bool{"ok": true})
}
