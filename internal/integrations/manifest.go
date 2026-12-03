package integrations

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Vendor directories in the integrations file system.
const (
	DirShared       = "shared"
	DirPowerPoint   = "powerpoint"
	DirTeams        = "teams"
	DirZoom         = "zoom"
	DirGoogleSlides = "google-slides"
)

// Package file names served next to the sources.
const (
	TeamsPackageName        = "plenum-teams.zip"
	GoogleSlidesPackageName = "plenum-google-slides.zip"
)

// Options fill the placeholders of the manifests.
type Options struct {
	// PublicURL is the server's public URL (server.public_url).
	PublicURL   string
	ProductName string
	// PowerPointID and TeamsID are the manifest GUIDs; empty derives a
	// stable GUID from PublicURL.
	PowerPointID string
	TeamsID      string
	// EntraAppID is the optional webApplicationInfo id of the Teams app.
	EntraAppID string
}

func (o Options) base() string { return strings.TrimRight(o.PublicURL, "/") }

func (o Options) host() string {
	u, err := url.Parse(o.PublicURL)
	if err != nil {
		return ""
	}
	return u.Host
}

func (o Options) name() string {
	n := strings.TrimSpace(o.ProductName)
	if n == "" {
		n = "Plenum"
	}
	// Teams limits name.short to 30 characters; the same name is used
	// everywhere for consistency.
	if utf8.RuneCountInString(n) > 30 {
		n = string([]rune(n)[:30])
	}
	return n
}

// AppID returns the manifest GUID used for a vendor directory.
func (o Options) AppID(vendor string) string {
	switch vendor {
	case DirPowerPoint:
		if o.PowerPointID != "" {
			return strings.ToLower(o.PowerPointID)
		}
	case DirTeams:
		if o.TeamsID != "" {
			return strings.ToLower(o.TeamsID)
		}
	}
	return StableGUID(vendor + "|" + o.base())
}

