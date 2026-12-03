package auth

// Content catalogue access decisions.
//
// Every catalogue item has a scope:
//
//   - personal: only its owner sees and manages it;
//   - unit: shared with an organisational unit and its sub-units; unit
//     admins of the unit (or of an ancestor) and global admins publish,
//     edit and review it;
//   - org: shared with the whole organisation; people with
//     template.publish publish to it and edit their own items, people with
//     template.manage edit any.
//
// Reviewers (catalogue.review, admins by default, grantable to other roles
// with rbac.grants) approve and reject items in review in every scope;
// unit admins review the items of their units. People who only consume an
// item see its latest approved version, and only while it is not retired;
// people who manage or review it see every version.
//
// Like the rest of the package these are pure functions; the server
// gathers unit paths and permissions and translates "cannot see" into 404.

// CatalogueActor is an operator acting on the catalogue.
type CatalogueActor struct {
	Actor
	// HomePath is the path of the actor's home unit (nil: no unit).
	HomePath []string
	// PublishOrg is template.publish, ManageOrg template.manage and
	// Reviewer catalogue.review, after configured grants.
	PublishOrg bool
	ManageOrg  bool
	Reviewer   bool
}

// CatalogueItem describes an item for the decisions below.
type CatalogueItem struct {
	Scope   string
	OwnerID string
	// UnitPath is the path of the item's unit (unit scope only).
	UnitPath []string
	// Status is the status of the latest version; Approved reports
	// whether some version is approved.
	Status   string
	Approved bool
}

// Catalogue scopes and the statuses the decisions need (mirrors model).
const (
	scopePersonal = "personal"
	scopeUnit     = "unit"
	scopeOrg      = "org"
	statusReview  = "review"
	statusRetired = "retired"
)

// adminsUnit reports whether the actor administers the unit with path
// (globally or as a unit admin of it or an ancestor).
func (a CatalogueActor) adminsUnit(path []string) bool {
	if a.Global() {
		return true
	}
	return len(path) > 0 && a.InScope(path)
}

// CanPublishCatalogue reports whether actor may create items in, or move
// items to, a scope (for unit scope: the unit with path).
func CanPublishCatalogue(a CatalogueActor, scope string, unitPath []string) bool {
	switch scope {
	case scopePersonal:
		return a.UserID != ""
	case scopeUnit:
		return len(unitPath) > 0 && a.adminsUnit(unitPath)
	case scopeOrg:
		return a.PublishOrg
	}
	return false
}

// CanManageCatalogue reports whether actor may edit an item, change its
// metadata, submit it for review, retire it or delete it.
func CanManageCatalogue(a CatalogueActor, it CatalogueItem) bool {
	switch it.Scope {
	case scopePersonal:
		return it.OwnerID != "" && it.OwnerID == a.UserID
	case scopeUnit:
		return a.adminsUnit(it.UnitPath)
	case scopeOrg:
		return a.ManageOrg || (a.PublishOrg && it.OwnerID == a.UserID)
	}
	return false
}

// CanReviewCatalogue reports whether actor may approve or reject the
// version of an item that is in review.
func CanReviewCatalogue(a CatalogueActor, it CatalogueItem) bool {
	if a.Reviewer {
		return true
	}
	return it.Scope == scopeUnit && a.adminsUnit(it.UnitPath)
}

// consumes reports whether the item is shared with the actor as a reader.
func (a CatalogueActor) consumes(it CatalogueItem) bool {
	switch it.Scope {
	case scopeOrg:
		return true
	case scopeUnit:
		if len(it.UnitPath) == 0 {
			return false
		}
		unit := it.UnitPath[len(it.UnitPath)-1]
		for _, id := range a.HomePath {
			if id == unit {
				return true
			}
		}
		return a.adminsUnit(it.UnitPath)
	}
	return false
}

// CatalogueSeesAll reports whether actor sees every version of an item
// (drafts included): its managers, and its reviewers while it is in
// review.
func CatalogueSeesAll(a CatalogueActor, it CatalogueItem) bool {
	if CanManageCatalogue(a, it) {
		return true
	}
	return it.Status == statusReview && CanReviewCatalogue(a, it)
}

// CanSeeCatalogue reports whether the item exists for actor at all.
// Readers see items with an approved version that are not retired.
func CanSeeCatalogue(a CatalogueActor, it CatalogueItem) bool {
	if CatalogueSeesAll(a, it) {
		return true
	}
	return it.Approved && it.Status != statusRetired && a.consumes(it)
}

// CanUseCatalogue reports whether actor may insert the item into a
// presentation: when they can see it and, if approvedOnly is set (the
// organisation's setting), only its approved version.
func CanUseCatalogue(a CatalogueActor, it CatalogueItem, approvedOnly bool) bool {
	if !CanSeeCatalogue(a, it) {
		return false
	}
	if approvedOnly {
		return it.Approved && it.Status != statusRetired
	}
	return true
}
