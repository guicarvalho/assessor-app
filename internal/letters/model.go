package letters

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	StatusDraft     = "draft"
	StatusPublished = "published"

	FilterStatusAll    = "all"
	FilterStatusUnread = "unread"
	FilterStatusRead   = "read"
	FilterStatusDraft  = "draft"

	MaxPDFSizeBytes = 15728640 // 15 MiB
	PDFContentType  = "application/pdf"
)

var (
	ErrNotFound     = errors.New("carta não encontrada")
	ErrConflict     = errors.New("já existe uma carta para esta competência")
	ErrInvalidInput = errors.New("dados inválidos")
	ErrImmutable    = errors.New("cartas publicadas não podem ser excluídas nem revertidas para rascunho")
	ErrPDFTooLarge  = errors.New("o arquivo PDF excede o limite de 15 MB")

	competenceRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
	pdfMagic     = []byte("%PDF-")
)

// ConflictError representa conflito de unicidade de competência com referência à carta existente.
type ConflictError struct {
	ExistingID string
	Competence string
}

func (e *ConflictError) Error() string {
	return ErrConflict.Error()
}

func (e *ConflictError) Unwrap() error {
	return ErrConflict
}

// LetterPDF representa os metadados do anexo PDF de uma carta.
type LetterPDF struct {
	Filename   string    `json:"filename"`
	SizeBytes  int       `json:"size_bytes"`
	UploadedAt time.Time `json:"uploaded_at"`
}

// LetterPDFMeta representa os metadados do anexo PDF armazenado no object storage.
type LetterPDFMeta struct {
	Filename    string
	ContentType string
	SizeBytes   int
	ObjectKey   string
	UploadedAt  time.Time
}

