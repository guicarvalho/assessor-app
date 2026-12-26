package letters

import (
	"bytes"
	"context"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func setS3Env(t *testing.T, overrides map[string]string) {
	t.Helper()
	defaults := map[string]string{
		"S3_ENDPOINT":          "http://storage:9000",
		"S3_BUCKET":            "assessor-letters",
		"S3_ACCESS_KEY_ID":     "minioadmin",
		"S3_SECRET_ACCESS_KEY": "minioadmin",
		"S3_REGION":            "",
		"S3_PUBLIC_ENDPOINT":   "",
		"S3_USE_PATH_STYLE":    "",
	}
	for k, v := range defaults {
		t.Setenv(k, v)
	}
	for k, v := range overrides {
		t.Setenv(k, v)
	}
}

func TestLoadObjectStoreConfigFromEnv(t *testing.T) {
	t.Run("applies defaults when optional vars are omitted", func(t *testing.T) {
		setS3Env(t, nil)
		cfg, err := LoadObjectStoreConfigFromEnv()
		if err != nil {
			t.Fatalf("LoadObjectStoreConfigFromEnv: %v", err)
		}
		if cfg.Endpoint != "http://storage:9000" {
			t.Fatalf("Endpoint = %q", cfg.Endpoint)
		}
		if cfg.PublicEndpoint != "http://storage:9000" {
			t.Fatalf("PublicEndpoint = %q, want default equal to Endpoint", cfg.PublicEndpoint)
		}
		if cfg.Region != "auto" {
			t.Fatalf("Region = %q, want auto", cfg.Region)
		}
		if !cfg.UsePathStyle {
			t.Fatalf("UsePathStyle = false, want true")
		}
		if cfg.Bucket != "assessor-letters" {
			t.Fatalf("Bucket = %q", cfg.Bucket)
		}
	})

	t.Run("respects explicit optional vars", func(t *testing.T) {
		setS3Env(t, map[string]string{
			"S3_ENDPOINT":        "https://account.r2.cloudflarestorage.com",
			"S3_PUBLIC_ENDPOINT": "https://public.example.com",
			"S3_REGION":          "us-east-1",
			"S3_USE_PATH_STYLE":  "false",
		})
		cfg, err := LoadObjectStoreConfigFromEnv()
		if err != nil {
			t.Fatalf("LoadObjectStoreConfigFromEnv: %v", err)
		}
		if cfg.PublicEndpoint != "https://public.example.com" {
			t.Fatalf("PublicEndpoint = %q", cfg.PublicEndpoint)
		}
		if cfg.Region != "us-east-1" {
			t.Fatalf("Region = %q", cfg.Region)
		}
		if cfg.UsePathStyle {
			t.Fatalf("UsePathStyle = true, want false")
		}
	})

	t.Run("fails when any required variable is missing", func(t *testing.T) {
		required := []string{"S3_ENDPOINT", "S3_BUCKET", "S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY"}
		for _, key := range required {
			t.Run("missing_"+key, func(t *testing.T) {
				setS3Env(t, map[string]string{key: "   "})
				if _, err := LoadObjectStoreConfigFromEnv(); err == nil {
					t.Fatalf("expected error when %s is missing", key)
				}
			})
		}
	})

	t.Run("fails when endpoint URLs are invalid or use non-http(s) scheme or empty host", func(t *testing.T) {
		badURLs := []string{
			"not-a-url",
			"ftp://storage:9000",
			"file:///tmp/bucket",
			"http://",
			"https://",
			"://missing-scheme",
		}
		for _, bad := range badURLs {
			t.Run("endpoint_"+bad, func(t *testing.T) {
				setS3Env(t, map[string]string{"S3_ENDPOINT": bad})
				if _, err := LoadObjectStoreConfigFromEnv(); err == nil {
					t.Fatalf("expected error for S3_ENDPOINT=%q", bad)
				}
			})
			t.Run("public_endpoint_"+bad, func(t *testing.T) {
				setS3Env(t, map[string]string{"S3_PUBLIC_ENDPOINT": bad})
				if _, err := LoadObjectStoreConfigFromEnv(); err == nil {
					t.Fatalf("expected error for S3_PUBLIC_ENDPOINT=%q", bad)
				}
			})
		}
	})

	t.Run("fails when S3_USE_PATH_STYLE is not a valid bool", func(t *testing.T) {
		setS3Env(t, map[string]string{"S3_USE_PATH_STYLE": "maybe"})
		if _, err := LoadObjectStoreConfigFromEnv(); err == nil {
			t.Fatalf("expected error for invalid S3_USE_PATH_STYLE")
		}
	})
}

func TestNewObjectKey(t *testing.T) {
	re := regexp.MustCompile(`^letters/abc-123/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\.pdf$`)
	k1 := NewObjectKey("abc-123")
	k2 := NewObjectKey("abc-123")
	if !re.MatchString(k1) {
		t.Fatalf("NewObjectKey = %q, does not match expected format", k1)
	}
	if !re.MatchString(k2) {
		t.Fatalf("NewObjectKey = %q, does not match expected format", k2)
	}
	if k1 == k2 {
		t.Fatalf("NewObjectKey returned duplicate keys: %q", k1)
	}
}

func TestS3ObjectStorePresignGet(t *testing.T) {
	ctx := context.Background()
	store, err := NewS3ObjectStore(ctx, ObjectStoreConfig{
		Endpoint:        "http://storage:9000",
		PublicEndpoint:  "http://127.0.0.1:9000",
		Bucket:          "assessor-letters",
		AccessKeyID:     "minioadmin",
		SecretAccessKey: "minioadmin",
		Region:          "auto",
		UsePathStyle:    true,
	})
	if err != nil {
		t.Fatalf("NewS3ObjectStore: %v", err)
	}

	t.Run("uses public endpoint, default 5m TTL, and UTF-8 PT-BR content-disposition", func(t *testing.T) {
		filename := "Carta_Março_2026.pdf"
		rawURL, err := store.PresignGet(ctx, "letters/l-1/obj.pdf", filename, 0)
		if err != nil {
			t.Fatalf("PresignGet: %v", err)
		}
		u, err := url.Parse(rawURL)
		if err != nil {
			t.Fatalf("url.Parse: %v", err)
		}
		if u.Scheme != "http" || u.Host != "127.0.0.1:9000" {
			t.Fatalf("unexpected presigned host: %s://%s", u.Scheme, u.Host)
		}
		if u.Path != "/assessor-letters/letters/l-1/obj.pdf" {
			t.Fatalf("unexpected presigned path: %q", u.Path)
		}
		q := u.Query()
		if got := q.Get("X-Amz-Expires"); got != "300" {
			t.Fatalf("X-Amz-Expires = %q, want 300", got)
		}
		wantDisp := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
		if got := q.Get("response-content-disposition"); got != wantDisp {
			t.Fatalf("response-content-disposition = %q, want %q", got, wantDisp)
		}
		if got := q.Get("response-content-type"); got != PDFContentType {
			t.Fatalf("response-content-type = %q, want %q", got, PDFContentType)
		}
	})

	t.Run("respects custom short TTL", func(t *testing.T) {
		rawURL, err := store.PresignGet(ctx, "letters/l-1/obj.pdf", "carta.pdf", 2*time.Second)
		if err != nil {
			t.Fatalf("PresignGet: %v", err)
		}
		u, err := url.Parse(rawURL)
		if err != nil {
			t.Fatalf("url.Parse: %v", err)
		}
		if got := u.Query().Get("X-Amz-Expires"); got != "2" {
			t.Fatalf("X-Amz-Expires = %q, want 2", got)
		}
	})

	t.Run("falls back to carta.pdf when filename is empty or invalid", func(t *testing.T) {
		rawURL, err := store.PresignGet(ctx, "letters/l-1/obj.pdf", "   \n\r  ", DefaultPresignTTL)
		if err != nil {
			t.Fatalf("PresignGet: %v", err)
		}
		u, err := url.Parse(rawURL)
		if err != nil {
			t.Fatalf("url.Parse: %v", err)
		}
		got := u.Query().Get("response-content-disposition")
		if got != `attachment; filename="carta.pdf"` {
			t.Fatalf("response-content-disposition = %q, want fallback", got)
		}
		if !strings.Contains(rawURL, "X-Amz-Signature=") {
			t.Fatalf("missing SigV4 signature in %q", rawURL)
		}
	})
}

func isLocalS3Endpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "127.0.0.1" || host == "localhost" || host == "storage"
}

