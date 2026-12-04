package store

import (
	"errors"
	"sync"
	"testing"
)

func TestConfigOverlay_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		v, err := s.ConfigOverlayVersion(ctx)
		if err != nil || v != 0 {
			t.Fatalf("fresh version %d %v", v, err)
		}
		o, err := s.GetConfigOverlay(ctx)
		if err != nil || o.Version != 0 || len(o.Entries) != 0 {
			t.Fatalf("%+v %v", o, err)
		}
		v, err = s.UpdateConfigOverlay(ctx, 0, []OverlayEntry{{Name: "mail.host", Value: `"smtp.example.org"`},
			{Name: "auth.oidc.client_secret", Value: "v1.sealed", Secret: true}}, nil, "u1")
		if err != nil || v != 1 {
			t.Fatalf("first update: %d %v", v, err)
		}
		o, err = s.GetConfigOverlay(ctx)
		if err != nil || o.Version != 1 || o.UpdatedBy != "u1" || o.UpdatedAt == 0 || len(o.Entries) != 2 {
			t.Fatalf("%+v %v", o, err)
		}
		if e := o.Entries[0]; e.Name != "auth.oidc.client_secret" || !e.Secret || e.Value != "v1.sealed" || e.UpdatedBy != "u1" {
			t.Fatalf("%+v", e)
		}
		if e := o.Entries[1]; e.Name != "mail.host" || e.Secret || e.Value != `"smtp.example.org"` {
			t.Fatalf("%+v", e)
		}
		// Upsert one, delete another (and one that is not set).
		v, err = s.UpdateConfigOverlay(ctx, 1, []OverlayEntry{{Name: "mail.host", Value: `"other"`}}, []string{"auth.oidc.client_secret", "nope"}, "u2")
		if err != nil || v != 2 {
			t.Fatalf("second update: %d %v", v, err)
		}
		o, _ = s.GetConfigOverlay(ctx)
		if len(o.Entries) != 1 || o.Entries[0].Value != `"other"` || o.Entries[0].UpdatedBy != "u2" || o.UpdatedBy != "u2" {
			t.Fatalf("%+v", o)
		}
		if v, _ := s.ConfigOverlayVersion(ctx); v != 2 {
			t.Fatalf("version %d", v)
		}
	})
}

func TestConfigOverlay_Negative(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		// A stale version changes nothing.
		if _, err := s.UpdateConfigOverlay(ctx, 5, []OverlayEntry{{Name: "a", Value: "1"}}, nil, "u"); !errors.Is(err, ErrStale) {
			t.Fatalf("stale: %v", err)
		}
		if o, _ := s.GetConfigOverlay(ctx); o.Version != 0 || len(o.Entries) != 0 {
			t.Fatalf("stale write applied: %+v", o)
		}
		// An entry without a name rolls the whole change back.
		if _, err := s.UpdateConfigOverlay(ctx, 0, []OverlayEntry{{Name: "a", Value: "1"}, {Value: "x"}}, nil, "u"); err == nil {
			t.Fatal("nameless entry")
		}
		if o, _ := s.GetConfigOverlay(ctx); o.Version != 0 || len(o.Entries) != 0 {
			t.Fatalf("partial write: %+v", o)
		}
		// AnyVersion (command-line reset) always applies.
		if v, err := s.UpdateConfigOverlay(ctx, AnyVersion, nil, []string{"a"}, "cli"); err != nil || v != 1 {
			t.Fatalf("any version: %d %v", v, err)
		}
	})
}

// Two editors that read the same version: exactly one wins.
func TestConfigOverlay_Concurrent(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		won, stale := 0, 0
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := s.UpdateConfigOverlay(ctx, 0, []OverlayEntry{{Name: "k", Value: "1"}}, nil, "u")
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					won++
				case errors.Is(err, ErrStale):
					stale++
				default:
					// SQLite may report a busy database under contention;
					// it must not have applied anything either.
					stale++
				}
			}()
		}
		wg.Wait()
		if won != 1 || stale != 5 {
			t.Fatalf("won %d, stale %d", won, stale)
		}
		if v, _ := s.ConfigOverlayVersion(ctx); v != 1 {
			t.Fatalf("version %d", v)
		}
	})
}

// Migration 20 moves the two runtime toggles of app_settings into the
// overlay.
func TestConfigOverlay_MigratesRuntimeToggles(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		for _, q := range []string{`DROP TABLE config_overlay`, `DROP TABLE config_overlay_version`} {
			if _, err := s.db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		for _, kv := range [][2]string{{"catalogue.approved_only", "1"}, {"rehearsal.demo_disabled", "1"}, {"catalogue.starter", "done"}} {
			if err := s.PutSetting(ctx, kv[0], kv[1], "admin1"); err != nil {
				t.Fatal(err)
			}
		}
		for _, q := range settingsMigration {
			if _, err := s.db.Exec(s.d.ddl(q)); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		o, err := s.GetConfigOverlay(ctx)
		if err != nil || o.Version != 1 || len(o.Entries) != 2 {
			t.Fatalf("%+v %v", o, err)
		}
		if o.Entries[0].Name != "catalogue.approved_only" || o.Entries[0].Value != "true" || o.Entries[0].UpdatedBy != "admin1" ||
			o.Entries[1].Name != "rehearsal.demo_enabled" || o.Entries[1].Value != "false" {
			t.Fatalf("%+v", o.Entries)
		}
		if v, _ := s.GetSetting(ctx, "catalogue.approved_only"); v != "" {
			t.Fatal("old row kept")
		}
		if v, _ := s.GetSetting(ctx, "catalogue.starter"); v != "done" {
			t.Fatal("unrelated setting removed")
		}
	})
}
