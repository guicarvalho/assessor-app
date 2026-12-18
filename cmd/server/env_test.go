package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()

	if err := loadDotEnv(filepath.Join(dir, "missing.env")); err != nil {
		t.Fatalf("missing file should not error: %v", err)
	}

	envPath := filepath.Join(dir, ".env")
	content := `
# comment
EXPERIENTIALLABS_API_KEY="secret-key"
export EXPERIENTIALLABS_MODEL='gpt-4o-mini'
EXPERIENTIALLABS_BASE_URL=https://experientiallabs.ai
EXISTING_VAR=from-file
`
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("EXISTING_VAR", "from-process")
	for _, k := range []string{"EXPERIENTIALLABS_API_KEY", "EXPERIENTIALLABS_MODEL", "EXPERIENTIALLABS_BASE_URL"} {
		orig, had := os.LookupEnv(k)
		_ = os.Unsetenv(k)
		t.Cleanup(func() {
			if had {
				_ = os.Setenv(k, orig)
			} else {
				_ = os.Unsetenv(k)
			}
		})
	}

	if err := loadDotEnv(envPath); err != nil {
		t.Fatalf("loadDotEnv failed: %v", err)
	}

	if got := os.Getenv("EXPERIENTIALLABS_API_KEY"); got != "secret-key" {
		t.Fatalf("EXPERIENTIALLABS_API_KEY = %q, want %q", got, "secret-key")
	}
	if got := os.Getenv("EXPERIENTIALLABS_MODEL"); got != "gpt-4o-mini" {
		t.Fatalf("EXPERIENTIALLABS_MODEL = %q, want %q", got, "gpt-4o-mini")
	}
	if got := os.Getenv("EXPERIENTIALLABS_BASE_URL"); got != "https://experientiallabs.ai" {
		t.Fatalf("EXPERIENTIALLABS_BASE_URL = %q, want %q", got, "https://experientiallabs.ai")
	}
	if got := os.Getenv("EXISTING_VAR"); got != "from-process" {
		t.Fatalf("EXISTING_VAR = %q, want %q", got, "from-process")
	}
}
