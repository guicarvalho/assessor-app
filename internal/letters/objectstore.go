package letters

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const (
	// DefaultPresignTTL é a validade padrão dos links temporários de download de PDF.
	DefaultPresignTTL = 5 * time.Minute

	defaultS3Region       = "auto"
	defaultS3UsePathStyle = true
)

// ErrObjectStorageUnavailable é a mensagem padrão retornada quando o object storage falha.
var ErrObjectStorageUnavailable = errors.New("serviço de armazenamento de PDFs indisponível")

// ObjectStore abstrai o armazenamento S3-compatível dos binários PDF das cartas mensais.
type ObjectStore interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
	PresignGet(ctx context.Context, key, filename string, ttl time.Duration) (string, error)
}

// ObjectStoreConfig contém os parâmetros de conexão com o object storage S3-compatível.
type ObjectStoreConfig struct {
	Endpoint        string
	PublicEndpoint  string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	Region          string
	UsePathStyle    bool
}

func validateEndpointURL(envName, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%s inválida: %w", envName, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("%s deve usar esquema http ou https", envName)
	}
	if u.Host == "" {
		return "", fmt.Errorf("%s deve informar um host válido", envName)
	}
	return strings.TrimRight(raw, "/"), nil
}

func validateObjectStoreConfig(cfg ObjectStoreConfig) (ObjectStoreConfig, error) {
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	cfg.PublicEndpoint = strings.TrimSpace(cfg.PublicEndpoint)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.AccessKeyID = strings.TrimSpace(cfg.AccessKeyID)
	cfg.SecretAccessKey = strings.TrimSpace(cfg.SecretAccessKey)
	cfg.Region = strings.TrimSpace(cfg.Region)

	if cfg.Endpoint == "" {
		return ObjectStoreConfig{}, errors.New("variável de ambiente obrigatória S3_ENDPOINT não definida")
	}
	endpoint, err := validateEndpointURL("S3_ENDPOINT", cfg.Endpoint)
	if err != nil {
		return ObjectStoreConfig{}, err
	}
	cfg.Endpoint = endpoint

	if cfg.Bucket == "" {
		return ObjectStoreConfig{}, errors.New("variável de ambiente obrigatória S3_BUCKET não definida")
	}
	if cfg.AccessKeyID == "" {
		return ObjectStoreConfig{}, errors.New("variável de ambiente obrigatória S3_ACCESS_KEY_ID não definida")
	}
	if cfg.SecretAccessKey == "" {
		return ObjectStoreConfig{}, errors.New("variável de ambiente obrigatória S3_SECRET_ACCESS_KEY não definida")
	}

	if cfg.PublicEndpoint == "" {
		cfg.PublicEndpoint = cfg.Endpoint
	} else {
		pubEndpoint, err := validateEndpointURL("S3_PUBLIC_ENDPOINT", cfg.PublicEndpoint)
		if err != nil {
			return ObjectStoreConfig{}, err
		}
		cfg.PublicEndpoint = pubEndpoint
	}

	if cfg.Region == "" {
		cfg.Region = defaultS3Region
	}
	return cfg, nil
}

// LoadObjectStoreConfigFromEnv lê e valida as variáveis de ambiente S3_* obrigatórias.
func LoadObjectStoreConfigFromEnv() (ObjectStoreConfig, error) {
	usePathStyle := defaultS3UsePathStyle
	if raw := strings.TrimSpace(os.Getenv("S3_USE_PATH_STYLE")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return ObjectStoreConfig{}, fmt.Errorf("S3_USE_PATH_STYLE inválida: esperado booleano (true/false)")
		}
		usePathStyle = parsed
	}

	return validateObjectStoreConfig(ObjectStoreConfig{
		Endpoint:        os.Getenv("S3_ENDPOINT"),
		PublicEndpoint:  os.Getenv("S3_PUBLIC_ENDPOINT"),
		Bucket:          os.Getenv("S3_BUCKET"),
		AccessKeyID:     os.Getenv("S3_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("S3_SECRET_ACCESS_KEY"),
		Region:          os.Getenv("S3_REGION"),
		UsePathStyle:    usePathStyle,
	})
}

