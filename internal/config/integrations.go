package config

import (
	"net"
	"regexp"
	"strings"
	"time"
)

// Integrations configures presentation-tool and meeting integrations:
// the frameable embed view of the big screen, the PowerPoint add-in, the
// Google Slides add-on, the Microsoft Teams meeting app, the Zoom App and
// the link-based "Present in Plenum" import. See docs/INTEGRATIONS.md.
type Integrations struct {
	// FrameAncestors are the CSP frame-ancestors sources of the embed
	// routes (/embed, /embed/j/<code>) and the integration pages
	// (/integrations/...). Every other route keeps server.frame_ancestors
	// ('none' by default). 'self' is always added.
	FrameAncestors []string `yaml:"frame_ancestors"`
	// EmbedTTL is the lifetime of signed embed links.
	EmbedTTL     time.Duration `yaml:"embed_ttl"`
	Embed        Toggle        `yaml:"embed"`
	PowerPoint   PowerPoint    `yaml:"powerpoint"`
	GoogleSlides Toggle        `yaml:"google_slides"`
	Teams        Teams         `yaml:"teams"`
	Zoom         Toggle        `yaml:"zoom"`
	PresentFrom  PresentFrom   `yaml:"present_from"`
	// Google configures the signed-in Google Slides import (OAuth 2.0
	// with PKCE). It is off while client_id is empty.
	Google GoogleImport `yaml:"google"`
}

// GoogleImport configures the signed-in Google Slides import: Plenum asks
// the user for read access to Google Drive, exports the deck as PowerPoint
// and imports it. Tokens are used for one import only and never stored.
type GoogleImport struct {
	// ClientID and ClientSecret are the OAuth client ("Web application")
	// of a Google Cloud project. Prefer client_secret_file.
	ClientID         string `yaml:"client_id"`
	ClientSecret     string `yaml:"client_secret"`
	ClientSecretFile string `yaml:"client_secret_file"`
	// Scope is the Drive scope asked for: "drive.readonly" (any deck the
	// user can open; a restricted scope) or "drive.file" (only decks
	// opened with Plenum from Google Drive's "Open with" menu).
	Scope string `yaml:"scope"`
}

// Google Drive scopes the import may ask for.
const (
	GoogleScopeReadonly = "drive.readonly"
	GoogleScopeFile     = "drive.file"
)

// Enabled reports whether the signed-in import is configured.
func (g GoogleImport) Enabled() bool { return g.ClientID != "" }

// ScopeURL is the full OAuth scope.
func (g GoogleImport) ScopeURL() string { return "https://www.googleapis.com/auth/" + g.Scope }

// Toggle switches an integration on or off.
type Toggle struct {
	Enabled bool `yaml:"enabled"`
}

// PowerPoint configures the PowerPoint content add-in.
type PowerPoint struct {
	Enabled bool `yaml:"enabled"`
	// AddinID is the GUID of the add-in manifest. Empty derives a stable
	// GUID from server.public_url.
	AddinID string `yaml:"addin_id"`
}

// Teams configures the Microsoft Teams meeting app.
type Teams struct {
	Enabled bool `yaml:"enabled"`
	// AppID is the GUID of the Teams app manifest. Empty derives a stable
	// GUID from server.public_url.
	AppID string `yaml:"app_id"`
	// EntraAppID is the optional Microsoft Entra application (client) id
	// put in webApplicationInfo; Teams needs it for resource-specific
	// consent (MeetingStage.Write.Chat, "share to stage").
	EntraAppID string `yaml:"entra_app_id"`
}

// PresentFrom configures the link-based "Present in Plenum" import:
// /present-from?url=<Google Slides or PPTX URL>.
type PresentFrom struct {
	Enabled bool `yaml:"enabled"`
	// AllowedHosts are the hosts Plenum may download from, including
	// redirect targets. "*.example.com" matches sub-domains only.
	AllowedHosts []string      `yaml:"allowed_hosts"`
	MaxBytes     int64         `yaml:"max_bytes"`
	Timeout      time.Duration `yaml:"timeout"`
}

