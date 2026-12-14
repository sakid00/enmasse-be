package massmaker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/sakid00/enmasse-be/internal/auth"
	"github.com/sakid00/enmasse-be/internal/domain"
)

type Client struct {
	base   string
	secret string
	http   *http.Client
}

func New(baseURL, serviceSecret string) *Client {
	return &Client{
		base:   strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		secret: serviceSecret,
		http:   &http.Client{Timeout: 8 * time.Second},
	}
}

func (c *Client) configured() bool {
	return c != nil && c.base != "" && c.secret != ""
}

type MakerListing struct {
	EnmasseVendorID   string   `json:"enmasseVendorId"`
	MakerID           string   `json:"makerId"`
	PublicationStatus string   `json:"publicationStatus"`
	ListingStatus     string   `json:"listingStatus"`
	ReadyForReview    bool     `json:"readyForReview"`
	Missing           []string `json:"missing"`
	VerificationDate  *string  `json:"verificationDate"`
	IsDemoFixture     bool     `json:"isDemoFixture"`
	Capabilities      []string `json:"capabilities"`
}

func (c *Client) ListMakers(ctx context.Context, vendorIDs []string) ([]MakerListing, error) {
	if !c.configured() {
		return nil, domain.ErrUnavailable
	}
	path := "/v1/internal/makers"
	if len(vendorIDs) > 0 {
		path += "?enmasseVendorIds=" + strings.Join(vendorIDs, ",")
	}
	var body struct {
		Items []MakerListing `json:"items"`
	}
	raw, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if err := decodeJSON(raw, &body); err != nil {
		return nil, err
	}
	if body.Items == nil {
		return []MakerListing{}, nil
	}
	return body.Items, nil
}

func (c *Client) GetMaker(ctx context.Context, vendorID string) (*MakerListing, error) {
	if !c.configured() {
		return nil, domain.ErrUnavailable
	}
	var out MakerListing
	raw, err := c.do(ctx, http.MethodGet, "/v1/internal/makers/"+vendorID, nil)
	if err != nil {
		return nil, err
	}
	if err := decodeJSON(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) Publish(ctx context.Context, vendorID string) (*MakerListing, error) {
	return c.mutate(ctx, vendorID, "publish")
}

func (c *Client) Withdraw(ctx context.Context, vendorID string) (*MakerListing, error) {
	return c.mutate(ctx, vendorID, "withdraw")
}

func (c *Client) mutate(ctx context.Context, vendorID, action string) (*MakerListing, error) {
	if !c.configured() {
		return nil, domain.ErrUnavailable
	}
	var out MakerListing
	raw, err := c.do(ctx, http.MethodPost, "/v1/internal/makers/"+vendorID+"/"+action, []byte("{}"))
	if err != nil {
		return nil, err
	}
	if err := decodeJSON(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) do(ctx context.Context, method, path string, payload []byte) ([]byte, error) {
	req, err := c.newRequest(ctx, method, path, payload)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	if err := responseError(res.StatusCode, raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func decodeJSON[T any](raw []byte, dest *T) error {
	if err := json.Unmarshal(raw, dest); err != nil {
		return domain.ErrUnavailable
	}
	return nil
}

func (c *Client) newRequest(ctx context.Context, method, path string, payload []byte) (*http.Request, error) {
	tok, err := auth.MintEnmasseService(c.secret, 5*time.Minute)
	if err != nil {
		return nil, fmt.Errorf("massmaker: mint service jwt: %w", err)
	}
	var body io.Reader
	if len(payload) > 0 {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, fmt.Errorf("massmaker: request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	if len(payload) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func responseError(status int, raw []byte) error {
	switch status {
	case http.StatusNotFound:
		return domain.ErrNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		return domain.ErrUnavailable
	}
	if status < 400 {
		return nil
	}
	return clientError(status, raw)
}

func clientError(status int, raw []byte) error {
	code, message, ok := errorEnvelope(raw)
	if ok {
		return domain.NewAppError(status, code, message)
	}
	if status == http.StatusConflict {
		return domain.ErrConflict
	}
	return domain.ErrUnavailable
}

func errorEnvelope(raw []byte) (string, string, bool) {
	var env struct {
		Error *domain.AppError `json:"error"`
	}
	if json.Unmarshal(raw, &env) != nil || env.Error == nil || env.Error.Message == "" {
		return "", "", false
	}
	code := env.Error.Code
	if code == "" {
		code = "conflict"
	}
	return code, env.Error.Message, true
}