// StableGUID derives a GUID (RFC 4122 layout, version 5 style) from seed,
// so a server keeps the same add-in and app ids without configuration.
func StableGUID(seed string) string {
	h := sha256.Sum256([]byte("plenum-integration/" + seed))
	h[6] = (h[6] & 0x0f) | 0x50
	h[8] = (h[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// Templated reports whether a source file has placeholders.
func Templated(name string) bool {
	switch path.Base(name) {
	case "manifest.xml", "manifest.json", "Code.gs":
		return true
	}
	return false
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

func jsEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`, "\r", `\r`, "<", `\x3c`).Replace(s)
}

// Render fills the placeholders of a templated source file, escaped for
// its format. Other files are returned unchanged.
func (o Options) Render(name string, src []byte) ([]byte, error) {
	if !Templated(name) {
		return src, nil
	}
	vendor, _, _ := strings.Cut(name, "/")
	esc := xmlEscape
	switch path.Ext(name) {
	case ".json":
		esc = jsonEscape
	case ".gs":
		esc = jsEscape
	}
	out := strings.NewReplacer(
		"{{PUBLIC_URL}}", esc(o.base()),
		"{{HOST}}", esc(o.host()),
		"{{PRODUCT_NAME}}", esc(o.name()),
		"{{APP_ID}}", esc(o.AppID(vendor)),
	).Replace(string(src))
	if name == DirTeams+"/manifest.json" && o.EntraAppID != "" {
		var m map[string]any
		if err := json.Unmarshal([]byte(out), &m); err != nil {
			return nil, err
		}
		m["webApplicationInfo"] = map[string]any{"id": strings.ToLower(o.EntraAppID), "resource": "api://" + o.host() + "/" + strings.ToLower(o.EntraAppID)}
		b, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return nil, err
		}
		return append(b, '\n'), nil
	}
	return []byte(out), nil
}

// zipFiles renders and zips files of one vendor directory.
func zipFiles(fsys fs.FS, o Options, dir string, names []string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	// A fixed timestamp keeps the package byte-identical for one server.
	mod := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, n := range names {
		src, err := fs.ReadFile(fsys, dir+"/"+n)
		if err != nil {
			return nil, err
		}
		b, err := o.Render(dir+"/"+n, src)
		if err != nil {
			return nil, err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: mod})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(b); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// TeamsPackage builds the Teams app package: manifest.json and the two
// icons at the root of a zip file, as Teams expects for upload.
func TeamsPackage(fsys fs.FS, o Options) ([]byte, error) {
	return zipFiles(fsys, o, DirTeams, []string{"manifest.json", "color.png", "outline.png"})
}

// GoogleSlidesPackage zips the Apps Script project files.
func GoogleSlidesPackage(fsys fs.FS, o Options) ([]byte, error) {
	return zipFiles(fsys, o, DirGoogleSlides, []string{"appsscript.json", "Code.gs", "Sidebar.html"})
}

// RenderFile reads and renders one source file.
func RenderFile(fsys fs.FS, o Options, name string) ([]byte, error) {
	src, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	return o.Render(name, src)
}

// ---- Validation (schema-lite checks of the generated manifests) ----

var (
	guidRE          = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	officeVersionRE = regexp.MustCompile(`^[0-9]{1,5}(\.[0-9]{1,5}){3}$`)
	semverRE        = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	colorRE         = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	// The placeholders left over when a template was not rendered.
	placeholderRE = regexp.MustCompile(`\{\{[A-Z_]+\}\}`)
)

func httpsOn(raw, host string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("%q is not an https URL", raw)
	}
	if host != "" && !strings.EqualFold(u.Host, host) {
		return fmt.Errorf("%q is not on %s", raw, host)
	}
	return nil
}

// ValidateTeamsManifest checks the fields Teams requires for a meeting app
// with side panel and stage tabs, and that every URL is on host. The
// public URL must be https: Teams refuses anything else.
func ValidateTeamsManifest(b []byte, host string) error {
	if placeholderRE.Match(b) {
		return errors.New("teams: unrendered placeholder")
	}
	var m struct {
		Schema          string `json:"$schema"`
		ManifestVersion string `json:"manifestVersion"`
		Version         string `json:"version"`
		ID              string `json:"id"`
		Developer       struct {
			Name, WebsiteURL, PrivacyURL, TermsOfUseURL string
		} `json:"developer"`
		Name struct {
			Short string `json:"short"`
			Full  string `json:"full"`
		} `json:"name"`
		Description struct {
			Short string `json:"short"`
			Full  string `json:"full"`
		} `json:"description"`
		Icons struct {
			Color   string `json:"color"`
			Outline string `json:"outline"`
		} `json:"icons"`
		AccentColor      string `json:"accentColor"`
		ConfigurableTabs []struct {
			ConfigurationURL string   `json:"configurationUrl"`
			Scopes           []string `json:"scopes"`
			Context          []string `json:"context"`
		} `json:"configurableTabs"`
		ValidDomains []string `json:"validDomains"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&m); err != nil {
		return fmt.Errorf("teams: %w", err)
	}
	var errs []error
	add := func(f string, a ...any) { errs = append(errs, fmt.Errorf("teams: "+f, a...)) }
	if !strings.Contains(m.Schema, "/teams/v"+m.ManifestVersion+"/") {
		add("$schema does not match manifestVersion %q", m.ManifestVersion)
	}
	if !semverRE.MatchString(m.Version) {
		add("version %q is not x.y.z", m.Version)
	}
	if !guidRE.MatchString(m.ID) {
		add("id %q is not a lower-case GUID", m.ID)
	}
	if m.Developer.Name == "" {
		add("developer.name is required")
	}
	for _, u := range []string{m.Developer.WebsiteURL, m.Developer.PrivacyURL, m.Developer.TermsOfUseURL} {
		if err := httpsOn(u, ""); err != nil {
			add("developer: %v", err)
		}
	}
	if n := utf8.RuneCountInString(m.Name.Short); n == 0 || n > 30 {
		add("name.short must be 1-30 characters")
	}
	if utf8.RuneCountInString(m.Name.Full) > 100 {
		add("name.full must be at most 100 characters")
	}
	if n := utf8.RuneCountInString(m.Description.Short); n == 0 || n > 80 {
		add("description.short must be 1-80 characters")
	}
	if n := utf8.RuneCountInString(m.Description.Full); n == 0 || n > 4000 {
		add("description.full must be 1-4000 characters")
	}
	if m.Icons.Color == "" || m.Icons.Outline == "" {
		add("icons.color and icons.outline are required")
	}
	if !colorRE.MatchString(m.AccentColor) {
		add("accentColor %q is not #RRGGBB", m.AccentColor)
	}
	if len(m.ConfigurableTabs) != 1 {
		add("exactly one configurable tab is expected")
	} else {
		tab := m.ConfigurableTabs[0]
		if err := httpsOn(tab.ConfigurationURL, host); err != nil {
			add("configurationUrl: %v", err)
		}
		ctx := map[string]bool{}
		for _, c := range tab.Context {
			ctx[c] = true
		}
		if !ctx["meetingSidePanel"] || !ctx["meetingStage"] {
			add("the tab must have the meetingSidePanel and meetingStage contexts")
		}
		if len(tab.Scopes) == 0 {
			add("the tab needs a scope")
		}
	}
	found := false
	for _, d := range m.ValidDomains {
		if strings.Contains(d, "://") || strings.Contains(d, "/") {
			add("validDomains entry %q must be a bare host", d)
		}
		found = found || strings.EqualFold(d, host)
	}
	if !found {
		add("validDomains must contain %s", host)
	}
	return errors.Join(errs...)
}

// ValidateTeamsIcons checks the sizes Teams requires: a 192x192 colour
// icon and a 32x32 outline icon that is white on a transparent background.
func ValidateTeamsIcons(color, outline []byte) error {
	c, err := png.Decode(bytes.NewReader(color))
	if err != nil {
		return fmt.Errorf("teams: color.png: %w", err)
	}
	if b := c.Bounds(); b.Dx() != 192 || b.Dy() != 192 {
		return fmt.Errorf("teams: color.png must be 192x192, is %dx%d", b.Dx(), b.Dy())
	}
	o, err := png.Decode(bytes.NewReader(outline))
	if err != nil {
		return fmt.Errorf("teams: outline.png: %w", err)
	}
	b := o.Bounds()
	if b.Dx() != 32 || b.Dy() != 32 {
		return fmt.Errorf("teams: outline.png must be 32x32, is %dx%d", b.Dx(), b.Dy())
	}
	transparent := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := o.At(x, y).RGBA()
			if a == 0 {
				transparent++
				continue
			}
			// Colour channels are premultiplied: white means r == g == b == a.
			if r != a || g != a || bl != a {
				return errors.New("teams: outline.png must be white on transparent")
			}
		}
	}
	if transparent == 0 {
		return errors.New("teams: outline.png needs a transparent background")
	}
	return nil
}

