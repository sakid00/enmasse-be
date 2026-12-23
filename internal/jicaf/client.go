package jicaf

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

type Application struct {
	ID               string  `json:"id"`
	FirstName        string  `json:"firstName"`
	LastName         string  `json:"lastName"`
	Email            string  `json:"email"`
	ArtistName       string  `json:"artistName"`
	Category         *string `json:"category"`
	CountryPhoneCode string  `json:"countryPhoneCode"`
	PhoneNumber      string  `json:"phoneNumber"`
	Country          string  `json:"country"`
	ApplicationURL   *string `json:"applicationUrl"`
	AppliedAt        *string `json:"appliedAt"`
	CreatedAt        string  `json:"createdAt"`
}

type StaffList struct {
	Closed bool          `json:"closed"`
	Items  []Application `json:"items"`
}

func (c *Client) ListOpenCall(ctx context.Context, eventListID string) (StaffList, error) {
	if !c.configured() {
		return StaffList{}, domain.ErrUnavailable
	}
	query := url.Values{}
	query.Set("eventListId", eventListID)
	raw, err := c.get(ctx, "/v1/internal/open-call?"+query.Encode())
	if err != nil {
		return StaffList{}, err
	}
	var out StaffList
	if err := json.Unmarshal(raw, &out); err != nil {
		return StaffList{}, domain.ErrUnavailable
	}
	if out.Items == nil {
		out.Items = []Application{}
	}
	return out, nil
}

func (c *Client) get(ctx context.Context, path string) ([]byte, error) {
	tok, err := auth.MintJicafService(c.secret, 5*time.Minute)
	if err != nil {
		return nil, fmt.Errorf("jicaf: mint service jwt: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, fmt.Errorf("jicaf: request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	if res.StatusCode >= 400 {
		return nil, domain.ErrUnavailable
	}
	return raw, nil
}