// LetterSummary representa o DTO de listagem e cabeçalho de uma carta mensal.
type LetterSummary struct {
	ID                   string     `json:"id"`
	Competence           string     `json:"competence"`
	Title                string     `json:"title"`
	ExecutiveSummary     string     `json:"executive_summary"`
	ExecutiveSummaryText string     `json:"executive_summary_text"`
	Status               string     `json:"status"`
	AuthorName           string     `json:"author_name"`
	PublishedAt          *time.Time `json:"published_at"`
	OwnerReadAt          *time.Time `json:"owner_read_at"`
	HasPDF               bool       `json:"has_pdf"`
	PDFFilename          *string    `json:"pdf_filename"`
	PDFSizeBytes         int        `json:"pdf_size_bytes"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// LetterDetail estende LetterSummary com as seções completas e metadados do PDF.
type LetterDetail struct {
	LetterSummary
	GlobalScenario    string     `json:"global_scenario"`
	NationalScenario  string     `json:"national_scenario"`
	PortfolioStrategy string     `json:"portfolio_strategy"`
	PDF               *LetterPDF `json:"pdf"`
}

// CompetenceLetter representa o resumo enxuto retornado no destaque da Visão geral.
type CompetenceLetter struct {
	ID          string     `json:"id"`
	Competence  string     `json:"competence"`
	Title       string     `json:"title"`
	PublishedAt *time.Time `json:"published_at"`
	OwnerReadAt *time.Time `json:"owner_read_at"`
}

// SummaryKPIs representa os indicadores globais da tela de Cartas mensais.
type SummaryKPIs struct {
	Year                   int        `json:"year"`
	PublishedInYear        int        `json:"published_in_year"`
	LatestPublishedAt      *time.Time `json:"latest_published_at"`
	UnreadCount            int        `json:"unread_count"`
	LatestUnreadCompetence *string    `json:"latest_unread_competence"`
	DraftCount             *int       `json:"draft_count,omitempty"`
}

// ListFilter define os parâmetros de filtragem e perfil para listagem de cartas.
type ListFilter struct {
	Year   *int
	Status string
	Role   string
}

// ListResult representa a resposta da listagem de cartas com destaque e KPIs.
type ListResult struct {
	Letters           []LetterSummary `json:"letters"`
	HighlightedUnread *LetterSummary  `json:"highlighted_unread"`
	Summary           SummaryKPIs     `json:"summary"`
	AvailableYears    []int           `json:"available_years"`
}

// ExtractedLetter representa o conteúdo extraído de um PDF via IA.
type ExtractedLetter struct {
	Title             string `json:"title"`
	ExecutiveSummary  string `json:"executive_summary"`
	GlobalScenario    string `json:"global_scenario"`
	NationalScenario  string `json:"national_scenario"`
	PortfolioStrategy string `json:"portfolio_strategy"`
}

// SaveInput representa o payload de criação ou atualização de carta.
type SaveInput struct {
	Competence        string `json:"competence"`
	Title             string `json:"title"`
	ExecutiveSummary  string `json:"executive_summary"`
	GlobalScenario    string `json:"global_scenario"`
	NationalScenario  string `json:"national_scenario"`
	PortfolioStrategy string `json:"portfolio_strategy"`
	Status            string `json:"status"`
}

// IsValidCompetence valida o formato AAAA-MM.
func IsValidCompetence(comp string) bool {
	return competenceRe.MatchString(comp)
}

// IsValidStatus indica se o status da carta é canônico (draft ou published).
func IsValidStatus(status string) bool {
	return status == StatusDraft || status == StatusPublished
}

// IsValidFilterStatus indica se o filtro de situação da listagem é válido.
func IsValidFilterStatus(status string) bool {
	switch status {
	case "", FilterStatusAll, FilterStatusUnread, FilterStatusRead, FilterStatusDraft:
		return true
	default:
		return false
	}
}

// HasAnyTextSection indica se ao menos uma das três seções editoriais possui texto visível.
func HasAnyTextSection(globalScenario, nationalScenario, portfolioStrategy string) bool {
	return PlainText(globalScenario) != "" ||
		PlainText(nationalScenario) != "" ||
		PlainText(portfolioStrategy) != ""
}

// ValidateTransition verifica se a mudança de estado respeita a irreversibilidade da publicação.
func ValidateTransition(currentStatus, nextStatus string) error {
	if currentStatus == StatusPublished && nextStatus == StatusDraft {
		return ErrImmutable
	}
	return nil
}

// ValidateSaveInput normaliza, sanitiza e valida os campos de criação/atualização da carta.
func ValidateSaveInput(in SaveInput, hasPDF bool) (SaveInput, error) {
	comp := strings.TrimSpace(in.Competence)
	if !IsValidCompetence(comp) {
		return SaveInput{}, fmt.Errorf("%w: competência deve estar no formato AAAA-MM", ErrInvalidInput)
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		return SaveInput{}, fmt.Errorf("%w: título é obrigatório", ErrInvalidInput)
	}

	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = StatusDraft
	}
	if !IsValidStatus(status) {
		return SaveInput{}, fmt.Errorf("%w: situação inválida", ErrInvalidInput)
	}

	out := SaveInput{
		Competence:        comp,
		Title:             title,
		ExecutiveSummary:  SanitizeHTML(in.ExecutiveSummary),
		GlobalScenario:    SanitizeHTML(in.GlobalScenario),
		NationalScenario:  SanitizeHTML(in.NationalScenario),
		PortfolioStrategy: SanitizeHTML(in.PortfolioStrategy),
		Status:            status,
	}

	if out.Status == StatusPublished {
		if PlainText(out.ExecutiveSummary) == "" {
			return SaveInput{}, fmt.Errorf("%w: resumo executivo é obrigatório para publicar", ErrInvalidInput)
		}
		if !hasPDF && !HasAnyTextSection(out.GlobalScenario, out.NationalScenario, out.PortfolioStrategy) {
			return SaveInput{}, fmt.Errorf("%w: informe ao menos uma seção de texto ou anexe um PDF para publicar", ErrInvalidInput)
		}
	}

	return out, nil
}

// ValidatePDF valida nome (.pdf), tamanho (> 0 e <= 15 MiB) e assinatura mágica (%PDF-).
func ValidatePDF(filename string, data []byte) (string, error) {
	cleanName := strings.TrimSpace(filepath.Base(strings.ReplaceAll(filename, "\\", "/")))
	if cleanName == "" || cleanName == "." || cleanName == "/" || !strings.HasSuffix(strings.ToLower(cleanName), ".pdf") {
		return "", fmt.Errorf("%w: envie um arquivo com extensão .pdf", ErrInvalidInput)
	}
	if len(data) == 0 {
		return "", fmt.Errorf("%w: arquivo PDF vazio", ErrInvalidInput)
	}
	if len(data) > MaxPDFSizeBytes {
		return "", ErrPDFTooLarge
	}
	if !bytes.HasPrefix(data, pdfMagic) {
		return "", fmt.Errorf("%w: arquivo não possui assinatura PDF válida", ErrInvalidInput)
	}
	return cleanName, nil
}