// NewObjectKey gera uma chave imutável e única por upload no formato letters/<letter_id>/<uuid>.pdf.
func NewObjectKey(letterID string) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("letters: failed to generate random UUID: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	uuid := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	return fmt.Sprintf("letters/%s/%s.pdf", strings.TrimSpace(letterID), uuid)
}

func formatAttachmentDisposition(filename string) string {
	clean := strings.TrimSpace(filename)
	if clean == "" {
		return `attachment; filename="carta.pdf"`
	}
	disp := mime.FormatMediaType("attachment", map[string]string{"filename": clean})
	if disp == "" {
		return `attachment; filename="carta.pdf"`
	}
	return disp
}

// S3ObjectStore implementa ObjectStore usando AWS SDK v2 (compatível com Cloudflare R2 e MinIO).
type S3ObjectStore struct {
	bucket    string
	client    *s3.Client
	presigner *s3.PresignClient
}

// NewS3ObjectStore inicializa o cliente S3 e um presigner dedicado contra PublicEndpoint.
func NewS3ObjectStore(ctx context.Context, cfg ObjectStoreConfig) (*S3ObjectStore, error) {
	valid, err := validateObjectStoreConfig(cfg)
	if err != nil {
		return nil, err
	}

	creds := credentials.NewStaticCredentialsProvider(valid.AccessKeyID, valid.SecretAccessKey, "")
	awsCfg, err := config.LoadDefaultConfig(
		ctx,
		config.WithRegion(valid.Region),
		config.WithCredentialsProvider(creds),
		config.WithRequestChecksumCalculation(aws.RequestChecksumCalculationWhenRequired),
		config.WithResponseChecksumValidation(aws.ResponseChecksumValidationWhenRequired),
		config.WithHTTPClient(&http.Client{Timeout: 30 * time.Second}),
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao inicializar configuração S3: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(valid.Endpoint)
		o.UsePathStyle = valid.UsePathStyle
	})

	presignClient := client
	if valid.PublicEndpoint != valid.Endpoint {
		presignClient = s3.NewFromConfig(awsCfg, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(valid.PublicEndpoint)
			o.UsePathStyle = valid.UsePathStyle
		})
	}

	return &S3ObjectStore{
		bucket:    valid.Bucket,
		client:    client,
		presigner: s3.NewPresignClient(presignClient),
	}, nil
}

// Put grava o conteúdo PDF no object storage com Content-Type application/pdf.
func (s *S3ObjectStore) Put(ctx context.Context, key string, data []byte) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          bytes.NewReader(data),
		ContentLength: aws.Int64(int64(len(data))),
		ContentType:   aws.String(PDFContentType),
	})
	return err
}

// Get lê o conteúdo binário completo do PDF no object storage.
func (s *S3ObjectStore) Get(ctx context.Context, key string) ([]byte, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, err
	}
	defer out.Body.Close()

	data, err := io.ReadAll(io.LimitReader(out.Body, MaxPDFSizeBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxPDFSizeBytes {
		return nil, ErrPDFTooLarge
	}
	return data, nil
}

// Delete remove o objeto do bucket.
func (s *S3ObjectStore) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	return err
}

// PresignGet gera uma URL temporária SigV4 para download forçado com o nome original do arquivo.
func (s *S3ObjectStore) PresignGet(ctx context.Context, key, filename string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = DefaultPresignTTL
	}
	disp := formatAttachmentDisposition(filename)
	req, err := s.presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket:                     aws.String(s.bucket),
		Key:                        aws.String(key),
		ResponseContentDisposition: aws.String(disp),
		ResponseContentType:        aws.String(PDFContentType),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}
