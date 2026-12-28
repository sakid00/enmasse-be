package domain

import "github.com/google/uuid"

const (
	AccountInternal = "internal"
	RoleGodAdmin    = "god_admin"
	RoleAdmin       = "admin"
	RoleCurator     = "curator"
	RoleArtist      = "artist"

	PermUsersView           = "users.view"
	PermUsersCreate         = "users.create"
	PermUsersUpdate         = "users.update"
	PermUsersDelete         = "users.delete"
	PermRolesView           = "roles.view"
	PermRolesCreate         = "roles.create"
	PermRolesUpdate         = "roles.update"
	PermRolesDelete         = "roles.delete"
	PermPermissionsView     = "permissions.view"
	PermPermissionsCreate   = "permissions.create"
	PermPermissionsUpdate   = "permissions.update"
	PermPermissionsDelete   = "permissions.delete"
	PermActivityLogsView    = "activity_logs.view"
	PermArtistsView         = "artists.view"
	PermArtistsUpdate       = "artists.update"
	PermVendorsView         = "vendors.view"
	PermVendorsUpdate       = "vendors.update"
	PermEventListView       = "event_list.view"
	PermEventListCreate     = "event_list.create"
	PermEventListUpdate     = "event_list.update"
	PermEventListDelete     = "event_list.delete"
	PermEventDetailsView    = "event_details.view"
	PermEventDetailsCreate  = "event_details.create"
	PermEventDetailsUpdate  = "event_details.update"
	PermEventDetailsDelete  = "event_details.delete"
	PermCuratorsView        = "curators.view"
	PermCuratorsCreate      = "curators.create"
	PermCuratorsUpdate      = "curators.update"
	PermCuratorsDelete      = "curators.delete"
	PermCurationVotesView   = "curation_votes.view"
	PermCurationVotesCreate = "curation_votes.create"
	PermCurationVotesUpdate = "curation_votes.update"

	PermWarehouseView   = "warehouse.view"
	PermWarehouseCreate = "warehouse.create"
	PermWarehouseUpdate = "warehouse.update"
	PermWarehouseDelete = "warehouse.delete"

	PermConsignmentFinanceView   = "consignment_finance.view"
	PermConsignmentFinanceUpdate = "consignment_finance.update"
)

func ValidPermissionAction(action string) bool {
	switch action {
	case "create", "view", "update", "delete":
		return true
	default:
		return false
	}
}

func (p PortalPrincipal) CanReadActivity() bool {
	if p.Bypass {
		return true
	}
	for _, r := range p.Roles {
		if r == RoleAdmin {
			return true
		}
	}
	return false
}

type PortalPrincipal struct {
	UserID         uuid.UUID
	UserInternalID uuid.UUID
	CuratorID      uuid.UUID
	ArtistID       uuid.UUID
	Roles          []string
	Permissions    []string
	Bypass         bool
}

func (p PortalPrincipal) Allows(slug string) bool {
	if p.Bypass {
		return true
	}
	for _, s := range p.Permissions {
		if s == slug {
			return true
		}
	}
	return false
}
