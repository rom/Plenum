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
	// PermTemplatePublish publishes presentations to the organisation's
	// template gallery (admins by default; see config rbac.grants).
	PermTemplatePublish Permission = "template.publish"
	// PermTemplateManage features and unpublishes anybody's templates.
	PermTemplateManage Permission = "template.manage"
	// PermLegalHold places and releases legal holds.
	PermLegalHold Permission = "legal.hold"
	// PermCatalogueReview approves and rejects content catalogue items
	// (admins by default; see config rbac.grants).
	PermCatalogueReview Permission = "catalogue.review"
	// PermSystemSettings changes the server's settings in the admin
	// interface (Admin → Settings). Administrators only; it can never be
	// granted to another role (config rbac.grants).
	PermSystemSettings Permission = "system.settings"
)

var rolePerms = map[string]map[Permission]bool{
	RoleAdmin: set(PermPresentationCreate, PermPresentationReadOwn, PermPresentationReadAny,
		PermPresentationWriteOwn, PermPresentationWriteAny, PermPresentOwn, PermPresentAny,
		PermResultsOwn, PermResultsAny, PermMediaUpload, PermUsersManage, PermAuditRead, PermSystemOverview,
		PermTemplatePublish, PermTemplateManage, PermLegalHold, PermCatalogueReview, PermSystemSettings),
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
	ActDelete // delete the presentation or erase its results
	ActShare  // manage who it is shared with
	// ActModerate: moderate the Q&A (approve, hide, reply, label, assign,
	// merge, mark answered, follow-up list) without editing or presenting.
	ActModerate
	// ActShareResults: create and revoke result sharing links (aggregate
	// results for people without an account). It needs the results
	// permission of the caller's role and, on someone else's presentation,
	// an editor or co-owner grant: viewers and moderators may look at
	// results but not hand them to outsiders.
	ActShareResults
	// ActModerateReplies: approve or hide open replies, quadrant notes
	// and word cloud words during a live session.
	ActModerateReplies
	// ActFollowUp: insert a follow-up question after the current slide
	// during a live session ("Ask follow-up"). Owners and editors need
	// write access as well (see the server); a co-host needs the
	// follow-up capability.
	ActFollowUp
	// ActNavigate: move the live session to another slide (next,
	// previous, go to) without the other presenter controls.
	ActNavigate
	// ActCohost: open the co-host console of the live session.
	ActCohost
)

// CanOnPresentation decides access for a user with role and id to a
// presentation owned by ownerID that is not shared with them. See Allowed.
func CanOnPresentation(role, userID, ownerID string, a Action) bool {
	return Allowed(Subject{Role: role, UserID: userID, OwnerID: ownerID}, a)
}

// Permissions lists the permissions of a role (for the UI).
func Permissions(role string) []Permission {
	var out []Permission
	for _, p := range []Permission{PermPresentationCreate, PermPresentationReadOwn, PermPresentationReadAny,
		PermPresentationWriteOwn, PermPresentationWriteAny, PermPresentOwn, PermPresentAny,
		PermResultsOwn, PermResultsAny, PermMediaUpload, PermUsersManage, PermAuditRead, PermSystemOverview,
		PermTemplatePublish, PermTemplateManage, PermLegalHold, PermCatalogueReview, PermSystemSettings} {
		if Can(role, p) {
			out = append(out, p)
		}
	}
	return out
}
