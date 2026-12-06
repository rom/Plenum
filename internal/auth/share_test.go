package auth

import (
	"strings"
	"testing"
)

// TestAllowed_Matrix spells out the full decision table by hand (not by
// calling the implementation) for every role × relation × action.
func TestAllowed_Matrix(t *testing.T) {
	all := "read write present results delete share moderate share_results moderate_replies followup navigate cohost"
	cases := []struct {
		name  string
		sub   Subject
		allow string
	}{
		{"admin owner", Subject{RoleAdmin, "a", "a", "", false, 0}, all},
		{"admin unrelated", Subject{RoleAdmin, "a", "o", "", false, 0}, all},
		{"admin viewer grant", Subject{RoleAdmin, "a", "o", ShareViewer, false, 0}, all},
		{"presenter owner", Subject{RolePresenter, "u", "u", "", false, 0}, all},
		{"presenter unrelated", Subject{RolePresenter, "u", "o", "", false, 0}, ""},
		{"presenter viewer", Subject{RolePresenter, "u", "o", ShareViewer, false, 0}, "read results"},
		{"presenter moderator", Subject{RolePresenter, "u", "o", ShareModerator, false, 0}, "read results moderate cohost"},
		{"presenter editor", Subject{RolePresenter, "u", "o", ShareEditor, false, 0}, "read write present results moderate share_results moderate_replies followup navigate cohost"},
		{"presenter co-owner", Subject{RolePresenter, "u", "o", ShareCoOwner, false, 0}, all},
		{"presenter bogus share", Subject{RolePresenter, "u", "o", "owner", false, 0}, ""},
		{"analyst owner", Subject{RoleAnalyst, "u", "u", "", false, 0}, "read results share_results"},
		{"analyst unrelated", Subject{RoleAnalyst, "u", "o", "", false, 0}, "read results share_results"},
		{"analyst editor (capped)", Subject{RoleAnalyst, "u", "o", ShareEditor, false, 0}, "read results share_results"},
		{"analyst co-owner (capped)", Subject{RoleAnalyst, "u", "o", ShareCoOwner, false, 0}, "read results share_results"},
		{"unknown role with grant", Subject{"root", "u", "o", ShareCoOwner, false, 0}, ""},
		{"anonymous", Subject{RolePresenter, "", "", ShareCoOwner, false, 0}, ""},
		{"anonymous vs ownerless", Subject{RolePresenter, "", "o", "", false, 0}, ""},
		{"presenter unit admin", Subject{RolePresenter, "u", "o", "", true, 0}, "read results"},
		{"presenter unit admin + editor", Subject{RolePresenter, "u", "o", ShareEditor, true, 0}, "read write present results moderate share_results moderate_replies followup navigate cohost"},
		{"analyst moderator (capped)", Subject{RoleAnalyst, "u", "o", ShareModerator, false, 0}, "read results share_results"},
		{"presenter unit admin + moderator", Subject{RolePresenter, "u", "o", ShareModerator, true, 0}, "read results moderate cohost"},
		{"presenter co-host, no capabilities", Subject{RolePresenter, "u", "o", ShareCoHost, false, 0}, "read results cohost"},
		{"presenter co-host, replies", Subject{RolePresenter, "u", "o", ShareCoHost, false, ParseCaps("replies")}, "read results cohost moderate_replies"},
		{"presenter co-host, Q&A", Subject{RolePresenter, "u", "o", ShareCoHost, false, ParseCaps("qa")}, "read results cohost moderate"},
		{"presenter co-host, follow-up", Subject{RolePresenter, "u", "o", ShareCoHost, false, ParseCaps("followup")}, "read results cohost followup"},
		{"presenter co-host, slides", Subject{RolePresenter, "u", "o", ShareCoHost, false, ParseCaps("slides")}, "read results cohost navigate"},
		{"presenter co-host, all", Subject{RolePresenter, "u", "o", ShareCoHost, false, ParseCaps("replies,qa,followup,slides")}, "read results cohost moderate moderate_replies followup navigate"},
		{"presenter co-host + editor group", Subject{RolePresenter, "u", "o", ShareEditor, false, ParseCaps("qa")}, "read write present results moderate share_results moderate_replies followup navigate cohost"},
		{"presenter co-host + moderator group", Subject{RolePresenter, "u", "o", ShareModerator, false, ParseCaps("slides")}, "read results moderate cohost navigate"},
		{"analyst co-host (capped)", Subject{RoleAnalyst, "u", "o", ShareCoHost, false, ParseCaps("replies,qa,followup,slides")}, "read results share_results"},
		{"caps without a grant", Subject{RolePresenter, "u", "o", "", false, ParseCaps("qa")}, ""},
		{"analyst unit admin", Subject{RoleAnalyst, "u", "o", "", true, 0}, "read results share_results"},
		{"unknown role unit admin", Subject{"root", "u", "o", "", true, 0}, ""},
		{"anonymous unit scope", Subject{RolePresenter, "", "o", "", true, 0}, ""},
	}
	for _, tc := range cases {
		for _, a := range AllActions {
			want := strings.Contains(" "+tc.allow+" ", " "+a.String()+" ")
			if got := Allowed(tc.sub, a); got != want {
				t.Errorf("%s / %s: got %v want %v", tc.name, a, got, want)
			}
		}
		if Allowed(tc.sub, Action(99)) {
			t.Errorf("%s: unknown action allowed", tc.name)
		}
	}
	if Action(99).String() != "unknown" {
		t.Fatal("action name")
	}
}