func TestS3ObjectStoreIntegration(t *testing.T) {
	if os.Getenv("S3_ENDPOINT") == "" {
		t.Skip("S3_ENDPOINT não configurada")
	}
	cfg, err := LoadObjectStoreConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadObjectStoreConfigFromEnv: %v", err)
	}
	if !isLocalS3Endpoint(cfg.Endpoint) && os.Getenv("S3_INTEGRATION_TEST") != "1" {
		t.Skip("S3_ENDPOINT não é local e S3_INTEGRATION_TEST != 1")
	}

	ctx := context.Background()
	store, err := NewS3ObjectStore(ctx, cfg)
	if err != nil {
		t.Fatalf("NewS3ObjectStore: %v", err)
	}

	pdfV1 := []byte("%PDF-1.7\n%integration-v1\n%%EOF\n")
	pdfV2 := []byte("%PDF-1.7\n%integration-v2\n%%EOF\n")
	keyV1 := NewObjectKey("integration-test")
	keyV2 := NewObjectKey("integration-test")
	t.Cleanup(func() {
		_ = store.Delete(context.Background(), keyV1)
		_ = store.Delete(context.Background(), keyV2)
	})

	// 1. Upload e leitura direta via SDK
	if err := store.Put(ctx, keyV1, pdfV1); err != nil {
		t.Fatalf("Put v1: %v", err)
	}
	got, err := store.Get(ctx, keyV1)
	if err != nil {
		t.Fatalf("Get v1: %v", err)
	}
	if !bytes.Equal(got, pdfV1) {
		t.Fatalf("Get v1 bytes mismatch")
	}

	// 2. Bucket privado bloqueia acesso direto sem assinatura (403)
	directURL := strings.TrimRight(cfg.PublicEndpoint, "/") + "/" + cfg.Bucket + "/" + keyV1
	directResp, err := http.Get(directURL)
	if err != nil {
		t.Fatalf("direct GET: %v", err)
	}
	directResp.Body.Close()
	if directResp.StatusCode != http.StatusForbidden {
		t.Fatalf("direct unsigned GET status = %d, want 403", directResp.StatusCode)
	}

	// 3. URL pré-assinada baixa com Content-Disposition UTF-8 PT-BR
	filename := "Carta_Março_2026.pdf"
	presignedURL, err := store.PresignGet(ctx, keyV1, filename, DefaultPresignTTL)
	if err != nil {
		t.Fatalf("PresignGet v1: %v", err)
	}
	resp, err := http.Get(presignedURL)
	if err != nil {
		t.Fatalf("presigned GET v1: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("presigned GET v1 status = %d body=%s", resp.StatusCode, string(body))
	}
	if !bytes.Equal(body, pdfV1) {
		t.Fatalf("presigned GET v1 bytes mismatch")
	}
	wantDisp := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	if gotDisp := resp.Header.Get("Content-Disposition"); gotDisp != wantDisp {
		t.Fatalf("Content-Disposition = %q, want %q", gotDisp, wantDisp)
	}
	if gotCT := resp.Header.Get("Content-Type"); gotCT != PDFContentType {
		t.Fatalf("Content-Type = %q, want %q", gotCT, PDFContentType)
	}

	// 4. Expiração real com TTL curto (1s)
	shortURL, err := store.PresignGet(ctx, keyV1, "expira.pdf", 1*time.Second)
	if err != nil {
		t.Fatalf("PresignGet short TTL: %v", err)
	}
	time.Sleep(2500 * time.Millisecond)
	expResp, err := http.Get(shortURL)
	if err != nil {
		t.Fatalf("expired GET: %v", err)
	}
	expResp.Body.Close()
	if expResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expired presigned GET status = %d, want 403", expResp.StatusCode)
	}

	// 5. Substituição e exclusão física
	if err := store.Put(ctx, keyV2, pdfV2); err != nil {
		t.Fatalf("Put v2: %v", err)
	}
	if err := store.Delete(ctx, keyV1); err != nil {
		t.Fatalf("Delete v1: %v", err)
	}
	if _, err := store.Get(ctx, keyV1); err == nil {
		t.Fatalf("expected error reading deleted keyV1")
	}
	gotV2, err := store.Get(ctx, keyV2)
	if err != nil || !bytes.Equal(gotV2, pdfV2) {
		t.Fatalf("Get v2 = (%q, %v), want pdfV2", string(gotV2), err)
	}
	if err := store.Delete(ctx, keyV2); err != nil {
		t.Fatalf("Delete v2: %v", err)
	}
	if _, err := store.Get(ctx, keyV2); err == nil {
		t.Fatalf("expected error reading deleted keyV2")
	}
}
