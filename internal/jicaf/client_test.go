package jicaf_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakid00/enmasse-be/internal/jicaf"
)

func TestListOpenCall(t *testing.T) {
	t.Parallel()
	const secret = "test-service-secret-32-bytes-min!!"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/internal/open-call" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.URL.Query().Get("eventListId") != "27caf027-0000-4000-8000-000000000027" {
			t.Errorf("eventListId %s", r.URL.Query().Get("eventListId"))
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"closed":true,"items":[{"id":"a","artistName":"Ayu","applicationUrl":"https://cdn.example/a.pdf","category":"sparks"}]}`))
	}))
	t.Cleanup(srv.Close)

	got, err := jicaf.New(srv.URL, secret).ListOpenCall(context.Background(), "27caf027-0000-4000-8000-000000000027")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Closed || len(got.Items) != 1 || got.Items[0].ArtistName != "Ayu" {
		t.Fatalf("%+v", got)
	}
	if got.Items[0].ApplicationURL == nil || *got.Items[0].ApplicationURL != "https://cdn.example/a.pdf" {
		t.Fatalf("url %+v", got.Items[0].ApplicationURL)
	}
}
