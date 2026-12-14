package handlers

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/sakid00/enmasse-be/internal/domain"
)

type limitOffsetCase struct {
	name    string
	query   string
	limit   int32
	offset  int32
	wantErr bool
}

func TestParsePage(t *testing.T) {
	t.Parallel()
	checkLimitOffset(t, pageLimitOffset, []limitOffsetCase{
		{name: "omitted", query: "", limit: 100, offset: 0},
		{name: "valid", query: "limit=25&offset=50", limit: 25, offset: 50},
		{name: "limit over max", query: "limit=101", wantErr: true},
		{name: "offset negative", query: "offset=-1", wantErr: true},
	})
}

func pageLimitOffset(q url.Values) (int32, int32, error) {
	page, err := parsePage(q)
	return page.Limit, page.Offset, err
}

func checkLimitOffset(t *testing.T, parse func(url.Values) (int32, int32, error), tests []limitOffsetCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checkOneLimitOffset(t, parse, tt)
		})
	}
}

func checkOneLimitOffset(t *testing.T, parse func(url.Values) (int32, int32, error), tt limitOffsetCase) {
	t.Helper()
	q, err := url.ParseQuery(tt.query)
	if err != nil {
		t.Fatal(err)
	}
	limit, offset, err := parse(q)
	if tt.wantErr {
		requireValidationErr(t, err)
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if limit != tt.limit || offset != tt.offset {
		t.Fatalf("limit %d offset %d", limit, offset)
	}
}

func requireValidationErr(t *testing.T, err error) {
	t.Helper()
	ae, ok := domain.IsAppError(err)
	if !ok || ae.Status != http.StatusBadRequest || ae.Code != "validation" {
		t.Fatalf("got %v", err)
	}
}
