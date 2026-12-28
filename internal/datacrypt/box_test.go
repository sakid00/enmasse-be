package datacrypt_test

import (
	"testing"

	"github.com/sakid00/enmasse-be/internal/datacrypt"
)

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	box, err := datacrypt.New("0123456789abcdef0123456789abcdef", false)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := box.Encrypt("1234567890")
	if err != nil {
		t.Fatal(err)
	}
	got, err := box.Decrypt(blob)
	if err != nil {
		t.Fatal(err)
	}
	if got != "1234567890" {
		t.Fatalf("got %q", got)
	}
	if datacrypt.Last4("1234567890") != "7890" {
		t.Fatalf("last4 %q", datacrypt.Last4("1234567890"))
	}
}

func TestEmptyPlaintext(t *testing.T) {
	t.Parallel()
	box, err := datacrypt.New("", true)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := box.Encrypt("")
	if err != nil {
		t.Fatal(err)
	}
	if blob != nil {
		t.Fatal("empty plaintext must store nil")
	}
	got, err := box.Decrypt(nil)
	if err != nil || got != "" {
		t.Fatalf("decrypt empty: %q %v", got, err)
	}
}
