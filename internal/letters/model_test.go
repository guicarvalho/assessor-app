package letters

import (
	"bytes"
	"errors"
	"testing"
)

func TestIsValidCompetence(t *testing.T) {
	valid := []string{"2026-01", "2026-12", "1999-09", "2030-06"}
	for _, c := range valid {
		if !IsValidCompetence(c) {
			t.Fatalf("IsValidCompetence(%q) = false, want true", c)
		}
	}

	invalid := []string{"", "2026-00", "2026-13", "26-12", "2026-1", "2026/12", "abcd-01", "2026-12-01"}
	for _, c := range invalid {
		if IsValidCompetence(c) {
			t.Fatalf("IsValidCompetence(%q) = true, want false", c)
		}
	}
}

func TestValidateSaveInputDraft(t *testing.T) {
	in := SaveInput{
		Competence: " 2026-12 ",
		Title:      " Carta de dezembro ",
		Status:     StatusDraft,
	}
	got, err := ValidateSaveInput(in, false)
	if err != nil {
		t.Fatalf("ValidateSaveInput draft error: %v", err)
	}
	if got.Competence != "2026-12" || got.Title != "Carta de dezembro" || got.Status != StatusDraft {
		t.Fatalf("unexpected normalized draft: %+v", got)
	}

	// Sem competência válida -> ErrInvalidInput
	if _, err := ValidateSaveInput(SaveInput{Competence: "2026-13", Title: "Ok", Status: StatusDraft}, false); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid competence err = %v, want ErrInvalidInput", err)
	}
	// Sem título -> ErrInvalidInput
	if _, err := ValidateSaveInput(SaveInput{Competence: "2026-12", Title: "   ", Status: StatusDraft}, false); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("blank title err = %v, want ErrInvalidInput", err)
	}
	// Status inválido -> ErrInvalidInput
	if _, err := ValidateSaveInput(SaveInput{Competence: "2026-12", Title: "Ok", Status: "archived"}, false); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid status err = %v, want ErrInvalidInput", err)
	}
}

func TestValidateSaveInputPublished(t *testing.T) {
	t.Run("publica com resumo e ao menos uma secao", func(t *testing.T) {
		in := SaveInput{
			Competence:       "2026-12",
			Title:            "Fechamento anual",
			ExecutiveSummary: "<p>Resumo <strong>executivo</strong></p>",
			GlobalScenario:   "<p>Juros nos EUA</p>",
			Status:           StatusPublished,
		}
		got, err := ValidateSaveInput(in, false)
		if err != nil {
			t.Fatalf("ValidateSaveInput published error: %v", err)
		}
		if got.ExecutiveSummary != "<p>Resumo <strong>executivo</strong></p>" {
			t.Fatalf("unexpected executive_summary: %q", got.ExecutiveSummary)
		}
	})

	t.Run("publica com resumo e PDF sem secoes de texto", func(t *testing.T) {
		in := SaveInput{
			Competence:       "2026-12",
			Title:            "Fechamento anual",
			ExecutiveSummary: "<p>Veja análise completa no PDF anexo.</p>",
			Status:           StatusPublished,
		}
		if _, err := ValidateSaveInput(in, true); err != nil {
			t.Fatalf("ValidateSaveInput published with PDF error: %v", err)
		}
	})

	t.Run("rejeita publicacao sem resumo executivo", func(t *testing.T) {
		in := SaveInput{
			Competence:       "2026-12",
			Title:            "Fechamento anual",
			ExecutiveSummary: "<p><br></p>",
			GlobalScenario:   "<p>Juros nos EUA</p>",
			Status:           StatusPublished,
		}
		if _, err := ValidateSaveInput(in, false); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err = %v, want ErrInvalidInput", err)
		}
	})

	t.Run("rejeita publicacao sem secoes e sem PDF", func(t *testing.T) {
		in := SaveInput{
			Competence:       "2026-12",
			Title:            "Fechamento anual",
			ExecutiveSummary: "<p>Resumo</p>",
			GlobalScenario:   "<p>   </p>",
			Status:           StatusPublished,
		}
		if _, err := ValidateSaveInput(in, false); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err = %v, want ErrInvalidInput", err)
		}
	})
}

func TestValidateTransition(t *testing.T) {
	if err := ValidateTransition(StatusDraft, StatusDraft); err != nil {
		t.Fatalf("draft -> draft unexpected err: %v", err)
	}
	if err := ValidateTransition(StatusDraft, StatusPublished); err != nil {
		t.Fatalf("draft -> published unexpected err: %v", err)
	}
	if err := ValidateTransition(StatusPublished, StatusPublished); err != nil {
		t.Fatalf("published -> published unexpected err: %v", err)
	}
	if err := ValidateTransition(StatusPublished, StatusDraft); !errors.Is(err, ErrImmutable) {
		t.Fatalf("published -> draft err = %v, want ErrImmutable", err)
	}
}

func TestValidatePDF(t *testing.T) {
	validBytes := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n")

	name, err := ValidatePDF("carta-2026-12.PDF", validBytes)
	if err != nil {
		t.Fatalf("ValidatePDF valid error: %v", err)
	}
	if name != "carta-2026-12.PDF" {
		t.Fatalf("name = %q, want %q", name, "carta-2026-12.PDF")
	}

	// Extensão inválida
	if _, err := ValidatePDF("carta.txt", validBytes); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid extension err = %v, want ErrInvalidInput", err)
	}

	// Assinatura mágica inválida
	if _, err := ValidatePDF("carta.pdf", []byte("not a pdf")); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid magic err = %v, want ErrInvalidInput", err)
	}

	// Arquivo vazio
	if _, err := ValidatePDF("carta.pdf", nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty pdf err = %v, want ErrInvalidInput", err)
	}

	// Acima de 15 MiB (15728640 bytes)
	oversized := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("a"), MaxPDFSizeBytes)...)
	if _, err := ValidatePDF("carta.pdf", oversized); !errors.Is(err, ErrPDFTooLarge) {
		t.Fatalf("oversized pdf err = %v, want ErrPDFTooLarge", err)
	}
}

func TestConflictErrorWrapsErrConflict(t *testing.T) {
	err := &ConflictError{ExistingID: "uuid-1", Competence: "2026-12"}
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("ConflictError should match ErrConflict")
	}
	var ce *ConflictError
	if !errors.As(err, &ce) || ce.ExistingID != "uuid-1" || ce.Competence != "2026-12" {
		t.Fatalf("errors.As(ConflictError) failed: %+v", ce)
	}
}
