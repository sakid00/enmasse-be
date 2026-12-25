package r2

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/sakid00/enmasse-be/internal/domain"
)

type Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	Endpoint        string
	PublicBaseURL   string
}

func (c Config) Complete() bool {
	return strings.TrimSpace(c.AccountID) != "" &&
		strings.TrimSpace(c.AccessKeyID) != "" &&
		strings.TrimSpace(c.SecretAccessKey) != "" &&
		strings.TrimSpace(c.Bucket) != "" &&
		strings.TrimSpace(c.PublicBaseURL) != ""
}

type Client struct {
	cfg Config
	s3  *s3.Client
}

type Object struct {
	Body        []byte
	ContentType string
}

func New(ctx context.Context, cfg Config) (*Client, error) {
	client := &Client{cfg: cfg}
	if !cfg.Complete() {
		return client, nil
	}
	awsCfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion("auto"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			strings.TrimSpace(cfg.AccessKeyID),
			strings.TrimSpace(cfg.SecretAccessKey),
			"",
		)),
	)
	if err != nil {
		return nil, fmt.Errorf("r2 config: %w", err)
	}
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://%s.r2.cloudflarestorage.com", strings.TrimSpace(cfg.AccountID))
	}
	client.s3 = s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
	})
	return client, nil
}

func (c *Client) Configured() bool {
	return c != nil && c.cfg.Complete() && c.s3 != nil
}

func (c *Client) PublicURL(key string) string {
	return strings.TrimRight(strings.TrimSpace(c.cfg.PublicBaseURL), "/") + "/" + strings.TrimPrefix(key, "/")
}

func (c *Client) Put(ctx context.Context, key, contentType string, body []byte) error {
	if !c.Configured() {
		return domain.NewAppError(http.StatusServiceUnavailable, "media_unavailable", "media unavailable")
	}
	_, err := c.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(c.cfg.Bucket),
		Key:           aws.String(key),
		Body:          bytes.NewReader(body),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(int64(len(body))),
	})
	if err != nil {
		return fmt.Errorf("r2 put: %w", err)
	}
	return nil
}

func (c *Client) Get(ctx context.Context, key string) (*Object, error) {
	if !c.Configured() {
		return nil, domain.NewAppError(http.StatusServiceUnavailable, "media_unavailable", "media unavailable")
	}
	out, err := c.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.cfg.Bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("r2 get: %w", err)
	}
	body, err := io.ReadAll(io.LimitReader(out.Body, 11<<20))
	closeErr := out.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("r2 read: %w", err)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("r2 close: %w", closeErr)
	}
	contentType := "application/octet-stream"
	if out.ContentType != nil && strings.TrimSpace(*out.ContentType) != "" {
		contentType = strings.TrimSpace(*out.ContentType)
	}
	return &Object{Body: body, ContentType: contentType}, nil
}

func (c *Client) KeyFromStored(stored string) string {
	value := strings.TrimSpace(stored)
	if value == "" {
		return ""
	}
	base := strings.TrimRight(strings.TrimSpace(c.cfg.PublicBaseURL), "/") + "/"
	if strings.HasPrefix(value, base) {
		return strings.TrimPrefix(value, base)
	}
	if strings.HasPrefix(value, "artists/") || strings.HasPrefix(value, "events/") {
		return value
	}
	return ""
}
