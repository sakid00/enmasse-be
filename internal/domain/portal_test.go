package domain_test

import (
	"testing"

	"github.com/sakid00/enmasse-be/internal/domain"
)

func TestPortalPrincipalAllows(t *testing.T) {
	t.Parallel()
	god := domain.PortalPrincipal{Bypass: true}
	if !god.Allows("users.create") {
		t.Fatal("god_admin must bypass")
	}
	admin := domain.PortalPrincipal{Permissions: []string{"users.read"}}
	if admin.Allows("users.create") {
		t.Fatal("missing slug must deny")
	}
	if !admin.Allows("users.read") {
		t.Fatal("held slug must allow")
	}
}
