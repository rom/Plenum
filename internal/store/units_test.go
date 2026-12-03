package store

import (
	"errors"
	"sort"
	"strings"
	"testing"
)

func TestUnits_Logic(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		root, child := &Unit{ID: "u-root", Name: "District"}, &Unit{ID: "u-child", ParentID: "u-root", Name: "Åby skola"}
		for _, u := range []*Unit{root, child} {
			if err := s.CreateUnit(ctx, u); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.CreateUnit(ctx, &Unit{ID: "u-root", Name: "dup"}); !errors.Is(err, ErrConflict) {
			t.Fatal("duplicate id", err)
		}
		list, err := s.ListUnits(ctx)
		if err != nil || len(list) != 2 || list[0].Name != "District" || list[1].ParentID != "u-root" || list[0].CreatedAt == 0 {
			t.Fatalf("%+v %v", list, err)
		}
		child.Name = "Åby skola 2"
		if err := s.UpdateUnit(ctx, child); err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateUnit(ctx, &Unit{ID: "nope", Name: "x"}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if n, _ := s.CountUnits(ctx); n != 2 {
			t.Fatal(n)
		}

		u := newUser("ann@x.se", "presenter")
		if err := s.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		if home, err := s.UserUnit(ctx, u.ID); err != nil || home != "" {
			t.Fatal(home, err)
		}
		if err := s.SetUserUnit(ctx, u.ID, "u-child"); err != nil {
			t.Fatal(err)
		}
		if err := s.SetUserUnit(ctx, u.ID, "u-child"); err != nil {
			t.Fatal("setting the same unit twice", err)
		}
		if home, _ := s.UserUnit(ctx, u.ID); home != "u-child" {
			t.Fatal(home)
		}
		if m, _ := s.UserUnits(ctx); m[u.ID] != "u-child" || len(m) != 1 {
			t.Fatal(m)
		}
		// Non-empty units cannot be deleted.
		if err := s.DeleteUnit(ctx, "u-root"); !errors.Is(err, ErrNotEmpty) {
			t.Fatal("parent with children", err)
		}
		if err := s.DeleteUnit(ctx, "u-child"); !errors.Is(err, ErrNotEmpty) {
			t.Fatal("unit with members", err)
		}
		if err := s.SetUserUnit(ctx, u.ID, ""); err != nil {
			t.Fatal(err)
		}
		if err := s.AddUnitAdmin(ctx, &UnitAdmin{UserID: u.ID, UnitID: "u-child", GrantedBy: "x"}); err != nil {
			t.Fatal(err)
		}
		if err := s.AddUnitAdmin(ctx, &UnitAdmin{UserID: u.ID, UnitID: "u-child"}); !errors.Is(err, ErrConflict) {
			t.Fatal("duplicate assignment", err)
		}
		if err := s.DeleteUnit(ctx, "u-child"); !errors.Is(err, ErrNotEmpty) {
			t.Fatal("unit with admins", err)
		}
		admins, err := s.ListUnitAdmins(ctx)
		if err != nil || len(admins) != 1 || admins[0].Email != "ann@x.se" || admins[0].GrantedBy != "x" {
			t.Fatalf("%+v %v", admins, err)
		}
		if units, _ := s.AdminUnitsOf(ctx, u.ID); strings.Join(units, ",") != "u-child" {
			t.Fatal(units)
		}
		if n, _ := s.CountUnitAdmins(ctx); n != 1 {
			t.Fatal(n)
		}
		if err := s.RemoveUnitAdmin(ctx, u.ID, "u-child"); err != nil {
			t.Fatal(err)
		}
		if err := s.RemoveUnitAdmin(ctx, u.ID, "u-child"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		g := &Group{ID: "g1", UnitID: "u-child", Name: "Teachers"}
		if err := s.CreateGroup(ctx, g); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteUnit(ctx, "u-child"); !errors.Is(err, ErrNotEmpty) {
			t.Fatal("unit with groups", err)
		}
		if err := s.DeleteGroup(ctx, "g1"); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteUnit(ctx, "u-child"); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteUnit(ctx, "u-child"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}

func TestGroups_Logic(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner, ann, bo := newUser("owner@x.se", "presenter"), newUser("ann@x.se", "presenter"), newUser("bo@x.se", "analyst")
		for _, u := range []*User{owner, ann, bo} {
			if err := s.CreateUser(ctx, u); err != nil {
				t.Fatal(err)
			}
		}
		g1, g2 := &Group{ID: "g1", Name: "Matte-lärare"}, &Group{ID: "g2", UnitID: "u1", Name: "Svenska 100%"}
		for _, g := range []*Group{g1, g2} {
			if err := s.CreateGroup(ctx, g); err != nil {
				t.Fatal(err)
			}
		}
		for _, uid := range []string{ann.ID, bo.ID, ann.ID} {
			if err := s.AddGroupMember(ctx, "g1", uid); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.AddGroupMember(ctx, "g2", ann.ID); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetGroup(ctx, "g1")
		if err != nil || got.Members != 2 || got.Name != "Matte-lärare" {
			t.Fatalf("%+v %v", got, err)
		}
		if _, err := s.GetGroup(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		g1.Name, g1.UnitID = "Mathematics", "u1"
		if err := s.UpdateGroup(ctx, g1); err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateGroup(ctx, &Group{ID: "nope"}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		list, _ := s.ListGroups(ctx)
		if len(list) != 2 || list[0].Name != "Mathematics" || list[0].UnitID != "u1" {
			t.Fatalf("%+v", list)
		}
		if n, _ := s.CountGroups(ctx); n != 2 {
			t.Fatal(n)
		}
		mem, _ := s.ListGroupMembers(ctx, "g1")
		if len(mem) != 2 || mem[0].Email != "ann@x.se" || mem[1].Email != "bo@x.se" {
			t.Fatalf("%+v", mem)
		}
		gs, _ := s.GroupsOfUser(ctx, ann.ID)
		sort.Strings(gs)
		if strings.Join(gs, ",") != "g1,g2" {
			t.Fatal(gs)
		}
		// LIKE wildcards in the query are literal.
		if r, _ := s.SearchGroups(ctx, "100%", 10); len(r) != 1 || r[0].ID != "g2" {
			t.Fatalf("%+v", r)
		}
		if r, _ := s.SearchGroups(ctx, "_", 10); len(r) != 0 {
			t.Fatalf("underscore is not a wildcard: %+v", r)
		}
		if r, _ := s.SearchGroups(ctx, "MATH", 10); len(r) != 1 {
			t.Fatalf("case-insensitive: %+v", r)
		}

		p := samplePres(owner.ID)
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		prev, err := s.PutGroupGrant(ctx, &GroupGrant{PresentationID: p.ID, GroupID: "g1", Role: "viewer", GrantedBy: owner.ID})
		if err != nil || prev != "" {
			t.Fatal(prev, err)
		}
		prev, err = s.PutGroupGrant(ctx, &GroupGrant{PresentationID: p.ID, GroupID: "g1", Role: "editor", GrantedBy: owner.ID})
		if err != nil || prev != "viewer" {
			t.Fatal(prev, err)
		}
		if _, err := s.PutGroupGrant(ctx, &GroupGrant{PresentationID: p.ID, GroupID: "g2", Role: "co-owner", GrantedBy: owner.ID}); err != nil {
			t.Fatal(err)
		}
		if r, _ := s.GetGroupGrantRole(ctx, p.ID, "g1"); r != "editor" {
			t.Fatal(r)
		}
		if _, err := s.GetGroupGrantRole(ctx, p.ID, "zz"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		roles, _ := s.GroupGrantRoles(ctx, p.ID, ann.ID)
		sort.Strings(roles)
		if strings.Join(roles, ",") != "co-owner,editor" {
			t.Fatal(roles)
		}
		if gl, _ := s.ListGroupGrants(ctx, p.ID); len(gl) != 2 || gl[0].Name != "Mathematics" || gl[0].Members != 2 {
			t.Fatalf("%+v", gl)
		}
		if n, _ := s.CountGroupGrants(ctx, p.ID); n != 2 {
			t.Fatal(n)
		}
		shared, err := s.ListSharedViaGroups(ctx, ann.ID)
		if err != nil || len(shared) != 2 || shared[0].OwnerEmail != "owner@x.se" {
			t.Fatalf("%+v %v", shared, err)
		}
		if own, _ := s.ListSharedViaGroups(ctx, owner.ID); len(own) != 0 {
			t.Fatal("owner sees own presentation as shared")
		}
		byOwner, err := s.ListPresentationsByOwners(ctx, []string{owner.ID, "nobody"})
		if err != nil || len(byOwner) != 1 || byOwner[0].OwnerEmail != "owner@x.se" {
			t.Fatalf("%+v %v", byOwner, err)
		}
		if none, _ := s.ListPresentationsByOwners(ctx, nil); len(none) != 0 {
			t.Fatal(none)
		}
		if err := s.DeleteGroupGrant(ctx, p.ID, "g2"); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteGroupGrant(ctx, p.ID, "g2"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := s.RemoveGroupMember(ctx, "g1", bo.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.RemoveGroupMember(ctx, "g1", bo.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		// Deleting a user removes their memberships and unit links.
		if err := s.SetUserUnit(ctx, ann.ID, "u1"); err != nil {
			t.Fatal(err)
		}
		if err := s.AddUnitAdmin(ctx, &UnitAdmin{UserID: ann.ID, UnitID: "u1"}); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteUser(ctx, ann.ID); err != nil {
			t.Fatal(err)
		}
		if gs, _ := s.GroupsOfUser(ctx, ann.ID); len(gs) != 0 {
			t.Fatal(gs)
		}
		if a, _ := s.AdminUnitsOf(ctx, ann.ID); len(a) != 0 {
			t.Fatal(a)
		}
		if m, _ := s.UserUnits(ctx); len(m) != 0 {
			t.Fatal(m)
		}
		// Deleting the presentation removes its group grants; deleting a
		// group removes its grants and members.
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if n, _ := s.CountGroupGrants(ctx, p.ID); n != 0 {
			t.Fatal(n)
		}
		if err := s.DeleteGroup(ctx, "g1"); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteGroup(ctx, "g1"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}

// TestParticipantSSO_Security checks that the exam-mode table can only hold
// a pseudonym and a yes/no: no column for e-mail, name, subject or IP.
func TestParticipantSSO_Security(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		rows, err := s.query(ctx, `SELECT * FROM participant_sso WHERE 1=0`)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		rows.Close()
		if got := strings.Join(cols, ","); got != "presentation_id,participant_id,allowed,created_at" {
			t.Fatalf("participant_sso columns changed: %s (no personal data may be stored)", got)
		}
		owner := newUser("o@x.se", "presenter")
		if err := s.CreateUser(ctx, owner); err != nil {
			t.Fatal(err)
		}
		p := samplePres(owner.ID)
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		if err := s.RecordParticipantSSO(ctx, p.ID, "pseudo1", false); err != nil {
			t.Fatal(err)
		}
		if err := s.RecordParticipantSSO(ctx, p.ID, "pseudo1", true); err != nil {
			t.Fatal("upsert", err)
		}
		if err := s.RecordParticipantSSO(ctx, p.ID, "pseudo2", false); err != nil {
			t.Fatal(err)
		}
		list, err := s.ListParticipantSSO(ctx, p.ID)
		if err != nil || len(list) != 2 {
			t.Fatalf("%+v %v", list, err)
		}
		for _, r := range list {
			if r.ParticipantID == "pseudo1" && !r.Allowed || r.ParticipantID == "pseudo2" && r.Allowed {
				t.Fatalf("%+v", r)
			}
		}
		// Erasing results and the retention purge remove the records.
		if err := s.DeleteResults(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if l, _ := s.ListParticipantSSO(ctx, p.ID); len(l) != 0 {
			t.Fatal(l)
		}
		_ = s.RecordParticipantSSO(ctx, p.ID, "pseudo3", true)
		if _, err := s.PurgeBefore(ctx, s.ms()+1); err != nil {
			t.Fatal(err)
		}
		if l, _ := s.ListParticipantSSO(ctx, p.ID); len(l) != 0 {
			t.Fatal(l)
		}
	})
}