// ValidateOfficeManifest checks the add-in only XML manifest of the
// PowerPoint content add-in: root element and type, element order of the
// required elements, GUID, version, https URLs on host and the
// Presentation host.
func ValidateOfficeManifest(b []byte, host string) error {
	if placeholderRE.Match(b) {
		return errors.New("office: unrendered placeholder")
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	type elem struct {
		name  string
		attrs map[string]string
		text  string
	}
	var top []elem    // direct children of OfficeApp, in order
	var all []elem    // every element
	var stack []*elem // open elements
	var rootType string
	depth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return fmt.Errorf("office: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			e := &elem{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				e.attrs[a.Name.Local] = a.Value
			}
			if depth == 0 {
				if t.Name.Local != "OfficeApp" || t.Name.Space != "http://schemas.microsoft.com/office/appforoffice/1.1" {
					return errors.New("office: root must be OfficeApp in the appforoffice/1.1 namespace")
				}
				rootType = e.attrs["type"]
			}
			stack = append(stack, e)
			depth++
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += strings.TrimSpace(string(t))
			}
		case xml.EndElement:
			e := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			depth--
			all = append(all, *e)
			if depth == 1 {
				top = append(top, *e)
			}
		}
	}
	var errs []error
	add := func(f string, a ...any) { errs = append(errs, fmt.Errorf("office: "+f, a...)) }
	if rootType != "ContentApp" {
		add("xsi:type must be ContentApp, is %q", rootType)
	}
	order := []string{"Id", "Version", "ProviderName", "DefaultLocale", "DisplayName", "Description", "IconUrl",
		"HighResolutionIconUrl", "SupportUrl", "AppDomains", "Hosts", "DefaultSettings", "Permissions", "AllowSnapshot"}
	idx := map[string]int{}
	for i, n := range order {
		idx[n] = i
	}
	last := -1
	seen := map[string]elem{}
	for _, e := range top {
		i, ok := idx[e.name]
		if !ok {
			add("unexpected element %s", e.name)
			continue
		}
		if i < last {
			add("element %s is out of order", e.name)
		}
		last = i
		seen[e.name] = e
	}
	for _, n := range []string{"Id", "Version", "ProviderName", "DefaultLocale", "DisplayName", "Description", "IconUrl",
		"HighResolutionIconUrl", "Hosts", "DefaultSettings", "Permissions"} {
		if _, ok := seen[n]; !ok {
			add("missing %s", n)
		}
	}
	if !guidRE.MatchString(seen["Id"].text) {
		add("Id %q is not a lower-case GUID", seen["Id"].text)
	}
	if !officeVersionRE.MatchString(seen["Version"].text) {
		add("Version %q must be n.n.n.n", seen["Version"].text)
	}
	if p := seen["Permissions"].text; p != "Restricted" && p != "ReadDocument" && p != "ReadWriteDocument" && p != "" {
		add("Permissions %q is not valid", p)
	}
	if n := utf8.RuneCountInString(seen["DisplayName"].attrs["DefaultValue"]); n == 0 || n > 125 {
		add("DisplayName must be 1-125 characters")
	}
	if n := utf8.RuneCountInString(seen["Description"].attrs["DefaultValue"]); n == 0 || n > 250 {
		add("Description must be 1-250 characters")
	}
	presentation, source := false, ""
	for _, e := range all {
		switch e.name {
		case "Host":
			presentation = presentation || e.attrs["Name"] == "Presentation"
		case "SourceLocation":
			source = e.attrs["DefaultValue"]
		case "IconUrl", "HighResolutionIconUrl", "SupportUrl":
			if err := httpsOn(e.attrs["DefaultValue"], host); err != nil {
				add("%s: %v", e.name, err)
			}
		case "AppDomain":
			if err := httpsOn(e.text, host); err != nil {
				add("AppDomain: %v", err)
			}
		}
	}
	if !presentation {
		add("Hosts must include Presentation")
	}
	if err := httpsOn(source, host); err != nil {
		add("SourceLocation: %v", err)
	}
	return errors.Join(errs...)
}

// ValidateAppsScriptManifest checks appsscript.json: V8 runtime and only
// the narrow scopes the add-on needs.
func ValidateAppsScriptManifest(b []byte) error {
	var m struct {
		RuntimeVersion string   `json:"runtimeVersion"`
		OAuthScopes    []string `json:"oauthScopes"`
		TimeZone       string   `json:"timeZone"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("appsscript: %w", err)
	}
	if m.RuntimeVersion != "V8" {
		return errors.New("appsscript: runtimeVersion must be V8")
	}
	if m.TimeZone == "" {
		return errors.New("appsscript: timeZone is required")
	}
	allowed := map[string]bool{
		"https://www.googleapis.com/auth/presentations.currentonly": true,
		"https://www.googleapis.com/auth/script.container.ui":       true,
	}
	if len(m.OAuthScopes) == 0 {
		return errors.New("appsscript: oauthScopes must be listed explicitly")
	}
	for _, s := range m.OAuthScopes {
		if !allowed[s] {
			return fmt.Errorf("appsscript: scope %q is broader than needed", s)
		}
	}
	return nil
}
