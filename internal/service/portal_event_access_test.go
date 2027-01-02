package service

import (
	"testing"

	"github.com/sakid00/enmasse-be/internal/domain"
)

func TestEventWriteAllowed(t *testing.T) {
	t.Parallel()
	permission := domain.PortalPrincipal{Permissions: []string{domain.PermEventDetailsUpdate}}
	if !eventWriteAllowed(permission, domain.PermEventDetailsUpdate, nil) {
		t.Fatal("previous update permission must still write")
	}
	leader := domain.PortalPrincipal{}
	if !eventWriteAllowed(leader, domain.PermEventDetailsUpdate, []string{eventRoleLeader}) {
		t.Fatal("assigned leader must write")
	}
	if eventWriteAllowed(domain.PortalPrincipal{}, domain.PermEventDetailsUpdate, nil) {
		t.Fatal("staff without permission or leader role must not write")
	}
	if !eventWriteAllowed(domain.PortalPrincipal{Bypass: true}, domain.PermEventDetailsUpdate, nil) {
		t.Fatal("god admin must write")
	}
}

func TestDetailsCreateAllowed(t *testing.T) {
	t.Parallel()
	creator := domain.PortalPrincipal{Permissions: []string{domain.PermEventDetailsCreate}}
	if !detailsCreateAllowed(creator, nil) {
		t.Fatal("previous create permission must still add details")
	}
	if !detailsCreateAllowed(domain.PortalPrincipal{}, []string{eventRoleLeader}) {
		t.Fatal("assigned leader must add details")
	}
	if detailsCreateAllowed(domain.PortalPrincipal{Permissions: []string{domain.PermEventDetailsUpdate}}, nil) {
		t.Fatal("update permission alone must not add details")
	}
}