func TestCanOnPresentation_IgnoresShares(t *testing.T) {
	if CanOnPresentation(RolePresenter, "u", "o", ActRead) || !CanOnPresentation(RolePresenter, "u", "u", ActDelete) {
		t.Fatal("legacy owner check broken")
	}
}

func TestShareRoles(t *testing.T) {
	for _, r := range ShareRoles {
		if !ValidShareRole(r) {
			t.Fatal(r)
		}
	}
	for _, r := range []string{"", "owner", "Viewer", "co_owner", "admin"} {
		if ValidShareRole(r) {
			t.Fatalf("%q accepted", r)
		}
	}
	fits := map[[2]string]bool{
		{RolePresenter, ShareViewer}: true, {RolePresenter, ShareEditor}: true, {RolePresenter, ShareCoOwner}: true,
		{RoleAnalyst, ShareViewer}: true, {RoleAnalyst, ShareEditor}: false, {RoleAnalyst, ShareModerator}: false, {RolePresenter, ShareModerator}: true, {RoleAnalyst, ShareCoOwner}: false,
		{RoleAdmin, ShareCoOwner}: true, {"nobody", ShareViewer}: false, {RolePresenter, "bogus"}: false,
	}
	for k, want := range fits {
		if ShareRoleFits(k[0], k[1]) != want {
			t.Errorf("%v: want %v", k, want)
		}
	}
}

func TestOneTimeToken(t *testing.T) {
	tok, sel, hash := NewOneTimeToken()
	s, v, ok := SplitOneTimeToken(tok)
	if !ok || s != sel || !VerifierMatches(hash, v) {
		t.Fatal("round trip failed")
	}
	if VerifierMatches(hash, v[:42]+"A") && v[42] != 'A' {
		t.Fatal("tampered verifier accepted")
	}
	if VerifierMatches("", v) || VerifierMatches(hash[:10], v) {
		t.Fatal("bad stored hash accepted")
	}
	tok2, sel2, _ := NewOneTimeToken()
	if tok2 == tok || sel2 == sel {
		t.Fatal("tokens repeat")
	}
	for _, bad := range []string{"", ".", sel, sel + ".", "." + v, sel + "." + v + ".x", sel + "!" + v,
		strings.Repeat("a", 15) + "." + v, sel + "." + v[:42], sel + "." + v + "a",
		"aaaaaaaaaaaaaaa=." + v, sel + "." + strings.Repeat("ä", 21) + "a", "' OR 1=1 --....." + "." + v} {
		if _, _, ok := SplitOneTimeToken(bad); ok {
			t.Errorf("accepted malformed %q", bad)
		}
	}
}

// TestShareRoles_Monotonic: every share role can do everything the roles
// before it can, so StrongestShare never takes an action away.
func TestShareRoles_Monotonic(t *testing.T) {
	for i := 1; i < len(ShareRoles); i++ {
		for a := range shareActions[ShareRoles[i-1]] {
			if !shareActions[ShareRoles[i]][a] {
				t.Errorf("%s lacks %s of %s", ShareRoles[i], a, ShareRoles[i-1])
			}
		}
	}
	if StrongestShare(ShareViewer, ShareModerator) != ShareModerator || StrongestShare(ShareModerator, ShareEditor) != ShareEditor {
		t.Fatal("moderator rank")
	}
}

