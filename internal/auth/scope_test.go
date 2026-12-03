package auth

import (
	"strings"
	"testing"
)

// Unit tree used below:
//
//	district
//	├── schoolA
//	│   └── classA1
//	└── schoolB
var (
	pDistrict = []string{"district"}
	pSchoolA  = []string{"district", "schoolA"}
	pClassA1  = []string{"district", "schoolA", "classA1"}
	pSchoolB  = []string{"district", "schoolB"}
)

// TestCanAdminUser_SecurityMatrix spells out actor kinds × target kinds ×
// account actions by hand.
func TestCanAdminUser_SecurityMatrix(t *testing.T) {
	global := Actor{UserID: "g", Role: RoleAdmin}
	schoolA := Actor{UserID: "sa", Role: RolePresenter, AdminUnits: []string{"schoolA"}}
	district := Actor{UserID: "d", Role: RoleAnalyst, AdminUnits: []string{"district"}}
	plain := Actor{UserID: "p", Role: RolePresenter}
	analystNoUnits := Actor{UserID: "an", Role: RoleAnalyst}

	targets := map[string]UserTarget{
		"presenter in schoolA":      {ID: "t1", Role: RolePresenter, UnitPath: pSchoolA},
		"analyst in classA1":        {ID: "t2", Role: RoleAnalyst, UnitPath: pClassA1},
		"presenter in schoolB":      {ID: "t3", Role: RolePresenter, UnitPath: pSchoolB},
		"admin in schoolA":          {ID: "t4", Role: RoleAdmin, UnitPath: pSchoolA},
		"presenter without unit":    {ID: "t5", Role: RolePresenter},
		"district admin in schoolA": {ID: "t6", Role: RolePresenter, UnitPath: pSchoolA, AdminPaths: [][]string{pDistrict}},
		"class admin in schoolA":    {ID: "t7", Role: RolePresenter, UnitPath: pSchoolA, AdminPaths: [][]string{pClassA1}},
		"self (schoolA admin)":      {ID: "sa", Role: RolePresenter, UnitPath: pSchoolA, AdminPaths: [][]string{pSchoolA}},
		"empty id":                  {Role: RolePresenter, UnitPath: pSchoolA},
	}
	delegated := "view update reset_mfa invite set_role set_unit"
	all := delegated + " password delete"
	cases := []struct {
		actor  string
		a      Actor
		target string
		allow  string
	}{
		{"global", global, "presenter in schoolA", all},
		{"global", global, "presenter in schoolB", all},
		{"global", global, "admin in schoolA", all},
		{"global", global, "presenter without unit", all},
		{"global", global, "district admin in schoolA", all},
		{"schoolA", schoolA, "presenter in schoolA", delegated},
		{"schoolA", schoolA, "analyst in classA1", delegated},
		{"schoolA", schoolA, "presenter in schoolB", ""},
		{"schoolA", schoolA, "admin in schoolA", ""},
		{"schoolA", schoolA, "presenter without unit", ""},
		{"schoolA", schoolA, "district admin in schoolA", ""},
		{"schoolA", schoolA, "class admin in schoolA", delegated},
		{"schoolA", schoolA, "self (schoolA admin)", ""},
		{"schoolA", schoolA, "empty id", ""},
		{"district", district, "presenter in schoolA", delegated},
		{"district", district, "presenter in schoolB", delegated},
		{"district", district, "analyst in classA1", delegated},
		{"district", district, "admin in schoolA", ""},
		{"district", district, "district admin in schoolA", delegated},
		{"district", district, "presenter without unit", ""},
		{"plain presenter", plain, "presenter in schoolA", ""},
		{"analyst without units", analystNoUnits, "analyst in classA1", ""},
	}
	for _, tc := range cases {
		tg := targets[tc.target]
		for _, act := range AllUserActions {
			want := strings.Contains(" "+tc.allow+" ", " "+act.String()+" ")
			if got := AllowedUserAction(tc.a, tg, act); got != want {
				t.Errorf("%s → %s / %s: got %v want %v", tc.actor, tc.target, act, got, want)
			}
		}
		if got, want := CanAdminUser(tc.a, tg), tc.allow != ""; got != want {
			t.Errorf("%s → %s: CanAdminUser %v want %v", tc.actor, tc.target, got, want)
		}
	}
	if UserAction(99).String() != "unknown" {
		t.Fatal("unknown action name")
	}
}

func TestCanAssignRole_Security(t *testing.T) {
	global := Actor{UserID: "g", Role: RoleAdmin}
	unit := Actor{UserID: "u", Role: RolePresenter, AdminUnits: []string{"x"}}
	plain := Actor{UserID: "p", Role: RolePresenter}
	for _, tc := range []struct {
		a    Actor
		role string
		want bool
	}{
		{global, RoleAdmin, true}, {global, RolePresenter, true}, {global, RoleAnalyst, true}, {global, "root", false},
		{unit, RoleAdmin, false}, {unit, RolePresenter, true}, {unit, RoleAnalyst, true}, {unit, "", false},
		{plain, RolePresenter, false}, {plain, RoleAnalyst, false},
	} {
		if got := CanAssignRole(tc.a, tc.role); got != tc.want {
			t.Errorf("%+v %q: %v", tc.a, tc.role, got)
		}
	}
	if got := strings.Join(AssignableRoles(unit), ","); got != "presenter,analyst" {
		t.Fatal(got)
	}
	if got := strings.Join(AssignableRoles(global), ","); got != "admin,presenter,analyst" {
		t.Fatal(got)
	}
	if AssignableRoles(plain) != nil {
		t.Fatal("plain users assign nothing")
	}
}

