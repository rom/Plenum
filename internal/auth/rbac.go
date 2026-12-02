package auth

// Permission is a fine-grained capability checked by HTTP handlers.
type Permission string

// Permissions understood by the server.
const (
	PermPresentationOwn Permission = "presentation:own" // create/edit/run own presentations
	PermPresentationAll Permission = "presentation:all" // manage anyone's presentations
	PermThemeOwn        Permission = "theme:own"        // create own themes
	PermThemeShared     Permission = "theme:shared"     // manage instance-wide themes
	PermUserManage      Permission = "user:manage"      // create/update/delete users
	PermAuditRead       Permission = "audit:read"       // read and verify the audit trail
	PermSystemRead      Permission = "system:read"      // overview and monitoring
	PermResultsAll      Permission = "results:all"      // read results of any session
)

// Roles map to permission sets. Roles are deliberately coarse; the
// permission layer lets new roles be added without touching handlers.
var Roles = map[string][]Permission{
	"admin": {
		PermPresentationOwn, PermPresentationAll, PermThemeOwn, PermThemeShared,
		PermUserManage, PermAuditRead, PermSystemRead, PermResultsAll,
	},
	"presenter": {PermPresentationOwn, PermThemeOwn},
	"auditor":   {PermAuditRead, PermSystemRead, PermResultsAll},
}

// Can reports whether role has permission p.
func Can(role string, p Permission) bool {
	for _, x := range Roles[role] {
		if x == p {
			return true
		}
	}
	return false
}

// PermissionsOf lists a role's permissions.
func PermissionsOf(role string) []Permission {
	out := append([]Permission(nil), Roles[role]...)
	if out == nil {
		out = []Permission{}
	}
	return out
}
