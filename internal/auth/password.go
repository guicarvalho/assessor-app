package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory  uint32 = 65536
	argonTime    uint32 = 3
	argonThreads uint8  = 2
	argonKeyLen  uint32 = 32
	argonSaltLen        = 16

	// MaxPasswordBytes limita o tamanho máximo de senha aceito para evitar DoS/OOM no Argon2id.
	MaxPasswordBytes = 1024

	maxArgonMemory  uint64 = 256 * 1024
	maxArgonTime    uint64 = 10
	maxArgonThreads uint64 = 8
)

var ErrEmptyPassword = errors.New("senha vazia")

// HashPassword gera um hash argon2id no formato PHC com salt aleatório.
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", ErrEmptyPassword
	}
	if len(password) > MaxPasswordBytes {
		return "", ErrInvalidInput
	}
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

// VerifyPassword compara uma senha em texto puro com um hash argon2id PHC em tempo constante.
func VerifyPassword(encodedHash, password string) bool {
	if encodedHash == "" || password == "" || len(password) > MaxPasswordBytes {
		return false
	}
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false
	}
	if !strings.HasPrefix(parts[2], "v=") {
		return false
	}
	version, err := strconv.Atoi(strings.TrimPrefix(parts[2], "v="))
	if err != nil || version != argon2.Version {
		return false
	}
	memory, iterations, threads, ok := parseArgonParams(parts[3])
	if !ok {
		return false
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false
	}
	expectedHash, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(expectedHash) == 0 {
		return false
	}
	derived := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(expectedHash)))
	return subtle.ConstantTimeCompare(derived, expectedHash) == 1
}

func parseArgonParams(raw string) (memory, iterations uint32, threads uint8, ok bool) {
	fields := strings.Split(raw, ",")
	if len(fields) != 3 {
		return 0, 0, 0, false
	}
	if !strings.HasPrefix(fields[0], "m=") || !strings.HasPrefix(fields[1], "t=") || !strings.HasPrefix(fields[2], "p=") {
		return 0, 0, 0, false
	}
	m, err := strconv.ParseUint(strings.TrimPrefix(fields[0], "m="), 10, 32)
	if err != nil || m == 0 || m > maxArgonMemory {
		return 0, 0, 0, false
	}
	t, err := strconv.ParseUint(strings.TrimPrefix(fields[1], "t="), 10, 32)
	if err != nil || t == 0 || t > maxArgonTime {
		return 0, 0, 0, false
	}
	p, err := strconv.ParseUint(strings.TrimPrefix(fields[2], "p="), 10, 8)
	if err != nil || p == 0 || p > maxArgonThreads {
		return 0, 0, 0, false
	}
	return uint32(m), uint32(t), uint8(p), true
}