// TestModerator_Security: a moderator grant never allows editing,
// presenting, deleting or sharing.
func TestModerator_Security(t *testing.T) {
	sub := Subject{Role: RolePresenter, UserID: "u", OwnerID: "o", Share: ShareModerator}
	for _, a := range []Action{ActWrite, ActPresent, ActDelete, ActShare} {
		if Allowed(sub, a) {
			t.Errorf("moderator may %s", a)
		}
	}
	if !Allowed(sub, ActModerate) || Allowed(Subject{Role: RolePresenter, UserID: "u", OwnerID: "o", Share: ShareViewer}, ActModerate) {
		t.Fatal("moderate action")
	}
}

func TestCohostCaps(t *testing.T) {
	c, err := MakeCaps([]string{CapSlides, CapReplies})
	if err != nil || c.String() != "replies,slides" || !c.Has(CapSlides) || c.Has(CapQA) || c.Has("bogus") {
		t.Fatalf("%v %q", err, c)
	}
	if ParseCaps(c.String()) != c || ParseCaps("") != 0 || ParseCaps("qa, future,qa") != ParseCaps("qa") {
		t.Fatal("parse")
	}
	for _, bad := range [][]string{{"admin"}, {CapQA, CapQA}, {""}} {
		if _, err := MakeCaps(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	if n := Caps(0).Names(); n == nil || len(n) != 0 {
		t.Fatal("names of none")
	}
	if d, _ := MakeCaps(DefaultCohostCaps); d.Has(CapSlides) || !d.Has(CapReplies) || !d.Has(CapQA) || !d.Has(CapFollowUp) {
		t.Fatal("slide control must be off by default")
	}
	if !ValidGroupShareRole(ShareEditor) || ValidGroupShareRole(ShareCoHost) || ValidGroupShareRole("bogus") {
		t.Fatal("group roles")
	}
	if !ShareRoleFits(RolePresenter, ShareCoHost) || ShareRoleFits(RoleAnalyst, ShareCoHost) {
		t.Fatal("co-host needs a role that may present")
	}
}

// TestCohostFor: the console's panels for each kind of caller. A co-host
// never gets write, present, delete or share from a capability, and only
// the follow-up capability lets someone without write access insert.
func TestCohostFor(t *testing.T) {
	all := CohostView{true, true, true, true}
	cases := []struct {
		name string
		sub  Subject
		want CohostView
	}{
		{"owner", Subject{Role: RolePresenter, UserID: "o", OwnerID: "o"}, all},
		{"editor", Subject{Role: RolePresenter, UserID: "u", OwnerID: "o", Share: ShareEditor}, all},
		{"moderator", Subject{Role: RolePresenter, UserID: "u", OwnerID: "o", Share: ShareModerator}, CohostView{QA: true}},
		{"viewer", Subject{Role: RolePresenter, UserID: "u", OwnerID: "o", Share: ShareViewer}, CohostView{}},
		{"co-host replies", Subject{Role: RolePresenter, UserID: "u", OwnerID: "o", Share: ShareCoHost, Caps: ParseCaps("replies")}, CohostView{Replies: true}},
		{"co-host follow-up", Subject{Role: RolePresenter, UserID: "u", OwnerID: "o", Share: ShareCoHost, Caps: ParseCaps("followup")}, CohostView{FollowUp: true}},
		{"co-host all", Subject{Role: RolePresenter, UserID: "u", OwnerID: "o", Share: ShareCoHost, Caps: ParseCaps("replies,qa,followup,slides")}, all},
		{"analyst co-host", Subject{Role: RoleAnalyst, UserID: "u", OwnerID: "o", Share: ShareCoHost, Caps: ParseCaps("replies,qa,followup,slides")}, CohostView{}},
	}
	for _, tc := range cases {
		got := CohostFor(tc.sub)
		if got != tc.want {
			t.Errorf("%s: got %+v want %+v", tc.name, got, tc.want)
		}
		if got.Any() != (tc.want != CohostView{}) {
			t.Errorf("%s: any", tc.name)
		}
		if tc.sub.Share == ShareCoHost && tc.sub.Role == RolePresenter {
			for _, a := range []Action{ActWrite, ActPresent, ActDelete, ActShare, ActShareResults} {
				if Allowed(tc.sub, a) {
					t.Errorf("%s may %s", tc.name, a)
				}
			}
		}
	}
}
