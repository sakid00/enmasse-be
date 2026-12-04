package domain

import "github.com/google/uuid"

const (
	AccountInternal = "internal"
	RoleGodAdmin    = "god_admin"

	PermUsersRead   = "users.read"
	PermUsersCreate = "users.create"
	PermUsersUpdate = "users.update"
	PermUsersDelete = "users.delete"
	PermRolesRead          = "roles.read"
	PermRolesCreate        = "roles.create"
	PermRolesUpdate        = "roles.update"
	PermRolesDelete        = "roles.delete"
	PermPermissionsRead    = "permissions.read"
	PermPermissionsCreate  = "permissions.create"
	PermPermissionsUpdate  = "permissions.update"
	PermPermissionsDelete  = "permissions.delete"
	PermRolesAssign        = "roles.assign"
	PermActivityLogsRead   = "activity_logs.read"
)

type PortalPrincipal struct {
	UserID         uuid.UUID
	UserInternalID uuid.UUID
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
