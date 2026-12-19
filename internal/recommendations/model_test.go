package recommendations

import (
	"errors"
	"testing"
)

func strPtr(s string) *string { return &s }

func TestValidateCreateInputValid(t *testing.T) {
	in := CreateInput{
		RecommendedDate: "2026-12-19",
		Notes:           "  Troca de FII logístico por tijolo  ",
		Items: []ItemInput{
			{
				Operation:  OperationSell,
				AssetClass: "fiis",
				Asset:      "  XPLG11 ",
				TargetType: TargetTotal,
				AmountBRL:  nil,
			},
			{
				Operation:  OperationBuy,
				AssetClass: "FIIs",
				Asset:      "IMBB11",
				TargetType: TargetAmount,
				AmountBRL:  strPtr("18500.00"),
			},
			{
				Operation:  OperationSell,
				AssetClass: "ações",
				Asset:      "PETR4",
				TargetType: TargetAmount,
				AmountBRL:  strPtr("5000.50"),
			},
		},
	}

	got, err := ValidateCreateInput(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.RecommendedDate != "2026-12-19" {
		t.Fatalf("date = %q, want 2026-12-19", got.RecommendedDate)
	}
	if got.Notes != "Troca de FII logístico por tijolo" {
		t.Fatalf("notes = %q, want trimmed", got.Notes)
	}
	if len(got.Items) != 3 {
		t.Fatalf("len(items) = %d, want 3", len(got.Items))
	}
	if got.Items[0].AssetClass != "FIIs" || got.Items[0].Asset != "XPLG11" || got.Items[0].AmountBRL != nil {
		t.Fatalf("item[0] = %+v", got.Items[0])
	}
	if got.Items[1].AssetClass != "FIIs" || got.Items[1].Asset != "IMBB11" || got.Items[1].AmountBRL == nil || *got.Items[1].AmountBRL != "18500.00" {
		t.Fatalf("item[1] = %+v", got.Items[1])
	}
	if got.Items[2].Operation != OperationSell || got.Items[2].TargetType != TargetAmount || got.Items[2].AmountBRL == nil || *got.Items[2].AmountBRL != "5000.50" {
		t.Fatalf("item[2] = %+v", got.Items[2])
	}
}

func TestValidateCreateInputAllCanonicalAssetClasses(t *testing.T) {
	expected := []string{
		"ações",
		"FIIs",
		"ETFs",
		"ETFs internacionais",
		"CDBs",
		"títulos públicos",
		"fundos",
		"stocks",
		"REITs",
		"bonds",
		"outros",
	}
	if len(AssetClasses) != len(expected) {
		t.Fatalf("len(AssetClasses) = %d, want %d", len(AssetClasses), len(expected))
	}
	for i, want := range expected {
		if AssetClasses[i] != want {
			t.Fatalf("AssetClasses[%d] = %q, want %q", i, AssetClasses[i], want)
		}
		got, err := ValidateCreateInput(CreateInput{
			RecommendedDate: "2026-12-19",
			Items: []ItemInput{
				{
					Operation:  OperationSell,
					AssetClass: want,
					Asset:      "TEST",
					TargetType: TargetTotal,
				},
			},
		})
		if err != nil {
			t.Fatalf("class %q rejected: %v", want, err)
		}
		if got.Items[0].AssetClass != want {
			t.Fatalf("class = %q, want %q", got.Items[0].AssetClass, want)
		}
	}
}

func TestValidateCreateInputRejections(t *testing.T) {
	cases := []struct {
		name string
		in   CreateInput
	}{
		{
			name: "missing date",
			in: CreateInput{
				RecommendedDate: "",
				Items:           []ItemInput{{Operation: OperationSell, AssetClass: "FIIs", Asset: "XPLG11", TargetType: TargetTotal}},
			},
		},
		{
			name: "invalid date format",
			in: CreateInput{
				RecommendedDate: "19/12/2026",
				Items:           []ItemInput{{Operation: OperationSell, AssetClass: "FIIs", Asset: "XPLG11", TargetType: TargetTotal}},
			},
		},
		{
			name: "invalid calendar date",
			in: CreateInput{
				RecommendedDate: "2026-02-30",
				Items:           []ItemInput{{Operation: OperationSell, AssetClass: "FIIs", Asset: "XPLG11", TargetType: TargetTotal}},
			},
		},
		{
			name: "empty items",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{},
			},
		},
		{
			name: "invalid operation",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: "hold", AssetClass: "FIIs", Asset: "XPLG11", TargetType: TargetTotal}},
			},
		},
		{
			name: "invalid asset class",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationSell, AssetClass: "cripto", Asset: "BTC", TargetType: TargetTotal}},
			},
		},
		{
			name: "blank asset ticker",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationSell, AssetClass: "FIIs", Asset: "   ", TargetType: TargetTotal}},
			},
		},
		{
			name: "buy with total target forbidden",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationBuy, AssetClass: "FIIs", Asset: "IMBB11", TargetType: TargetTotal}},
			},
		},
		{
			name: "buy with nil amount",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationBuy, AssetClass: "FIIs", Asset: "IMBB11", TargetType: TargetAmount, AmountBRL: nil}},
			},
		},
		{
			name: "sell with total and non-nil amount",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationSell, AssetClass: "FIIs", Asset: "XPLG11", TargetType: TargetTotal, AmountBRL: strPtr("100.00")}},
			},
		},
		{
			name: "sell with amount target and nil amount",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationSell, AssetClass: "FIIs", Asset: "XPLG11", TargetType: TargetAmount, AmountBRL: nil}},
			},
		},
		{
			name: "zero amount",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationBuy, AssetClass: "FIIs", Asset: "IMBB11", TargetType: TargetAmount, AmountBRL: strPtr("0")}},
			},
		},
		{
			name: "negative amount",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationBuy, AssetClass: "FIIs", Asset: "IMBB11", TargetType: TargetAmount, AmountBRL: strPtr("-50.00")}},
			},
		},
		{
			name: "non-numeric amount",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationBuy, AssetClass: "FIIs", Asset: "IMBB11", TargetType: TargetAmount, AmountBRL: strPtr("abc")}},
			},
		},
		{
			name: "more than 2 decimal places",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationBuy, AssetClass: "FIIs", Asset: "IMBB11", TargetType: TargetAmount, AmountBRL: strPtr("100.123")}},
			},
		},
		{
			name: "fraction syntax rejected",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationBuy, AssetClass: "FIIs", Asset: "IMBB11", TargetType: TargetAmount, AmountBRL: strPtr("10/2")}},
			},
		},
		{
			name: "comma decimal rejected in canonical API",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationBuy, AssetClass: "FIIs", Asset: "IMBB11", TargetType: TargetAmount, AmountBRL: strPtr("18500,00")}},
			},
		},
		{
			name: "overflowing amount exceeds numeric(18,2)",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationBuy, AssetClass: "FIIs", Asset: "IMBB11", TargetType: TargetAmount, AmountBRL: strPtr("10000000000000000.00")}},
			},
		},
		{
			name: "unknown target type",
			in: CreateInput{
				RecommendedDate: "2026-12-19",
				Items:           []ItemInput{{Operation: OperationSell, AssetClass: "FIIs", Asset: "XPLG11", TargetType: "partial"}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ValidateCreateInput(tc.in); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("err = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestParseAmountBRLCanonicalNormalization(t *testing.T) {
	got, err := ParseAmountBRL("  18500 ")
	if err != nil || got != "18500.00" {
		t.Fatalf("got=%q err=%v, want 18500.00", got, err)
	}
	got, err = ParseAmountBRL("1234.5")
	if err != nil || got != "1234.50" {
		t.Fatalf("got=%q err=%v, want 1234.50", got, err)
	}
	got, err = ParseAmountBRL("0.01")
	if err != nil || got != "0.01" {
		t.Fatalf("got=%q err=%v, want 0.01", got, err)
	}
	got, err = ParseAmountBRL("9999999999999999.99")
	if err != nil || got != "9999999999999999.99" {
		t.Fatalf("got=%q err=%v, want 9999999999999999.99", got, err)
	}
	if _, err = ParseAmountBRL("10000000000000000.00"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("overflow err = %v, want ErrInvalidInput", err)
	}
}

func TestIsValidStatus(t *testing.T) {
	for _, s := range []string{StatusPending, StatusExecuted, StatusDiscarded} {
		if !IsValidStatus(s) {
			t.Fatalf("expected status %q to be valid", s)
		}
	}
	for _, s := range []string{"", "all", "done", "PENDING"} {
		if IsValidStatus(s) {
			t.Fatalf("expected status %q to be invalid", s)
		}
	}
}
