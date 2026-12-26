package letters

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"assessor/internal/auth"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func openLettersTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não configurada")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	var name string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name); err != nil || name != "assessor_test" {
		t.Fatal("banco assessor_test isolado obrigatório")
	}
	if _, err := db.ExecContext(ctx, `TRUNCATE TABLE manager_letter_pdfs, manager_letters, user_sessions, users CASCADE`); err != nil {
		t.Fatalf("falha ao limpar tabelas de teste: %v", err)
	}
	return db
}

func intPtr(v int) *int {
	return &v
}

func TestSQLStoreFullLifecycle(t *testing.T) {
	db := openLettersTestDB(t)
	ctx := context.Background()

	manager, err := auth.CreateUser(ctx, db, "Gestor Teste", "gestor@example.com", "senha123", auth.RoleManager)
	if err != nil {
		t.Fatalf("CreateUser manager: %v", err)
	}

	s := NewSQLStore(db)
	validPDF := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	replacedPDF := []byte("%PDF-1.7\n%updated\n%%EOF\n")

	// 1. Criação de rascunho
	draft2026, err := s.Create(ctx, SaveInput{
		Competence: "2026-12",
		Title:      "Rascunho dezembro",
		Status:     StatusDraft,
	}, manager.ID, manager.Name)
	if err != nil {
		t.Fatalf("Create draft2026: %v", err)
	}
	if draft2026.Status != StatusDraft || draft2026.PublishedAt != nil || draft2026.OwnerReadAt != nil {
		t.Fatalf("unexpected draft state: %+v", draft2026)
	}

	// 2. Conflito de competência duplicada retorna ErrConflict com existing_id
	_, err = s.Create(ctx, SaveInput{
		Competence: "2026-12",
		Title:      "Duplicada",
		Status:     StatusDraft,
	}, manager.ID, manager.Name)
	var ce *ConflictError
	if !errors.Is(err, ErrConflict) || !errors.As(err, &ce) || ce.ExistingID != draft2026.ID || ce.Competence != "2026-12" {
		t.Fatalf("duplicate Create err = %v, want ConflictError(%s, 2026-12)", err, draft2026.ID)
	}

	// 3. Cria duas cartas publicadas em anos distintos (2025-11 e 2026-11)
	pub2025, err := s.Create(ctx, SaveInput{
		Competence:       "2025-11",
		Title:            "Carta novembro 2025",
		ExecutiveSummary: "<p>Resumo <strong>2025</strong></p>",
		GlobalScenario:   "<p>Cenário global 2025</p>",
		Status:           StatusPublished,
	}, manager.ID, manager.Name)
	if err != nil {
		t.Fatalf("Create pub2025: %v", err)
	}

	pub2026, err := s.Create(ctx, SaveInput{
		Competence:       "2026-11",
		Title:            "Carta novembro 2026",
		ExecutiveSummary: "<p>Resumo <em>2026</em></p>",
		NationalScenario: "<p>Cenário nacional 2026</p>",
		Status:           StatusPublished,
	}, manager.ID, manager.Name)
	if err != nil {
		t.Fatalf("Create pub2026: %v", err)
	}

	// 4. GetByCompetence retorna apenas published e não marca leitura
	compDraft, err := s.GetByCompetence(ctx, "2026-12")
	if err != nil || compDraft != nil {
		t.Fatalf("GetByCompetence draft = (%+v, %v), want (nil, nil)", compDraft, err)
	}
	compPub, err := s.GetByCompetence(ctx, "2026-11")
	if err != nil || compPub == nil || compPub.ID != pub2026.ID || compPub.OwnerReadAt != nil {
		t.Fatalf("GetByCompetence published = (%+v, %v)", compPub, err)
	}

	// 5. GetByID respeita isolamento de rascunho para owner
	if _, err := s.GetByID(ctx, draft2026.ID, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("owner GetByID draft err = %v, want ErrNotFound", err)
	}
	if _, err := s.GetByID(ctx, draft2026.ID, true); err != nil {
		t.Fatalf("manager GetByID draft err: %v", err)
	}

	// 6. Listagem sem year (todos os anos) para manager vs owner
	mgrAll, err := s.List(ctx, ListFilter{Role: auth.RoleManager})
	if err != nil {
		t.Fatalf("List manager all: %v", err)
	}
	if len(mgrAll.Letters) != 3 {
		t.Fatalf("manager all len = %d, want 3", len(mgrAll.Letters))
	}
	if mgrAll.Letters[0].Competence != "2026-12" || mgrAll.Letters[1].Competence != "2026-11" || mgrAll.Letters[2].Competence != "2025-11" {
		t.Fatalf("unexpected ordering: %+v", mgrAll.Letters)
	}
	if mgrAll.HighlightedUnread == nil || mgrAll.HighlightedUnread.ID != pub2026.ID {
		t.Fatalf("highlighted_unread = %+v, want %s", mgrAll.HighlightedUnread, pub2026.ID)
	}
	if mgrAll.Summary.Year != time.Now().UTC().Year() {
		t.Fatalf("summary.Year = %d, want current year %d", mgrAll.Summary.Year, time.Now().UTC().Year())
	}
	if mgrAll.Summary.UnreadCount != 2 || mgrAll.Summary.DraftCount == nil || *mgrAll.Summary.DraftCount != 1 {
		t.Fatalf("unexpected manager summary: %+v", mgrAll.Summary)
	}
	if len(mgrAll.AvailableYears) != 2 || mgrAll.AvailableYears[0] != 2026 || mgrAll.AvailableYears[1] != 2025 {
		t.Fatalf("available_years = %v, want [2026 2025]", mgrAll.AvailableYears)
	}

	// Owner com status=draft recebe lista vazia, sem draft_count, mas summary e highlighted_unread globais preservados
	ownerDrafts, err := s.List(ctx, ListFilter{Role: auth.RoleOwner, Status: FilterStatusDraft})
	if err != nil {
		t.Fatalf("List owner draft: %v", err)
	}
	if len(ownerDrafts.Letters) != 0 {
		t.Fatalf("owner draft len = %d, want 0", len(ownerDrafts.Letters))
	}
	if ownerDrafts.Summary.DraftCount != nil {
		t.Fatalf("owner draft_count should be nil, got %d", *ownerDrafts.Summary.DraftCount)
	}
	if ownerDrafts.HighlightedUnread == nil || ownerDrafts.HighlightedUnread.ID != pub2026.ID {
		t.Fatalf("owner global highlighted_unread = %+v, want %s", ownerDrafts.HighlightedUnread, pub2026.ID)
	}

	// Filtro por ano 2025 mantém summary global (unread_count=2, draft_count=1) e published_in_year=1
	mgr2025, err := s.List(ctx, ListFilter{Role: auth.RoleManager, Year: intPtr(2025), Status: FilterStatusAll})
	if err != nil {
		t.Fatalf("List manager 2025: %v", err)
	}
	if len(mgr2025.Letters) != 1 || mgr2025.Letters[0].ID != pub2025.ID {
		t.Fatalf("manager 2025 letters = %+v", mgr2025.Letters)
	}
	if mgr2025.Summary.Year != 2025 || mgr2025.Summary.PublishedInYear != 1 || mgr2025.Summary.UnreadCount != 2 {
		t.Fatalf("unexpected 2025 summary: %+v", mgr2025.Summary)
	}

	// 7. MarkOwnerRead idempotente preserva timestamp inicial
	read1, err := s.MarkOwnerRead(ctx, pub2026.ID)
	if err != nil {
		t.Fatalf("MarkOwnerRead first: %v", err)
	}
	if read1.OwnerReadAt == nil {
		t.Fatalf("expected OwnerReadAt to be set")
	}
	firstReadAt := *read1.OwnerReadAt

	time.Sleep(15 * time.Millisecond)
	read2, err := s.MarkOwnerRead(ctx, pub2026.ID)
	if err != nil {
		t.Fatalf("MarkOwnerRead second: %v", err)
	}
	if read2.OwnerReadAt == nil || !read2.OwnerReadAt.Equal(firstReadAt) {
		t.Fatalf("OwnerReadAt changed on second read: %v vs %v", read2.OwnerReadAt, firstReadAt)
	}

	// MarkOwnerRead em rascunho retorna ErrNotFound
	if _, err := s.MarkOwnerRead(ctx, draft2026.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("MarkOwnerRead draft err = %v, want ErrNotFound", err)
	}

	// Marca também pub2025 como lida -> highlighted_unread passa a ser nil
	if _, err := s.MarkOwnerRead(ctx, pub2025.ID); err != nil {
		t.Fatalf("MarkOwnerRead pub2025: %v", err)
	}
	afterAllRead, err := s.List(ctx, ListFilter{Role: auth.RoleOwner, Status: FilterStatusRead})
	if err != nil {
		t.Fatalf("List owner read: %v", err)
	}
	if len(afterAllRead.Letters) != 2 || afterAllRead.HighlightedUnread != nil || afterAllRead.Summary.UnreadCount != 0 {
		t.Fatalf("afterAllRead unexpected: letters=%d highlighted=%+v summary=%+v", len(afterAllRead.Letters), afterAllRead.HighlightedUnread, afterAllRead.Summary)
	}

	// 8. Metadados de PDF (UpsertPDFMeta, GetPDFMeta, DeletePDFMeta) sem dados binários no DB
	keyV1 := NewObjectKey(draft2026.ID)
	pdfMeta, oldKey, err := s.UpsertPDFMeta(ctx, draft2026.ID, "carta-dez.pdf", keyV1, len(validPDF))
	if err != nil {
		t.Fatalf("UpsertPDFMeta draft: %v", err)
	}
	if oldKey != "" {
		t.Fatalf("first UpsertPDFMeta oldKey = %q, want empty", oldKey)
	}
	if pdfMeta.Filename != "carta-dez.pdf" || pdfMeta.SizeBytes != len(validPDF) {
		t.Fatalf("unexpected pdfMeta: %+v", pdfMeta)
	}

	// Carta inexistente retorna ErrNotFound (FK 23503)
	if _, _, err := s.UpsertPDFMeta(ctx, "00000000-0000-0000-0000-000000000000", "x.pdf", NewObjectKey("missing"), 12); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpsertPDFMeta missing letter err = %v, want ErrNotFound", err)
	}

	// Owner não acessa PDF de rascunho
	if _, err := s.GetPDFMeta(ctx, draft2026.ID, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("owner GetPDFMeta draft err = %v, want ErrNotFound", err)
	}
	// Substituição do PDF retorna oldKey = keyV1
	keyV2 := NewObjectKey(draft2026.ID)
	_, oldKey, err = s.UpsertPDFMeta(ctx, draft2026.ID, "carta-dez-v2.pdf", keyV2, len(replacedPDF))
	if err != nil {
		t.Fatalf("UpsertPDFMeta replace: %v", err)
	}
	if oldKey != keyV1 {
		t.Fatalf("replace oldKey = %q, want %q", oldKey, keyV1)
	}
	gotPDF, err := s.GetPDFMeta(ctx, draft2026.ID, true)
	if err != nil || gotPDF.Filename != "carta-dez-v2.pdf" || gotPDF.ObjectKey != keyV2 || gotPDF.SizeBytes != len(replacedPDF) {
		t.Fatalf("GetPDFMeta replaced = (%+v, %v)", gotPDF, err)
	}

	// Publica rascunho apenas com resumo + PDF (sem seções de texto)
	publishedFromDraft, err := s.Update(ctx, draft2026.ID, SaveInput{
		Competence:       "2026-12",
		Title:            "Carta dezembro publicada",
		ExecutiveSummary: "<p>Confira o PDF anexo.</p>",
		Status:           StatusPublished,
	})
	if err != nil {
		t.Fatalf("Update draft -> published with PDF: %v", err)
	}
	if publishedFromDraft.Status != StatusPublished || publishedFromDraft.PublishedAt == nil || !publishedFromDraft.HasPDF {
		t.Fatalf("unexpected publishedFromDraft: %+v", publishedFromDraft)
	}

	// Rejeita remoção de PDF quando carta publicada não tem seções de texto
	if _, err := s.DeletePDFMeta(ctx, publishedFromDraft.ID); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("DeletePDFMeta invalidating published err = %v, want ErrInvalidInput", err)
	}

	// DeletePDFMeta em carta inexistente retorna ErrNotFound
	if _, err := s.DeletePDFMeta(ctx, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeletePDFMeta missing err = %v, want ErrNotFound", err)
	}

	// DeletePDFMeta idempotente quando carta existe sem PDF
	removedKey, err := s.DeletePDFMeta(ctx, pub2025.ID)
	if err != nil || removedKey != "" {
		t.Fatalf("DeletePDFMeta idempotent = (%q, %v), want (\"\", nil)", removedKey, err)
	}

	// Rejeita reversão published -> draft e exclusão de carta publicada
	if _, err := s.Update(ctx, publishedFromDraft.ID, SaveInput{
		Competence:       "2026-12",
		Title:            "Tentativa reverter",
		ExecutiveSummary: "<p>Resumo</p>",
		Status:           StatusDraft,
	}); !errors.Is(err, ErrImmutable) {
		t.Fatalf("Update published -> draft err = %v, want ErrImmutable", err)
	}
	if _, err := s.Delete(ctx, publishedFromDraft.ID); !errors.Is(err, ErrImmutable) {
		t.Fatalf("Delete published err = %v, want ErrImmutable", err)
	}

	// Edição de publicada: colisão de competência retorna ErrConflict com existing_id
	_, err = s.Update(ctx, publishedFromDraft.ID, SaveInput{
		Competence:       "2026-11",
		Title:            "Colisão",
		ExecutiveSummary: "<p>Resumo</p>",
		GlobalScenario:   "<p>Texto</p>",
		Status:           StatusPublished,
	})
	ce = nil
	if !errors.Is(err, ErrConflict) || !errors.As(err, &ce) || ce.ExistingID != pub2026.ID || ce.Competence != "2026-11" {
		t.Fatalf("Update competence collision err = %v, want ConflictError(%s, 2026-11)", err, pub2026.ID)
	}

	// Edita publicada adicionando texto e alterando competência para 2027-01, depois remove PDF retornando object_key
	editedPub, err := s.Update(ctx, publishedFromDraft.ID, SaveInput{
		Competence:        "2027-01",
		Title:             "Carta janeiro 2027",
		ExecutiveSummary:  "<p>Resumo atualizado</p>",
		PortfolioStrategy: "<p>Estratégia atualizada</p>",
		Status:            StatusPublished,
	})
	if err != nil || editedPub.Competence != "2027-01" {
		t.Fatalf("Update published competence = (%+v, %v)", editedPub, err)
	}
	deletedKey, err := s.DeletePDFMeta(ctx, editedPub.ID)
	if err != nil || deletedKey != keyV2 {
		t.Fatalf("DeletePDFMeta with text section = (%q, %v), want (%q, nil)", deletedKey, err, keyV2)
	}

	// 9. Exclusão de rascunho remove PDF em cascata e retorna object_key
	tempDraft, err := s.Create(ctx, SaveInput{
		Competence: "2027-02",
		Title:      "Rascunho temporário",
		Status:     StatusDraft,
	}, manager.ID, manager.Name)
	if err != nil {
		t.Fatalf("Create tempDraft: %v", err)
	}
	tempKey := NewObjectKey(tempDraft.ID)
	if _, _, err := s.UpsertPDFMeta(ctx, tempDraft.ID, "temp.pdf", tempKey, len(validPDF)); err != nil {
		t.Fatalf("UpsertPDFMeta tempDraft: %v", err)
	}
	cascadeKey, err := s.Delete(ctx, tempDraft.ID)
	if err != nil || cascadeKey != tempKey {
		t.Fatalf("Delete tempDraft = (%q, %v), want (%q, nil)", cascadeKey, err, tempKey)
	}
	var pdfCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM manager_letter_pdfs WHERE letter_id = $1`, tempDraft.ID).Scan(&pdfCount); err != nil {
		t.Fatalf("count pdfs: %v", err)
	}
	if pdfCount != 0 {
		t.Fatalf("expected cascade delete of PDF, got %d", pdfCount)
	}

	// Exclusão de rascunho sem PDF retorna ("", nil)
	noPDFDraft, err := s.Create(ctx, SaveInput{
		Competence: "2027-03",
		Title:      "Rascunho sem PDF",
		Status:     StatusDraft,
	}, manager.ID, manager.Name)
	if err != nil {
		t.Fatalf("Create noPDFDraft: %v", err)
	}
	emptyKey, err := s.Delete(ctx, noPDFDraft.ID)
	if err != nil || emptyKey != "" {
		t.Fatalf("Delete noPDFDraft = (%q, %v), want (\"\", nil)", emptyKey, err)
	}

	// Exclusão de carta inexistente retorna ErrNotFound
	if _, err := s.Delete(ctx, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete missing err = %v, want ErrNotFound", err)
	}
}
