package auth

// Delegated administration per organisational unit.
//
// Units (a school, a department, …) form a tree of at most MaxUnitDepth
// levels. Every operator has at most one home unit; a presentation belongs
// to its owner's home unit. A "unit admin" assignment (user × unit) lets a
// non-admin manage the accounts and groups of that unit and its sub-units
// and read the presentations owned there, and nothing outside it. Global
// admins (users.manage) keep everything.
//
// Units are identified by their path: the ids from the root down to the
// unit itself. A path is in an actor's scope when any of the actor's admin
// units appears on it. The decisions below are pure functions so they can
// be tested exhaustively; the server only gathers the paths.

// MaxUnitDepth is the maximum depth of the unit tree (a root unit has
// depth 1).
const MaxUnitDepth = 5

// PermUsersManageUnit is not part of any role: the server adds it to the
// caller's permission list when they hold at least one unit admin
// assignment, so the UI can show the scoped administration pages.
const PermUsersManageUnit Permission = "users.manage.unit"

// Actor is an operator acting on accounts, groups or units.
type Actor struct {
	UserID string
	Role   string
	// AdminUnits are the units the actor is a unit admin of.
	AdminUnits []string
}

// Global reports whether the actor is a global administrator.
func (a Actor) Global() bool { return Can(a.Role, PermUsersManage) }

// Delegated reports whether the actor administers at least one unit
// without being a global administrator.
func (a Actor) Delegated() bool { return !a.Global() && len(a.AdminUnits) > 0 }

// Administers reports whether the actor may use the administration API at
// all (globally or for some unit).
func (a Actor) Administers() bool { return a.Global() || len(a.AdminUnits) > 0 }

// InScope reports whether the unit with the given path (root first) lies
// in the actor's scope. Global admins cover everything, including "no
// unit" (an empty path); delegated admins never cover an empty path.
func (a Actor) InScope(path []string) bool {
	if a.Global() {
		return true
	}
	for _, id := range path {
		for _, u := range a.AdminUnits {
			if id != "" && id == u {
				return true
			}
		}
	}
	return false
}

// UserTarget is an account an actor wants to manage.
type UserTarget struct {
	ID   string
	Role string
	// UnitPath is the path of the target's home unit (nil: no unit).
	UnitPath []string
	// AdminPaths are the paths of the units the target administers.
	AdminPaths [][]string
}

// UserAction is an operation on an account.
type UserAction int

// Account actions.
const (
	UserView     UserAction = iota // see it in lists, open it
	UserUpdate                     // change name, enable or disable
	UserResetMFA                   // reset the second factor
	UserInvite                     // (re)send an invitation
	UserSetRole                    // change the global role (see CanAssignRole)
	UserSetUnit                    // move to another unit (the new unit must be in scope too)
	UserPassword                   // set a password directly
	UserDelete                     // delete the account
)

// AllUserActions lists every account action (for tests).
var AllUserActions = []UserAction{UserView, UserUpdate, UserResetMFA, UserInvite, UserSetRole, UserSetUnit, UserPassword, UserDelete}

// String names an account action.
func (a UserAction) String() string {
	switch a {
	case UserView:
		return "view"
	case UserUpdate:
		return "update"
	case UserResetMFA:
		return "reset_mfa"
	case UserInvite:
		return "invite"
	case UserSetRole:
		return "set_role"
	case UserSetUnit:
		return "set_unit"
	case UserPassword:
		return "password"
	case UserDelete:
		return "delete"
	}
	return "unknown"
}

// delegatedUserActions are what a unit admin may do to an account in scope.
var delegatedUserActions = map[UserAction]bool{UserView: true, UserUpdate: true, UserResetMFA: true,
	UserInvite: true, UserSetRole: true, UserSetUnit: true}

// CanAdminUser reports whether actor may see and manage target at all.
// Global admins may manage everyone (the handlers add the self and
// last-admin rules). A unit admin may manage an account only when
//
//   - it is not their own account,
//   - it is not a global administrator,
//   - its home unit is in their scope, and
//   - every unit it administers is in their scope too (so a school admin
//     cannot disable the district admin who happens to work there).
//
// Everything else is out of scope and must look like it does not exist.
func CanAdminUser(actor Actor, target UserTarget) bool {
	if actor.Global() {
		return true
	}
	if !actor.Delegated() || target.ID == "" || target.ID == actor.UserID || target.Role == RoleAdmin {
		return false
	}
	if len(target.UnitPath) == 0 || !actor.InScope(target.UnitPath) {
		return false
	}
	for _, p := range target.AdminPaths {
		if !actor.InScope(p) {
			return false
		}
	}
	return true
}

// AllowedUserAction is CanAdminUser for one action.
func AllowedUserAction(actor Actor, target UserTarget, a UserAction) bool {
	if !CanAdminUser(actor, target) {
		return false
	}
	return actor.Global() || delegatedUserActions[a]
}

// CanAssignRole reports whether actor may give an account the global role
// (when creating it or changing it). Unit admins can hand out presenter and
// analyst, never admin.
func CanAssignRole(actor Actor, role string) bool {
	if !ValidRole(role) {
		return false
	}
	if actor.Global() {
		return true
	}
	return actor.Delegated() && role != RoleAdmin
}

// AssignableRoles lists the roles actor may hand out.
func AssignableRoles(actor Actor) []string {
	var out []string
	for _, r := range []string{RoleAdmin, RolePresenter, RoleAnalyst} {
		if CanAssignRole(actor, r) {
			out = append(out, r)
		}
	}
	return out
}

// CanManageGroupsIn reports whether actor may create, rename, delete and
// fill groups that belong to the unit with path. Global groups (empty
// path) are for global admins only.
func CanManageGroupsIn(actor Actor, path []string) bool {
	if actor.Global() {
		return true
	}
	return actor.Delegated() && len(path) > 0 && actor.InScope(path)
}

// CanManageUnits reports whether actor may create, rename, move and delete
// units and assign unit admins. Only global admins may: a unit admin
// shaping the tree could move units into their own scope.
func CanManageUnits(actor Actor) bool { return actor.Global() }

// unitScopeActions are the presentation actions a unit admin gets on
// presentations owned in their scope: read access, like a viewer.
var unitScopeActions = map[Action]bool{ActRead: true, ActResults: true}
