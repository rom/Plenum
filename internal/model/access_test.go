package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAccess_DefaultOpen(t *testing.T) {
	var s Settings
	if err := NormalizeSettings(&s); err != nil {
		t.Fatal(err)
	}
	if s.ParticipantAccess != "" || s.AccessSSORequired() {
		t.Fatalf("default must be open: %q", s.ParticipantAccess)
	}
	// Open is stored as "" and omitted, so existing documents are unchanged.
	b, _ := json.Marshal(s)
	if strings.Contains(string(b), "participant_access") || strings.Contains(string(b), "access_") {
		t.Fatal(string(b))
	}
	s = Settings{ParticipantAccess: " open ", AccessDomains: []string{"x.se"}, AccessGroups: []string{"g"}}
	if err := NormalizeSettings(&s); err != nil || s.ParticipantAccess != "" || s.AccessDomains != nil || s.AccessGroups != nil {
		t.Fatalf("open drops the policy: %+v %v", s, err)
	}
}

func TestAccess_SSONormalizes(t *testing.T) {
	s := Settings{ParticipantAccess: "sso", AccessDomains: []string{" @School.SE ", "school.se", "", "elev.kommun.se"},
		AccessGroups: []string{" Klass 7B ", "Klass 7B", "​exam"}}
	if err := NormalizeSettings(&s); err != nil {
		t.Fatal(err)
	}
	if !s.AccessSSORequired() || strings.Join(s.AccessDomains, ",") != "school.se,elev.kommun.se" ||
		strings.Join(s.AccessGroups, "|") != "Klass 7B|exam" {
		t.Fatalf("%+v", s)
	}
}

func TestAccess_Unexpected(t *testing.T) {
	for _, s := range []Settings{
		{ParticipantAccess: "password"},
		{ParticipantAccess: "SSO "}, // case matters: values are tokens
		{ParticipantAccess: "sso", AccessDomains: []string{"not a domain"}},
		{ParticipantAccess: "sso", AccessDomains: []string{"localhost"}},
		{ParticipantAccess: "sso", AccessDomains: []string{"a@b.se"}},
		{ParticipantAccess: "sso", AccessDomains: []string{"-x.se"}},
		{ParticipantAccess: "sso", AccessDomains: []string{"x.se/path"}},
	} {
		cp := s
		if err := NormalizeSettings(&cp); err == nil {
			t.Errorf("accepted %+v", s)
		}
	}
}

func TestAccess_Boundary(t *testing.T) {
	doms := make([]string, MaxAccessDomains+1)
	groups := make([]string, MaxAccessGroups+1)
	for i := range doms {
		doms[i] = "d" + string(rune('a'+i)) + ".se"
		groups[i] = "g" + string(rune('a'+i))
	}
	s := Settings{ParticipantAccess: "sso", AccessDomains: doms[:MaxAccessDomains], AccessGroups: groups[:MaxAccessGroups]}
	if err := NormalizeSettings(&s); err != nil {
		t.Fatal(err)
	}
	if err := NormalizeSettings(&Settings{ParticipantAccess: "sso", AccessDomains: doms}); err == nil {
		t.Fatal("too many domains")
	}
	if err := NormalizeSettings(&Settings{ParticipantAccess: "sso", AccessGroups: groups}); err == nil {
		t.Fatal("too many groups")
	}
	long := Settings{ParticipantAccess: "sso", AccessGroups: []string{strings.Repeat("å", MaxAccessGroup+5)}}
	if err := NormalizeSettings(&long); err != nil || len([]rune(long.AccessGroups[0])) != MaxAccessGroup {
		t.Fatalf("group names are truncated: %v", err)
	}
	if err := NormalizeSettings(&Settings{ParticipantAccess: "sso", AccessDomains: []string{strings.Repeat("a", 250) + ".se"}}); err == nil {
		t.Fatal("over-long domain")
	}
}

func TestAccess_LTI(t *testing.T) {
	s := Settings{ParticipantAccess: "lti", AccessDomains: []string{"x.se"}, AccessGroups: []string{"g"}}
	if err := NormalizeSettings(&s); err != nil {
		t.Fatal(err)
	}
	if !s.AccessLTIRequired() || s.AccessSSORequired() || s.AccessDomains != nil || s.AccessGroups != nil {
		t.Fatalf("%+v", s)
	}
}
