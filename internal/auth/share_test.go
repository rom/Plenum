package auth

import (
	"strings"
	"testing"
)

// TestAllowed_Matrix spells out the full decision table by hand (not by
// calling the implementation) for every role × relation × action.
func TestAllowed_Matrix(t *testing.T) {
	all := "read write present results delete share moderate share_results"
	cases := []struct {
		name  string
		sub   Subject
		allow string
	}{
		{"admin owner", Subject{RoleAdmin, "a", "a", "", false}, all},
		{"admin unrelated", Subject{RoleAdmin, "a", "o", "", false}, all},
		{"admin viewer grant", Subject{RoleAdmin, "a", "o", ShareViewer, false}, all},
		{"presenter owner", Subject{RolePresenter, "u", "u", "", false}, all},
		{"presenter unrelated", Subject{RolePresenter, "u", "o", "", false}, ""},
		{"presenter viewer", Subject{RolePresenter, "u", "o", ShareViewer, false}, "read results"},
		{"presenter moderator", Subject{RolePresenter, "u", "o", ShareModerator, false}, "read results moderate"},
		{"presenter editor", Subject{RolePresenter, "u", "o", ShareEditor, false}, "read write present results moderate share_results"},
		{"presenter co-owner", Subject{RolePresenter, "u", "o", ShareCoOwner, false}, all},
		{"presenter bogus share", Subject{RolePresenter, "u", "o", "owner", false}, ""},
		{"analyst owner", Subject{RoleAnalyst, "u", "u", "", false}, "read results share_results"},
		{"analyst unrelated", Subject{RoleAnalyst, "u", "o", "", false}, "read results share_results"},
		{"analyst editor (capped)", Subject{RoleAnalyst, "u", "o", ShareEditor, false}, "read results share_results"},
		{"analyst co-owner (capped)", Subject{RoleAnalyst, "u", "o", ShareCoOwner, false}, "read results share_results"},
		{"unknown role with grant", Subject{"root", "u", "o", ShareCoOwner, false}, ""},
		{"anonymous", Subject{RolePresenter, "", "", ShareCoOwner, false}, ""},
		{"anonymous vs ownerless", Subject{RolePresenter, "", "o", "", false}, ""},
		{"presenter unit admin", Subject{RolePresenter, "u", "o", "", true}, "read results"},
		{"presenter unit admin + editor", Subject{RolePresenter, "u", "o", ShareEditor, true}, "read write present results moderate share_results"},
		{"analyst moderator (capped)", Subject{RoleAnalyst, "u", "o", ShareModerator, false}, "read results share_results"},
		{"presenter unit admin + moderator", Subject{RolePresenter, "u", "o", ShareModerator, true}, "read results moderate"},
		{"analyst unit admin", Subject{RoleAnalyst, "u", "o", "", true}, "read results share_results"},
		{"unknown role unit admin", Subject{"root", "u", "o", "", true}, ""},
		{"anonymous unit scope", Subject{RolePresenter, "", "o", "", true}, ""},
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