func TestScope_Logic(t *testing.T) {
	global := Actor{Role: RoleAdmin}
	unit := Actor{UserID: "u", Role: RoleAnalyst, AdminUnits: []string{"schoolA"}}
	plain := Actor{UserID: "p", Role: RolePresenter}
	if !global.InScope(nil) || !global.Administers() || global.Delegated() {
		t.Fatal("global admin covers everything")
	}
	if unit.InScope(nil) || unit.InScope(pSchoolB) || unit.InScope(pDistrict) || !unit.InScope(pClassA1) || !unit.Delegated() {
		t.Fatal("unit scope")
	}
	if plain.Administers() || plain.InScope(pSchoolA) {
		t.Fatal("plain user administers nothing")
	}
	// An empty id never matches (corrupt paths).
	if (Actor{Role: RolePresenter, AdminUnits: []string{""}}).InScope([]string{""}) {
		t.Fatal("empty unit id matched")
	}
	if !CanManageGroupsIn(global, nil) || CanManageGroupsIn(unit, nil) || !CanManageGroupsIn(unit, pClassA1) ||
		CanManageGroupsIn(unit, pSchoolB) || CanManageGroupsIn(plain, pSchoolA) {
		t.Fatal("group management scope")
	}
	if !CanManageUnits(global) || CanManageUnits(unit) || CanManageUnits(plain) {
		t.Fatal("only global admins shape the tree")
	}
}

func TestStrongestShare_Logic(t *testing.T) {
	for _, tc := range []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{""}, ""},
		{[]string{"bogus", "owner"}, ""},
		{[]string{ShareViewer}, ShareViewer},
		{[]string{ShareViewer, ShareCoOwner, ShareEditor}, ShareCoOwner},
		{[]string{ShareEditor, "", ShareViewer}, ShareEditor},
	} {
		if got := StrongestShare(tc.in...); got != tc.want {
			t.Errorf("%v: %q", tc.in, got)
		}
	}
}

func TestPseudonym_Determinism(t *testing.T) {
	s := NewSigner([]byte("0123456789abcdef0123456789abcdef"), "participant-pseudonym")
	a1, a2 := s.Pseudonym("pres1", "iss|alice"), s.Pseudonym("pres1", "iss|alice")
	if a1 != a2 || len(a1) != 16 {
		t.Fatalf("not stable: %q %q", a1, a2)
	}
	if s.Pseudonym("pres2", "iss|alice") == a1 || s.Pseudonym("pres1", "iss|bob") == a1 {
		t.Fatal("pseudonyms must differ across presentations and people")
	}
	// Parts are separated, so shifting characters between them changes it.
	if s.Pseudonym("pres1i", "ss|alice") == a1 {
		t.Fatal("ambiguous concatenation")
	}
	other := NewSigner([]byte("another secret, 32 bytes long!!!"), "participant-pseudonym")
	if other.Pseudonym("pres1", "iss|alice") == a1 {
		t.Fatal("pseudonym must depend on the secret")
	}
	for _, c := range a1 {
		if !strings.ContainsRune("abcdefghijkmnpqrstuvwxyz23456789", c) {
			t.Fatalf("unexpected character %q", c)
		}
	}
}

func TestParticipantAllowed_Logic(t *testing.T) {
	id := func(email string, verified bool, groups ...string) *ParticipantIdentity {
		return &ParticipantIdentity{Subject: "i|s", Email: email, EmailVerified: verified, Groups: groups}
	}
	for _, tc := range []struct {
		name    string
		id      *ParticipantIdentity
		domains []string
		groups  []string
		want    bool
	}{
		{"no policy", id("", false), nil, nil, true},
		{"domain match", id("a@school.se", true), []string{"school.se"}, nil, true},
		{"domain case", id("a@school.se", true), []string{"School.SE"}, nil, true},
		{"domain mismatch", id("a@evil.se", true), []string{"school.se"}, nil, false},
		{"subdomain is not the domain", id("a@x.school.se", true), []string{"school.se"}, nil, false},
		{"suffix trick", id("a@evilschool.se", true), []string{"school.se"}, nil, false},
		{"unverified e-mail", id("a@school.se", false), []string{"school.se"}, nil, false},
		{"no e-mail", id("", true), []string{"school.se"}, nil, false},
		{"group match", id("", true, "x", "exam-7b"), nil, []string{"exam-7b"}, true},
		{"group mismatch", id("", true, "x"), nil, []string{"exam-7b"}, false},
		{"both ok", id("a@school.se", true, "g"), []string{"school.se"}, []string{"g"}, true},
		{"both, group missing", id("a@school.se", true), []string{"school.se"}, []string{"g"}, false},
	} {
		if got := ParticipantAllowed(tc.id, tc.domains, tc.groups); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
	for in, want := range map[string]string{"a@B.se": "b.se", "nobody": "", "@x": "", "x@": "", "a@b@c.se": "c.se"} {
		if got := EmailDomain(in); got != want {
			t.Errorf("EmailDomain(%q) = %q", in, got)
		}
	}
}

func TestParticipantIdentity_Unexpected(t *testing.T) {
	id := participantIdentity("https://idp", "42", map[string]any{"email": " A@School.SE ", "email_verified": false,
		"groups": []any{"g1", 7, "g2"}}, "groups")
	if id.Subject != "https://idp|42" || id.Email != "a@school.se" || id.EmailVerified || strings.Join(id.Groups, ",") != "g1,g2" {
		t.Fatalf("%+v", id)
	}
	id = participantIdentity("i", "s", map[string]any{"email": 5, "groups": "solo"}, "")
	if id.Email != "" || !id.EmailVerified || id.Groups != nil {
		t.Fatalf("%+v", id)
	}
}
