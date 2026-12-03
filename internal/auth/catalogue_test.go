package auth

import "testing"

func catActors() map[string]CatalogueActor {
	return map[string]CatalogueActor{
		"admin":      {Actor: Actor{UserID: "adm", Role: RoleAdmin}, PublishOrg: true, ManageOrg: true, Reviewer: true},
		"owner":      {Actor: Actor{UserID: "own", Role: RolePresenter}, HomePath: []string{"root", "school"}},
		"member":     {Actor: Actor{UserID: "mem", Role: RolePresenter}, HomePath: []string{"root", "school", "class"}},
		"outsider":   {Actor: Actor{UserID: "out", Role: RolePresenter}, HomePath: []string{"root", "other"}},
		"unitadmin":  {Actor: Actor{UserID: "ua", Role: RolePresenter, AdminUnits: []string{"school"}}, HomePath: []string{"root", "school"}},
		"otheradmin": {Actor: Actor{UserID: "oa", Role: RolePresenter, AdminUnits: []string{"other"}}, HomePath: []string{"root", "other"}},
		"publisher":  {Actor: Actor{UserID: "pub", Role: RolePresenter}, PublishOrg: true},
		"reviewer":   {Actor: Actor{UserID: "rev", Role: RolePresenter}, Reviewer: true},
		"analyst":    {Actor: Actor{UserID: "an", Role: RoleAnalyst}},
	}
}

func TestCatalogue_LogicPublish(t *testing.T) {
	as := catActors()
	school := []string{"root", "school"}
	cases := []struct {
		actor, scope string
		path         []string
		want         bool
	}{
		{"owner", "personal", nil, true},
		{"owner", "unit", school, false},
		{"owner", "org", nil, false},
		{"unitadmin", "unit", school, true},
		{"unitadmin", "unit", []string{"root", "school", "class"}, true},
		{"unitadmin", "unit", []string{"root"}, false},
		{"unitadmin", "unit", nil, false},
		{"otheradmin", "unit", school, false},
		{"admin", "unit", school, true},
		{"admin", "org", nil, true},
		{"publisher", "org", nil, true},
		{"publisher", "unit", school, false},
		{"reviewer", "org", nil, false},
		{"owner", "galaxy", nil, false},
		{"admin", "unit", nil, false},
	}
	for _, c := range cases {
		if got := CanPublishCatalogue(as[c.actor], c.scope, c.path); got != c.want {
			t.Errorf("%s publish %s %v: got %v", c.actor, c.scope, c.path, got)
		}
	}
	if CanPublishCatalogue(CatalogueActor{}, "personal", nil) {
		t.Error("anonymous actor may publish")
	}
}

