package r2

import "testing"

func TestKeyFromStored(t *testing.T) {
	t.Parallel()
	client := &Client{cfg: Config{PublicBaseURL: "http://127.0.0.1:9000/enmasse-dev"}}
	if got := client.KeyFromStored("artists/a/profile/x.jpg"); got != "artists/a/profile/x.jpg" {
		t.Fatalf("artist key: %q", got)
	}
	if got := client.KeyFromStored("events/e/trading-terms/x.pdf"); got != "events/e/trading-terms/x.pdf" {
		t.Fatalf("event key: %q", got)
	}
	stored := "http://127.0.0.1:9000/enmasse-dev/events/e/artists/a/stock/x.jpg"
	if got := client.KeyFromStored(stored); got != "events/e/artists/a/stock/x.jpg" {
		t.Fatalf("public url: %q", got)
	}
	if got := client.KeyFromStored("other/x"); got != "" {
		t.Fatalf("unknown key: %q", got)
	}
}