// DefaultFrameAncestors are the hosts that frame add-ins and meeting apps,
// as documented by Microsoft (Office add-ins and Teams tabs), Google
// (Apps Script sidebars) and Zoom (Zoom Apps in the web client).
var DefaultFrameAncestors = []string{
	// Office on the web (PowerPoint add-ins).
	"https://*.officeapps.live.com", "https://*.office.com", "https://*.office365.com",
	"https://*.sharepoint.com", "https://*.microsoft365.com", "https://*.cloud.microsoft",
	// Microsoft Teams (web, desktop and the new Teams client).
	"https://teams.microsoft.com", "https://*.teams.microsoft.com", "https://teams.live.com",
	"https://*.skype.com",
	// Google Slides and Apps Script sidebars.
	"https://docs.google.com", "https://*.googleusercontent.com",
	// Zoom web client.
	"https://*.zoom.us", "https://*.zoom.com",
}

// DefaultPresentFromHosts are the download hosts of Google Slides exports.
var DefaultPresentFromHosts = []string{"docs.google.com", "*.googleusercontent.com"}

func defaultIntegrations() Integrations {
	return Integrations{
		FrameAncestors: append([]string{}, DefaultFrameAncestors...),
		EmbedTTL:       30 * 24 * time.Hour,
		Embed:          Toggle{Enabled: true},
		PowerPoint:     PowerPoint{Enabled: true},
		GoogleSlides:   Toggle{Enabled: true},
		Teams:          Teams{Enabled: true},
		Zoom:           Toggle{Enabled: true},
		PresentFrom: PresentFrom{Enabled: true, AllowedHosts: append([]string{}, DefaultPresentFromHosts...),
			MaxBytes: 50 << 20, Timeout: 30 * time.Second},
		Google: GoogleImport{Scope: GoogleScopeReadonly},
	}
}

var (
	guidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	// A frame-ancestors host source: scheme, optional "*." wildcard, DNS
	// labels and an optional port. Keywords are checked separately.
	ancestorRE = regexp.MustCompile(`^https://(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+(:[0-9]{1,5})?$`)
	hostRE     = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
)

// ValidGUID reports whether s is a GUID such as manifests use.
func ValidGUID(s string) bool { return guidRE.MatchString(s) }

func (c *Config) finalizeIntegrations(add func(string, ...any)) {
	in := &c.Integrations
	for _, fa := range in.FrameAncestors {
		if fa != "'self'" && !ancestorRE.MatchString(fa) {
			add("integrations.frame_ancestors: %q must be 'self' or https://host (optionally https://*.host)", fa)
		}
	}
	if d := in.EmbedTTL; d < time.Hour || d > 366*24*time.Hour {
		add("integrations.embed_ttl: must be between 1h and 8784h")
	}
	if in.PowerPoint.AddinID != "" && !ValidGUID(in.PowerPoint.AddinID) {
		add("integrations.powerpoint.addin_id: must be a GUID")
	}
	if in.Teams.AppID != "" && !ValidGUID(in.Teams.AppID) {
		add("integrations.teams.app_id: must be a GUID")
	}
	if in.Teams.EntraAppID != "" && !ValidGUID(in.Teams.EntraAppID) {
		add("integrations.teams.entra_app_id: must be a GUID")
	}
	pf := &in.PresentFrom
	for i, h := range pf.AllowedHosts {
		h = strings.ToLower(strings.TrimSpace(h))
		pf.AllowedHosts[i] = h
		if !hostRE.MatchString(h) || net.ParseIP(strings.TrimPrefix(h, "*.")) != nil {
			add("integrations.present_from.allowed_hosts: %q must be a DNS name (optionally *.name)", h)
		}
	}
	if pf.MaxBytes < 1<<20 || pf.MaxBytes > 200<<20 {
		add("integrations.present_from.max_bytes: must be between 1MiB and 200MiB")
	}
	if pf.Timeout < time.Second || pf.Timeout > 5*time.Minute {
		add("integrations.present_from.timeout: must be between 1s and 5m")
	}
	g := &in.Google
	g.ClientID = strings.TrimSpace(g.ClientID)
	if g.Scope != GoogleScopeReadonly && g.Scope != GoogleScopeFile {
		add("integrations.google.scope: must be %s or %s", GoogleScopeReadonly, GoogleScopeFile)
	}
	if g.ClientID != "" {
		if len(g.ClientID) > 200 || strings.ContainsAny(g.ClientID, " \t\r\n/?#&") {
			add("integrations.google.client_id: not a valid OAuth client id")
		}
		if g.ClientSecret == "" {
			add("integrations.google: client_secret (or client_secret_file) is required with client_id")
		}
	}
}
