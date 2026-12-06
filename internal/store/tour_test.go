package store

import "testing"

// The welcome tour: not done for new users, set and reset on its own
// column, kept by UpdateUser; the migration marks accounts that have signed
// in before as done.
func TestUsers_TourDone(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		u := newUser("tour@example.com", "presenter")
		if err := s.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		if got, err := s.GetUser(ctx, u.ID); err != nil || got.TourDone != 0 {
			t.Fatalf("new user: %v %d", err, got.TourDone)
		}
		for i := 0; i < 2; i++ { // the same value twice is fine everywhere
			if err := s.SetTourDone(ctx, u.ID, 1234); err != nil {
				t.Fatal(err)
			}
		}
		// A full update from an older copy (a sign-in) keeps it.
		u.Name, u.LastLogin = "Renamed", 99
		if err := s.UpdateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.GetUserByEmail(ctx, "tour@example.com"); got.TourDone != 1234 || got.Name != "Renamed" {
			t.Fatalf("after update: %+v", got)
		}
		if err := s.SetTourDone(ctx, u.ID, 0); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.GetUser(ctx, u.ID); got.TourDone != 0 {
			t.Fatalf("reset: %d", got.TourDone)
		}
		// Created with the tour done (provisioning).
		v := newUser("done@example.com", "analyst")
		v.TourDone = 7
		if err := s.CreateUser(ctx, v); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.GetUser(ctx, v.ID); got.TourDone != 7 {
			t.Fatalf("create: %d", got.TourDone)
		}

		// The upgrade step: users who have signed in count as done, users
		// who never have see the tour.
		w := newUser("never@example.com", "presenter")
		if err := s.CreateUser(ctx, w); err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, `UPDATE users SET tour_done=0`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, tourMigration[1]); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.GetUser(ctx, u.ID); got.TourDone != 99 {
			t.Fatalf("signed in before: %d", got.TourDone)
		}
		if got, _ := s.GetUser(ctx, w.ID); got.TourDone != 0 {
			t.Fatalf("never signed in: %d", got.TourDone)
		}
	})
}
