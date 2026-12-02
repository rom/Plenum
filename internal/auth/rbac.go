package auth

// Role names.
const (
	RoleAdmin     = "admin"
	RolePresenter = "presenter"
	RoleAnalyst   = "analyst"
)

// Permission is an action an operator may perform.
type Permission string

// Permissions. "Own" variants apply to presentations the user owns, "Any"
// variants to all presentations.
const (
	PermPresentationCreate   Permission = "presentation.create"
	PermPresentationReadOwn  Permission = "presentation.read.own"
	PermPresentationReadAny  Permission = "presentation.read.any"
	PermPresentationWriteOwn Permission = "presentation.write.own"
	PermPresentationWriteAny Permission = "presentation.write.any"
	PermPresentOwn           Permission = "presentation.present.own"
	PermPresentAny           Permission = "presentation.present.any"
	PermResultsOwn           Permission = "results.read.own"
	PermResultsAny           Permission = "results.read.any"
	PermMediaUpload          Permission = "media.upload"
	PermUsersManage          Permission = "users.manage"
	PermAuditRead            Permission = "audit.read"
	PermSystemOverview       Permission = "system.overview"
)

var rolePerms = map[string]map[Permission]bool{
	RoleAdmin: set(PermPresentationCreate, PermPresentationReadOwn, PermPresentationReadAny,
		PermPresentationWriteOwn, PermPresentationWriteAny, PermPresentOwn, PermPresentAny,
		PermResultsOwn, PermResultsAny, PermMediaUpload, PermUsersManage, PermAuditRead, PermSystemOverview),
	RolePresenter: set(PermPresentationCreate, PermPresentationReadOwn, PermPresentationWriteOwn,
		PermPresentOwn, PermResultsOwn, PermMediaUpload),
	RoleAnalyst: set(PermPresentationReadOwn, PermPresentationReadAny, PermResultsOwn, PermResultsAny),
}

func set(ps ...Permission) map[Permission]bool {
	m := make(map[Permission]bool, len(ps))
	for _, p := range ps {
		m[p] = true
	}
	return m
}

// ValidRole reports whether r is a known role.
func ValidRole(r string) bool { _, ok := rolePerms[r]; return ok }

// Can reports whether role has permission p.
func Can(role string, p Permission) bool { return rolePerms[role][p] }

// Action is an operation on a presentation.
type Action int

// Presentation actions.
const (
	ActRead Action = iota
	ActWrite
	ActPresent
	ActResults
)

// CanOnPresentation decides access for a user with role and id to a
// presentation owned by ownerID.
func CanOnPresentation(role, userID, ownerID string, a Action) bool {
	own := userID != "" && userID == ownerID
	var ownP, anyP Permission
	switch a {
	case ActRead:
		ownP, anyP = PermPresentationReadOwn, PermPresentationReadAny
	case ActWrite:
		ownP, anyP = PermPresentationWriteOwn, PermPresentationWriteAny
	case ActPresent:
		ownP, anyP = PermPresentOwn, PermPresentAny
	case ActResults:
		ownP, anyP = PermResultsOwn, PermResultsAny
	default:
		return false
	}
	if Can(role, anyP) {
		return true
	}
	return own && Can(role, ownP)
}

// Permissions lists the permissions of a role (for the UI).
func Permissions(role string) []Permission {
	var out []Permission
	for _, p := range []Permission{PermPresentationCreate, PermPresentationReadOwn, PermPresentationReadAny,
		PermPresentationWriteOwn, PermPresentationWriteAny, PermPresentOwn, PermPresentAny,
		PermResultsOwn, PermResultsAny, PermMediaUpload, PermUsersManage, PermAuditRead, PermSystemOverview} {
		if Can(role, p) {
			out = append(out, p)
		}
	}
	return out
}
