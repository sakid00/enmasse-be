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
	admin := domain.PortalPrincipal{Permissions: []string{"users.view"}}
	if admin.Allows("users.create") {
		t.Fatal("missing slug must deny")
	}
	if !admin.Allows("users.view") {
		t.Fatal("held slug must allow")
	}
}

func TestValidPermissionAction(t *testing.T) {
	t.Parallel()
	for _, action := range []string{"create", "view", "update", "delete"} {
		if !domain.ValidPermissionAction(action) {
			t.Fatalf("expected %s to be allowed", action)
		}
	}
	for _, action := range []string{"read", "assign", "publish", "withdraw", ""} {
		if domain.ValidPermissionAction(action) {
			t.Fatalf("expected %s to be rejected", action)
		}
	}
}

func TestCanReadActivity(t *testing.T) {
	t.Parallel()
	god := domain.PortalPrincipal{Bypass: true}
	if !god.CanReadActivity() {
		t.Fatal("god_admin")
	}
	admin := domain.PortalPrincipal{Roles: []string{domain.RoleAdmin}}
	if !admin.CanReadActivity() {
		t.Fatal("admin role")
	}
	other := domain.PortalPrincipal{Roles: []string{"editor"}, Permissions: []string{domain.PermActivityLogsView}}
	if other.CanReadActivity() {
		t.Fatal("custom role with slug must not read activity")
	}
}
