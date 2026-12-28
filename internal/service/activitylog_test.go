package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

func TestRequireReason(t *testing.T) {
	t.Parallel()
	if err := service.RequireReason("   "); err == nil {
		t.Fatal("blank reason must fail")
	}
	if err := service.RequireReason("correct city"); err != nil {
		t.Fatalf("got %v", err)
	}
	if err := service.RequireReason(strings.Repeat("a", 501)); err == nil {
		t.Fatal("long reason must fail")
	}
	if err := service.RequireReason("bad\nreason"); err == nil {
		t.Fatal("control characters must fail")
	}
}

func TestWriteMutationActivityRequiresReason(t *testing.T) {
	t.Parallel()
	err := service.WriteMutationActivity(context.Background(), nil, service.ActivityInput{
		Action:     "update",
		ObjectType: "users",
	})
	ae, ok := domain.IsAppError(err)
	if !ok || ae.Code != "validation" {
		t.Fatalf("want validation before insert, got %v", err)
	}
}

func TestStripSecretJSON(t *testing.T) {
	t.Parallel()
	in := json.RawMessage(`{"city":"Jakarta","passwordHash":"x","password_hash":"y","accountNumber":"123","passportNumber":"JT1","photoUrl":"https://media.example/a.jpg","nested":{"passwordCipher":"z","ok":1}}`)
	got := service.StripSecretJSON(in)
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["passwordHash"]; ok {
		t.Fatal("passwordHash must be stripped")
	}
	if _, ok := m["password_hash"]; ok {
		t.Fatal("password_hash must be stripped")
	}
	nested, _ := m["nested"].(map[string]any)
	if _, ok := nested["passwordCipher"]; ok {
		t.Fatal("nested passwordCipher must be stripped")
	}
	if _, ok := m["accountNumber"]; ok {
		t.Fatal("accountNumber must be stripped")
	}
	if _, ok := m["passportNumber"]; ok {
		t.Fatal("passportNumber must be stripped")
	}
	if _, ok := m["photoUrl"]; ok {
		t.Fatal("photoUrl must be stripped")
	}
	if m["city"] != "Jakarta" {
		t.Fatalf("city: %v", m["city"])
	}
	if nested["ok"].(float64) != 1 {
		t.Fatalf("ok: %v", nested["ok"])
	}
}