func TestCatalogue_SecurityVisibilityAndManagement(t *testing.T) {
	as := catActors()
	school := []string{"root", "school"}
	personal := CatalogueItem{Scope: "personal", OwnerID: "own", Status: "draft"}
	personalApproved := CatalogueItem{Scope: "personal", OwnerID: "own", Status: "approved", Approved: true}
	unitDraft := CatalogueItem{Scope: "unit", OwnerID: "ua", UnitPath: school, Status: "draft"}
	unitApproved := CatalogueItem{Scope: "unit", OwnerID: "ua", UnitPath: school, Status: "approved", Approved: true}
	unitRetired := CatalogueItem{Scope: "unit", OwnerID: "ua", UnitPath: school, Status: "retired", Approved: true}
	unitReview := CatalogueItem{Scope: "unit", OwnerID: "ua", UnitPath: school, Status: "review"}
	orgDraft := CatalogueItem{Scope: "org", OwnerID: "pub", Status: "draft"}
	orgApprovedNewDraft := CatalogueItem{Scope: "org", OwnerID: "pub", Status: "draft", Approved: true}
	orgReview := CatalogueItem{Scope: "org", OwnerID: "pub", Status: "review"}
	broken := CatalogueItem{Scope: "unit", OwnerID: "ua", Status: "approved", Approved: true}

	type want struct{ see, all, manage, review bool }
	cases := []struct {
		actor string
		item  CatalogueItem
		want  want
	}{
		{"owner", personal, want{true, true, true, false}},
		{"member", personal, want{false, false, false, false}},
		{"admin", personal, want{false, false, false, true}},           // reviewers do not see drafts of personal items
		{"member", personalApproved, want{false, false, false, false}}, // personal never leaks
		{"member", unitDraft, want{false, false, false, false}},
		{"member", unitApproved, want{true, false, false, false}}, // sub-unit member reads
		{"owner", unitApproved, want{true, false, false, false}},  // same unit
		{"outsider", unitApproved, want{false, false, false, false}},
		{"otheradmin", unitApproved, want{false, false, false, false}},
		{"member", unitRetired, want{false, false, false, false}},
		{"unitadmin", unitRetired, want{true, true, true, true}},
		{"unitadmin", unitDraft, want{true, true, true, true}},
		{"admin", unitDraft, want{true, true, true, true}},
		{"reviewer", unitReview, want{true, true, false, true}},
		{"reviewer", unitDraft, want{false, false, false, true}},
		{"member", unitReview, want{false, false, false, false}},
		{"owner", orgDraft, want{false, false, false, false}},
		{"publisher", orgDraft, want{true, true, true, false}},
		{"admin", orgDraft, want{true, true, true, true}},
		{"owner", orgApprovedNewDraft, want{true, false, false, false}},
		{"analyst", orgApprovedNewDraft, want{true, false, false, false}},
		{"reviewer", orgReview, want{true, true, false, true}},
		{"outsider", orgReview, want{false, false, false, false}},
		{"member", broken, want{false, false, false, false}},
	}
	for _, c := range cases {
		a := as[c.actor]
		got := want{CanSeeCatalogue(a, c.item), CatalogueSeesAll(a, c.item), CanManageCatalogue(a, c.item), CanReviewCatalogue(a, c.item)}
		if got != c.want {
			t.Errorf("%s on %+v: got %+v want %+v", c.actor, c.item, got, c.want)
		}
	}
	if CanManageCatalogue(as["owner"], CatalogueItem{Scope: "nowhere", OwnerID: "own"}) {
		t.Error("unknown scope managed")
	}
	if CanManageCatalogue(CatalogueActor{}, CatalogueItem{Scope: "personal"}) {
		t.Error("ownerless personal item managed by anonymous")
	}
	// Another publisher does not manage somebody else's org item.
	other := CatalogueActor{Actor: Actor{UserID: "pub2", Role: RolePresenter}, PublishOrg: true}
	if CanManageCatalogue(other, orgDraft) {
		t.Error("publisher manages another publisher's item")
	}
}

func TestCatalogue_SecurityUseApprovedOnly(t *testing.T) {
	as := catActors()
	draft := CatalogueItem{Scope: "personal", OwnerID: "own", Status: "draft"}
	approved := CatalogueItem{Scope: "personal", OwnerID: "own", Status: "draft", Approved: true}
	retired := CatalogueItem{Scope: "personal", OwnerID: "own", Status: "retired", Approved: true}
	if !CanUseCatalogue(as["owner"], draft, false) || CanUseCatalogue(as["owner"], draft, true) {
		t.Error("draft use")
	}
	if !CanUseCatalogue(as["owner"], approved, true) || CanUseCatalogue(as["owner"], retired, true) {
		t.Error("approved-only use")
	}
	if CanUseCatalogue(as["member"], approved, false) {
		t.Error("someone else's personal item usable")
	}
}

func TestCatalogue_ReviewPermissionGrantable(t *testing.T) {
	if !Can(RoleAdmin, PermCatalogueReview) || Can(RolePresenter, PermCatalogueReview) {
		t.Fatal("defaults")
	}
	p := NewPolicy(map[string][]string{RolePresenter: {string(PermCatalogueReview)}})
	if !p.Can(RolePresenter, PermCatalogueReview) || !IsGrantable(PermCatalogueReview) {
		t.Fatal("grant")
	}
}
