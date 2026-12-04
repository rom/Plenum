package app

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/server"
	"github.com/rom/plenum/internal/store"
)

// Settings stored in the admin interface apply at start; "plenum settings
// reset" drops them so the configuration file applies again.
func TestSettingsCommandsAndStartup(t *testing.T) {
	path, _ := writeConfig(t, "branding:\n  product_name: FromFile\n")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rt, err := Build(ctx, cfg, "test", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := auth.LoadOrCreateSecret("", cfg.Hardening.DataDir)
	sealed, err := server.SealSetting(secret, "mail.password", `"hunter2-mail"`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Store.UpdateConfigOverlay(ctx, 0, []store.OverlayEntry{
		{Name: "branding.product_name", Value: `"FromAdmin"`},
		{Name: "live.max_participants", Value: `77`},
		{Name: "mail.password", Value: sealed, Secret: true},
	}, nil, "u1"); err != nil {
		t.Fatal(err)
	}
	rt.Close()

	// A restart starts with the stored settings, restart-only keys included.
	var boot strings.Builder
	rt, err = Build(ctx, cfg, "test", &boot)
	if err != nil {
		t.Fatal(err)
	}
	if boot.Len() != 0 {
		t.Fatal(boot.String())
	}
	if rt.Config.Branding.ProductName != "FromAdmin" || rt.Config.Live.MaxParticipants != 77 || rt.Config.Mail.Password != "hunter2-mail" {
		t.Fatalf("%+v", rt.Config.Branding)
	}
	rt.Close()

	code, out, errs := run("settings", "list", "-config", path)
	if code != 0 || !strings.Contains(out, `branding.product_name = "FromAdmin"`) || !strings.Contains(out, "mail.password = (secret)") ||
		strings.Contains(out, "hunter2") || strings.Contains(out, sealed) || !strings.Contains(out, "version 1") {
		t.Fatal(code, out, errs)
	}
	if code, out, _ := run("settings", "reset", "-config", path, "branding"); code != 0 || !strings.Contains(out, "reset branding.product_name (version 2)") {
		t.Fatal(code, out)
	}
	if code, out, _ := run("settings", "reset", "-config", path, "branding.product_name"); code != 0 || !strings.Contains(out, "nothing to reset") {
		t.Fatal(code, out)
	}
	if code, _, errs := run("settings", "reset", "-config", path, "no.such"); code != 1 || !strings.Contains(errs, "unknown key") {
		t.Fatal(code, errs)
	}
	if code, out, _ := run("settings", "reset", "-config", path); code != 0 || !strings.Contains(out, "live.max_participants, mail.password") {
		t.Fatal(code, out)
	}
	if code, out, _ := run("settings", "list", "-config", path); code != 0 || !strings.Contains(out, "no settings changed") {
		t.Fatal(code, out)
	}
	for _, args := range [][]string{{"settings"}, {"settings", "frob", "-config", path}, {"settings", "list", "-nope"}, {"settings", "list", "-config", "/nope.yaml"}} {
		if code, _, _ := run(args...); code == 0 {
			t.Errorf("%v succeeded", args)
		}
	}

	rt, err = Build(ctx, cfg, "test", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if rt.Config.Branding.ProductName != "FromFile" || rt.Config.Live.MaxParticipants == 77 {
		t.Fatal("reset not applied at start")
	}
	evs, _ := rt.Store.ListAudit(ctx, store.AuditFilter{Action: "settings.update"})
	if len(evs) != 2 || evs[0].Actor != "plenum settings reset" {
		t.Fatalf("%+v", evs)
	}
	// A stored set the file makes invalid does not stop the server.
	if _, err := rt.Store.UpdateConfigOverlay(ctx, store.AnyVersion, []store.OverlayEntry{{Name: "live.code_length", Value: "99"},
		{Name: "auth.oidc.client_secret", Value: "v1.garbage", Secret: true}}, nil, ""); err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	rt2, err := Build(ctx, cfg, "test", &logs)
	if err != nil {
		t.Fatal(err)
	}
	rt2.Close()
	if rt2.Config.Live.CodeLength == 99 || !strings.Contains(logs.String(), "not valid with this configuration file") ||
		!strings.Contains(logs.String(), "cannot be decrypted") {
		t.Fatal(logs.String())
	}
}
