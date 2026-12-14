package service

import (
	"encoding/json"
	"testing"
)

func TestSnapshotLabel(t *testing.T) {
	t.Parallel()
	name := json.RawMessage(`{"name":" God admin "}`)
	if got := snapshotLabel(&name); got != "God admin" {
		t.Fatalf("name: %q", got)
	}
	person := json.RawMessage(`{"firstName":"Ada","lastName":"Kusuma","email":"ada@enmasse.id"}`)
	if got := snapshotLabel(&person); got != "Ada Kusuma" {
		t.Fatalf("person: %q", got)
	}
	email := json.RawMessage(`{"email":" ada@enmasse.id "}`)
	if got := snapshotLabel(&email); got != "ada@enmasse.id" {
		t.Fatalf("email: %q", got)
	}
	events := json.RawMessage(`["JICAF 2024"]`)
	if got := snapshotLabel(&events); got != "" {
		t.Fatalf("array: %q", got)
	}
	if snapshotLabel(nil) != "" {
		t.Fatal("nil")
	}
}
