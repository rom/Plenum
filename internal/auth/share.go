package auth

// Share roles a presentation owner (or co-owner, or an admin) can grant to
// another operator for one presentation.
const (
	ShareViewer = "viewer" // read the presentation and its results
	// ShareModerator is viewer + moderate Q&A (approve, hide, reply,
	// label, assign, merge, mark answered). It cannot edit the
	// presentation, change slides or control the live session.
	ShareModerator = "moderator"
	// ShareCoHost is viewer + the co-host console, plus the capabilities
	// chosen for the grant (see Caps): moderate replies, manage the Q&A,
	// ask follow-up questions, move between slides. It never edits the
	// presentation or starts, stops or resets the session. Only people
	// can be co-hosts, not groups.
	ShareCoHost  = "co-host"
	ShareEditor  = "editor"   // viewer + moderate, edit and present
	ShareCoOwner = "co-owner" // editor + share, delete and erase results
)

// ShareRoles lists the share roles from least to most privileged. Every
// role can do everything the roles before it can, so the strongest of
// several grants never loses an action. A co-host's capabilities are
// kept apart from the role (Subject.Caps), so a stronger group grant
// never takes them away either.
var ShareRoles = []string{ShareViewer, ShareCoHost, ShareModerator, ShareEditor, ShareCoOwner}

// ValidShareRole reports whether r is a known share role.
func ValidShareRole(r string) bool {
	_, ok := shareActions[r]
	return ok
}

// ValidGroupShareRole reports whether r may be granted to a group: every
// share role except co-host, which is chosen per person.
func ValidGroupShareRole(r string) bool {
	return ValidShareRole(r) && r != ShareCoHost
}

var shareActions = map[string]map[Action]bool{
	ShareViewer:    {ActRead: true, ActResults: true},
	ShareCoHost:    {ActRead: true, ActResults: true, ActCohost: true},
	ShareModerator: {ActRead: true, ActResults: true, ActCohost: true, ActModerate: true},
	ShareEditor: {ActRead: true, ActResults: true, ActCohost: true, ActModerate: true, ActWrite: true, ActPresent: true, ActShareResults: true,
		ActModerateReplies: true, ActFollowUp: true, ActNavigate: true},
	ShareCoOwner: {ActRead: true, ActResults: true, ActCohost: true, ActModerate: true, ActWrite: true, ActPresent: true, ActDelete: true, ActShare: true,
		ActShareResults: true, ActModerateReplies: true, ActFollowUp: true, ActNavigate: true},
}

// AllActions lists every presentation action (for tests and the UI).
var AllActions = []Action{ActRead, ActWrite, ActPresent, ActResults, ActDelete, ActShare, ActModerate, ActShareResults,
	ActModerateReplies, ActFollowUp, ActNavigate, ActCohost}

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
	case ActModerate:
		return "moderate"
	case ActShareResults:
		return "share_results"
	case ActModerateReplies:
		return "moderate_replies"
	case ActFollowUp:
		return "followup"
	case ActNavigate:
		return "navigate"
	case ActCohost:
		return "cohost"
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
	case ActPresent, ActModerate, ActModerateReplies, ActFollowUp, ActNavigate, ActCohost:
		// Moderating Q&A is part of presenting: whoever may present may
		// moderate, and a moderator grant needs a role that may present.
		// The same holds for every co-host capability.
		return PermPresentOwn, PermPresentAny, true
	case ActResults, ActShareResults:
		// Sharing results outside needs the results permission: an
		// analyst (results.read.any) may share any presentation's results.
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
	// UnitScope is set when the caller is a unit admin whose scope covers
	// the owner's home unit (read access, see scope.go).
	UnitScope bool
	// Caps are the co-host capabilities of the caller's personal co-host
	// grant (0 without one). They add actions to the share role's, again
	// capped by the global role.
	Caps Caps
}

// Allowed is the single access decision for presentation actions. Every
// presentation route goes through it (via the server's loadPres):
//
//   - a role with the ".any" permission may act on every presentation;
//   - the owner may act when the role has the ".own" permission;
//   - someone the presentation is shared with may perform the actions of
//     their share role, but never more than their global role allows on
//     presentations of their own (an analyst granted "editor" can still
//     only read);
//   - a unit admin may read presentations (and their results) owned in
//     their unit or its sub-units, again capped by their own role.
//
// The share role is the strongest of the caller's personal grant and the
// grants of the groups they belong to (see StrongestShare).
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
	if (shareActions[s.Share][a] || ValidShareRole(s.Share) && s.Caps.allows(a)) && Can(s.Role, own) {
		return true
	}
	return s.UnitScope && unitScopeActions[a] && Can(s.Role, own)
}

// StrongestShare returns the most privileged valid share role in roles
// ("" when there is none). A user can be reached by a personal grant and by
// several group grants; the strongest one counts.
func StrongestShare(roles ...string) string {
	best, rank := "", -1
	for _, r := range roles {
		for i, sr := range ShareRoles {
			if r == sr && i > rank {
				best, rank = r, i
			}
		}
	}
	return best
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
