package store

import "testing"

// The appearance choice: empty for new users (the organisation default
// applies), set on its own column, kept by UpdateUser and listed.
func TestUsers_UITheme(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		u := newUser("theme@example.com", "presenter")
		if err := s.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetUser(ctx, u.ID)
		if err != nil || got.UITheme != "" {
			t.Fatalf("new user: %v %q", err, got.UITheme)
		}
		if err := s.SetUITheme(ctx, u.ID, "autumn"); err != nil {
			t.Fatal(err)
		}
		// The same value again is fine on every database.
		if err := s.SetUITheme(ctx, u.ID, "autumn"); err != nil {
			t.Fatal(err)
		}
		got, _ = s.GetUserByEmail(ctx, "theme@example.com")
		if got.UITheme != "autumn" {
			t.Fatalf("after set: %q", got.UITheme)
		}
		// A full update from an older copy of the user keeps the choice.
		u.Name = "Renamed"
		if err := s.UpdateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		list, _ := s.ListUsers(ctx)
		if len(list) != 1 || list[0].UITheme != "autumn" || list[0].Name != "Renamed" {
			t.Fatalf("list: %+v", list)
		}
		// Created with a choice (provisioning, imports).
		v := newUser("dark@example.com", "presenter")
		v.UITheme = "dark"
		if err := s.CreateUser(ctx, v); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.GetUser(ctx, v.ID); got.UITheme != "dark" {
			t.Fatalf("create with theme: %q", got.UITheme)
		}
		if err := s.SetUITheme(ctx, v.ID, ""); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.GetUser(ctx, v.ID); got.UITheme != "" {
			t.Fatalf("reset: %q", got.UITheme)
		}
	})
}
