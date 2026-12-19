package auth

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestHashPasswordPHCFormatAndSaltRandomness(t *testing.T) {
	hash1, err := HashPassword("s3nha-f0rte!")
	if err != nil {
		t.Fatalf("HashPassword erro inesperado: %v", err)
	}
	hash2, err := HashPassword("s3nha-f0rte!")
	if err != nil {
		t.Fatalf("HashPassword erro inesperado: %v", err)
	}
	if hash1 == hash2 {
		t.Fatalf("hashes da mesma senha devem ter salts aleatórios distintos: %q", hash1)
	}

	parts := strings.Split(hash1, "$")
	if len(parts) != 6 {
		t.Fatalf("formato PHC inválido (%d partes): %q", len(parts), hash1)
	}
	if parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=65536,t=3,p=2" {
		t.Fatalf("cabeçalho PHC inesperado: %q", hash1)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) != 16 {
		t.Fatalf("salt RawStdEncoding inválido: len=%d err=%v", len(salt), err)
	}
	derived, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(derived) != 32 {
		t.Fatalf("hash RawStdEncoding inválido: len=%d err=%v", len(derived), err)
	}
}

func TestVerifyPassword(t *testing.T) {
	hash, err := HashPassword("minha-senha-secreta")
	if err != nil {
		t.Fatalf("HashPassword erro inesperado: %v", err)
	}
	if !VerifyPassword(hash, "minha-senha-secreta") {
		t.Fatal("esperava verificação positiva para senha correta")
	}
	if VerifyPassword(hash, "senha-errada") {
		t.Fatal("esperava recusa para senha incorreta")
	}
	if VerifyPassword(hash, "") {
		t.Fatal("esperava recusa para senha vazia")
	}
}

func TestVerifyPasswordMalformedHashes(t *testing.T) {
	cases := []struct {
		name string
		hash string
	}{
		{"vazio", ""},
		{"partes insuficientes", "$argon2id$v=19$m=65536,t=3,p=2$abc"},
		{"partes demais", "$argon2id$v=19$m=65536,t=3,p=2$abc$def$ghi"},
		{"algoritmo errado", "$argon2i$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"versao errada", "$argon2id$v=18$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"parametros invalidos", "$argon2id$v=19$m=foo,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"parametros zero", "$argon2id$v=19$m=0,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"memoria excessiva", "$argon2id$v=19$m=524288,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"iteracoes excessivas", "$argon2id$v=19$m=65536,t=11,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"threads excessivas", "$argon2id$v=19$m=65536,t=3,p=9$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"salt base64 invalido", "$argon2id$v=19$m=65536,t=3,p=2$***invalid***$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"hash base64 invalido", "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$***invalid***"},
		{"salt vazio", "$argon2id$v=19$m=65536,t=3,p=2$$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"hash vazio", "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if VerifyPassword(tc.hash, "qualquer") {
				t.Fatalf("esperava false para hash malformado %q", tc.hash)
			}
		})
	}
}

func TestHashPasswordRejectsEmpty(t *testing.T) {
	if _, err := HashPassword(""); err == nil {
		t.Fatal("esperava erro para senha vazia")
	}
}

func TestPasswordMaxLength(t *testing.T) {
	tooLong := strings.Repeat("a", MaxPasswordBytes+1)
	if _, err := HashPassword(tooLong); err != ErrInvalidInput {
		t.Fatalf("HashPassword(len=%d) err=%v, want %v", len(tooLong), err, ErrInvalidInput)
	}
	validHash, err := HashPassword("ok")
	if err != nil {
		t.Fatalf("HashPassword erro inesperado: %v", err)
	}
	if VerifyPassword(validHash, tooLong) {
		t.Fatal("VerifyPassword deveria recusar senha acima de MaxPasswordBytes")
	}
	if VerifyPassword(dummyPasswordHash, "qualquer") {
		t.Fatal("dummyPasswordHash não deveria validar senha real")
	}
	parts := strings.Split(dummyPasswordHash, "$")
	if _, _, _, ok := parseArgonParams(parts[3]); !ok {
		t.Fatalf("dummyPasswordHash com parâmetros inválidos: %q", dummyPasswordHash)
	}
}
