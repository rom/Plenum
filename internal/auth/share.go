package auth

// Share roles a presentation owner (or co-owner, or an admin) can grant to
// another operator for one presentation.
const (
	ShareViewer  = "viewer"   // read the presentation and its results
	ShareEditor  = "editor"   // viewer + edit and present
	ShareCoOwner = "co-owner" // editor + share, delete and erase results
)

// ShareRoles lists the share roles from least to most privileged.
var ShareRoles = []string{ShareViewer, ShareEditor, ShareCoOwner}

// ValidShareRole reports whether r is a known share role.
func ValidShareRole(r string) bool {
	_, ok := shareActions[r]
	return ok
}

var shareActions = map[string]map[Action]bool{
	ShareViewer:  {ActRead: true, ActResults: true},
	ShareEditor:  {ActRead: true, ActResults: true, ActWrite: true, ActPresent: true},
	ShareCoOwner: {ActRead: true, ActResults: true, ActWrite: true, ActPresent: true, ActDelete: true, ActShare: true},
}

// AllActions lists every presentation action (for tests and the UI).
var AllActions = []Action{ActRead, ActWrite, ActPresent, ActResults, ActDelete, ActShare}

// String names an action (used in API responses).
func (a Action) String() string {
	switch a {
	case ActRead:
		return "read"
	case ActWrite:
		return "write"
	case ActPresent:
		return "present"
	case ActResults:
		return "results"
	case ActDelete:
		return "delete"
	case ActShare:
		return "share"
	}
	return "unknown"
}

// actionPerms maps an action to the role permissions that govern it for
// one's own presentations and for anybody's.
func actionPerms(a Action) (own, anyP Permission, ok bool) {
	switch a {
	case ActRead:
		return PermPresentationReadOwn, PermPresentationReadAny, true
	case ActWrite, ActDelete, ActShare:
		return PermPresentationWriteOwn, PermPresentationWriteAny, true
	case ActPresent:
		return PermPresentOwn, PermPresentAny, true
	case ActResults:
		return PermResultsOwn, PermResultsAny, true
	}
	return "", "", false
}

// Subject is everything the access decision needs about a caller and a
// presentation.
type Subject struct {
	Role    string // the caller's global role
	UserID  string // the caller
	OwnerID string // the presentation's owner
	Share   string // the share role granted to the caller on it ("" if none)
}

// Allowed is the single access decision for presentation actions. Every
// presentation route goes through it (via the server's loadPres):
//
//   - a role with the ".any" permission may act on every presentation;
//   - the owner may act when the role has the ".own" permission;
//   - someone the presentation is shared with may perform the actions of
//     their share role, but never more than their global role allows on
//     presentations of their own (an analyst granted "editor" can still
//     only read).
func Allowed(s Subject, a Action) bool {
	own, anyP, ok := actionPerms(a)
	if !ok {
		return false
	}
	if Can(s.Role, anyP) {
		return true
	}
	if s.UserID == "" {
		return false
	}
	if s.UserID == s.OwnerID {
		return Can(s.Role, own)
	}
	return shareActions[s.Share][a] && Can(s.Role, own)
}

// ShareRoleFits reports whether a user with global role can use every
// action of share role (so granting it is meaningful).
func ShareRoleFits(role, share string) bool {
	acts, ok := shareActions[share]
	if !ok {
		return false
	}
	for a := range acts {
		own, _, _ := actionPerms(a)
		if !Can(role, own) {
			return false
		}
	}
	return true
}
