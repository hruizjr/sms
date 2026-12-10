package admin

import "slices"

// Role is an administrator's single, fixed role (G8-11). Deny by default: a role holds exactly the
// permissions of the approved matrix (G8-12, amended by G8-82) and nothing else.
type Role string

// Roles.
const (
	RoleSuperAdmin Role = "super_admin"
	RoleOperations Role = "operations"
	RoleFinance    Role = "finance"
)

// Roles lists every role, in display order.
var Roles = []Role{RoleSuperAdmin, RoleOperations, RoleFinance}

// Valid reports whether r is a known role.
func (r Role) Valid() bool { return slices.Contains(Roles, r) }

// Permission is one entry of the admin permission matrix. Its values are the AdminPermission enum of
// contracts/openapi/admin-api-v1.yaml (each operation declares one in x-required-permission).
type Permission string

// Permissions (G8-12; sender_ids:authorize_sharing, security_events:reveal_source_ip and
// platform_audit:reveal_source_ip added by G8-82, TD-3, TD-11 and TD-14). Pull request 8.1 serves
// only the administrator and platform audit operations; the others are used by later pull requests.
const (
	PermTenantsRead                  Permission = "tenants:read"
	PermTenantsCreate                Permission = "tenants:create"
	PermTenantsChangeStatus          Permission = "tenants:change_status"
	PermSenderIDsRead                Permission = "sender_ids:read"
	PermSenderIDsApprove             Permission = "sender_ids:approve"
	PermSenderIDsAuthorizeSharing    Permission = "sender_ids:authorize_sharing"
	PermRateLimitsRead               Permission = "rate_limits:read"
	PermRateLimitsManage             Permission = "rate_limits:manage"
	PermQuotasRead                   Permission = "quotas:read"
	PermQuotasManage                 Permission = "quotas:manage"
	PermSecurityEventsRead           Permission = "security_events:read"
	PermSecurityEventsRevealSourceIP Permission = "security_events:reveal_source_ip"
	PermPlatformAuditRead            Permission = "platform_audit:read"
	PermPlatformAuditRevealSourceIP  Permission = "platform_audit:reveal_source_ip"
	PermAdminUsersRead               Permission = "admin_users:read"
	PermAdminUsersManage             Permission = "admin_users:manage"
	// PermSelf marks the self-service operations that need no permission: signing in and out, MFA
	// enrolment, one's own recovery codes, password and sessions (G8-12).
	PermSelf Permission = "self"
	// PermPublic marks the operations that need no session: signing in and accepting a setup link.
	PermPublic Permission = "public"
)

// Permissions lists every permission of the matrix (not PermSelf and PermPublic).
var Permissions = []Permission{
	PermTenantsRead, PermTenantsCreate, PermTenantsChangeStatus,
	PermSenderIDsRead, PermSenderIDsApprove, PermSenderIDsAuthorizeSharing,
	PermRateLimitsRead, PermRateLimitsManage, PermQuotasRead, PermQuotasManage,
	PermSecurityEventsRead, PermSecurityEventsRevealSourceIP,
	PermPlatformAuditRead, PermPlatformAuditRevealSourceIP,
	PermAdminUsersRead, PermAdminUsersManage,
}

// rolePermissions is the approved matrix, fixed in code (G8-11, G8-12, G8-82).
var rolePermissions = map[Role][]Permission{
	RoleSuperAdmin: Permissions,
	RoleOperations: {
		PermTenantsRead, PermTenantsCreate, PermTenantsChangeStatus,
		PermSenderIDsRead, PermSenderIDsApprove,
		PermRateLimitsRead, PermRateLimitsManage, PermQuotasRead, PermQuotasManage,
		PermSecurityEventsRead, PermSecurityEventsRevealSourceIP,
	},
	RoleFinance: {PermTenantsRead, PermQuotasRead},
}

// Can reports whether role holds permission. Unknown roles and unknown permissions hold nothing;
// PermSelf is held by every role; PermPublic needs no role.
func Can(role Role, permission Permission) bool {
	if permission == PermPublic {
		return true
	}
	if !role.Valid() {
		return false
	}
	if permission == PermSelf {
		return true
	}
	return slices.Contains(rolePermissions[role], permission)
}

// PermissionsOf returns the permissions role holds, in matrix order (nil for an unknown role).
func PermissionsOf(role Role) []Permission {
	return slices.Clone(rolePermissions[role])
}
