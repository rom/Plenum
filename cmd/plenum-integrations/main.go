// Command plenum-integrations builds and validates the vendor packages of
// the Plenum integrations for a server:
//
//	plenum-integrations -config /etc/plenum/plenum.yaml -out dist/integrations
//	plenum-integrations -public-url https://plenum.example.org -out dist/integrations
//
// It writes the Teams app package (plenum-teams.zip), the PowerPoint
// add-in manifest (plenum-powerpoint.xml) and the Google Slides Apps Script
// project (plenum-google-slides.zip), after checking every manifest. The
// running server offers the same files at /integrations/... (Admin,
// Integrations); see docs/INTEGRATIONS.md.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	src "github.com/rom/plenum/integrations"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/integrations"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "plenum-integrations:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fl := flag.NewFlagSet("plenum-integrations", flag.ContinueOnError)
	cfgPath := fl.String("config", "", "Plenum configuration file (public URL, ids, product name)")
	public := fl.String("public-url", "", "public https URL of the server (overrides the configuration)")
	out := fl.String("out", "dist/integrations", "output directory")
	if err := fl.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	o := integrations.Options{PublicURL: cfg.Server.PublicURL, ProductName: cfg.Branding.ProductName,
		PowerPointID: cfg.Integrations.PowerPoint.AddinID, TeamsID: cfg.Integrations.Teams.AppID, EntraAppID: cfg.Integrations.Teams.EntraAppID}
	if *public != "" {
		o.PublicURL = *public
	}
	u, err := url.Parse(o.PublicURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("the public URL must be https:// (Teams, Office and Zoom refuse anything else)")
	}
	fsys := src.FS()
	ppt, err := integrations.RenderFile(fsys, o, "powerpoint/manifest.xml")
	if err != nil {
		return err
	}
	teamsManifest, err := integrations.RenderFile(fsys, o, "teams/manifest.json")
	if err != nil {
		return err
	}
	color, _ := fs.ReadFile(fsys, "teams/color.png")
	outline, _ := fs.ReadFile(fsys, "teams/outline.png")
	apps, _ := fs.ReadFile(fsys, "google-slides/appsscript.json")
	if err := errors.Join(
		integrations.ValidateOfficeManifest(ppt, u.Host),
		integrations.ValidateTeamsManifest(teamsManifest, u.Host),
		integrations.ValidateTeamsIcons(color, outline),
		integrations.ValidateAppsScriptManifest(apps),
	); err != nil {
		return err
	}
	teams, err := integrations.TeamsPackage(fsys, o)
	if err != nil {
		return err
	}
	google, err := integrations.GoogleSlidesPackage(fsys, o)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	for name, b := range map[string][]byte{
		"plenum-powerpoint.xml":    ppt,
		"plenum-teams.zip":         teams,
		"plenum-google-slides.zip": google,
	} {
		p := filepath.Join(*out, name)
		if err := os.WriteFile(p, b, 0o644); err != nil { // #nosec G306 -- public package files
			return err
		}
		fmt.Println("wrote", p)
	}
	fmt.Printf("PowerPoint add-in id %s, Teams app id %s, host %s\n", o.AppID(integrations.DirPowerPoint), o.AppID(integrations.DirTeams), u.Host)
	return nil
}
