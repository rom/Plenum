package integrations

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	src "github.com/rom/plenum/integrations"
)

var opts = Options{PublicURL: "https://plenum.example.org/", ProductName: "Plenum"}

func render(t *testing.T, o Options, name string) []byte {
	t.Helper()
	b, err := RenderFile(src.FS(), o, name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestManifest_LogicTeamsValid(t *testing.T) {
	b := render(t, opts, "teams/manifest.json")
	if err := ValidateTeamsManifest(b, "plenum.example.org"); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	if !strings.Contains(string(b), `"configurationUrl": "https://plenum.example.org/integrations/teams/config.html"`) {
		t.Fatalf("configuration url: %s", b)
	}
	if strings.Contains(string(b), "webApplicationInfo") {
		t.Fatal("webApplicationInfo without entra_app_id")
	}
	o := opts
	o.EntraAppID = "0F0E0D0C-0B0A-4908-8706-050403020100"
	o.TeamsID = "11111111-2222-4333-8444-555555555555"
	b = render(t, o, "teams/manifest.json")
	if err := ValidateTeamsManifest(b, "plenum.example.org"); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["id"] != "11111111-2222-4333-8444-555555555555" ||
		m["webApplicationInfo"].(map[string]any)["id"] != "0f0e0d0c-0b0a-4908-8706-050403020100" {
		t.Fatalf("ids: %v", m)
	}
}

func TestManifest_LogicOfficeValid(t *testing.T) {
	b := render(t, opts, "powerpoint/manifest.xml")
	if err := ValidateOfficeManifest(b, "plenum.example.org"); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	if !strings.Contains(string(b), "<Id>"+opts.AppID(DirPowerPoint)+"</Id>") {
		t.Fatal("add-in id")
	}
	o := opts
	o.PowerPointID = "AAAAAAAA-BBBB-4CCC-8DDD-EEEEEEEEEEEE"
	if b := render(t, o, "powerpoint/manifest.xml"); !strings.Contains(string(b), "<Id>aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee</Id>") {
		t.Fatalf("configured id: %s", b)
	}
}

func TestManifest_LogicAppsScriptValid(t *testing.T) {
	if err := ValidateAppsScriptManifest(render(t, opts, "google-slides/appsscript.json")); err != nil {
		t.Fatal(err)
	}
	gs := string(render(t, opts, "google-slides/Code.gs"))
	if !strings.Contains(gs, "var PLENUM_URL = 'https://plenum.example.org';") {
		t.Fatalf("Code.gs: %s", gs[:400])
	}
}

func TestManifest_LogicIconsValid(t *testing.T) {
	c, _ := fs.ReadFile(src.FS(), "teams/color.png")
	o, _ := fs.ReadFile(src.FS(), "teams/outline.png")
	if err := ValidateTeamsIcons(c, o); err != nil {
		t.Fatal(err)
	}
	// The colour icon is the brand icon from assets/.
	asset, err := os.ReadFile("../../assets/icon-192.png")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(asset, c) {
		t.Fatal("integrations/teams/color.png differs from assets/icon-192.png")
	}
	for _, n := range []string{"powerpoint/icon-32.png", "powerpoint/icon-64.png", "powerpoint/icon-80.png", "zoom/icon-64.png"} {
		b, _ := fs.ReadFile(src.FS(), n)
		if _, err := png.Decode(bytes.NewReader(b)); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
}

func pngOf(w, h int, fill color.Color) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if fill != nil && (x+y)%2 == 0 {
				img.Set(x, y, fill)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func TestManifest_NegativeIcons(t *testing.T) {
	good := pngOf(32, 32, color.White)
	for name, c := range map[string][2][]byte{
		"color size":    {pngOf(100, 192, color.White), good},
		"color corrupt": {[]byte("nope"), good},
		"outline size":  {pngOf(192, 192, nil), pngOf(16, 16, color.White)},
		"outline color": {pngOf(192, 192, nil), pngOf(32, 32, color.NRGBA{255, 0, 0, 255})},
		"outline bad":   {pngOf(192, 192, nil), []byte("nope")},
		"outline solid": {pngOf(192, 192, nil), func() []byte {
			img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
			for i := range img.Pix {
				img.Pix[i] = 255
			}
			var b bytes.Buffer
			_ = png.Encode(&b, img)
			return b.Bytes()
		}()},
	} {
		if ValidateTeamsIcons(c[0], c[1]) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestManifest_SecurityEscaping(t *testing.T) {
	o := Options{PublicURL: "https://plenum.example.org", ProductName: `A"&<b>'\` + "\n"}
	b := render(t, o, "teams/manifest.json")
	if err := ValidateTeamsManifest(b, "plenum.example.org"); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil || m["developer"].(map[string]any)["name"] != `A"&<b>'\` {
		t.Fatalf("json name: %v %v", err, m["developer"])
	}
	x := render(t, o, "powerpoint/manifest.xml")
	if err := ValidateOfficeManifest(x, "plenum.example.org"); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Provider string `xml:"ProviderName"`
	}
	if err := xml.Unmarshal(x, &doc); err != nil || !strings.HasPrefix(doc.Provider, `A"&<b>'`) {
		t.Fatalf("xml name: %v %q", err, doc.Provider)
	}
	gs := jsEscape(`x'</script>\`)
	if strings.Contains(gs, "'</") || strings.Contains(gs, "<") {
		t.Fatalf("js escape: %s", gs)
	}
}

func TestManifest_BoundaryNameLength(t *testing.T) {
	for n, want := range map[int]int{30: 30, 31: 30, 0: 6} {
		o := Options{PublicURL: "https://x.example", ProductName: strings.Repeat("å", n)}
		if got := len([]rune(o.name())); got != want {
			t.Errorf("%d runes → %d, want %d", n, got, want)
		}
	}
	o := Options{PublicURL: "https://x.example", ProductName: strings.Repeat("n", 31)}
	if err := ValidateTeamsManifest(render(t, o, "teams/manifest.json"), "x.example"); err != nil {
		t.Fatal(err)
	}
}

func mutate(b []byte, old, new string) []byte {
	return []byte(strings.Replace(string(b), old, new, 1))
}

func TestManifest_NegativeTeams(t *testing.T) {
	good := render(t, opts, "teams/manifest.json")
	cases := map[string][]byte{
		"placeholder":  mutate(good, `"1.0.0"`, `"{{VERSION}}"`),
		"bad json":     []byte("{"),
		"schema":       mutate(good, `"manifestVersion": "1.19"`, `"manifestVersion": "1.5"`),
		"version":      mutate(good, `"version": "1.0.0"`, `"version": "1.0"`),
		"id":           mutate(good, opts.AppID(DirTeams), "not-a-guid"),
		"http":         mutate(good, `"configurationUrl": "https://`, `"configurationUrl": "http://`),
		"other host":   mutate(good, `"configurationUrl": "https://plenum.example.org`, `"configurationUrl": "https://evil.example`),
		"no stage":     mutate(good, `"meetingStage", `, ``),
		"domain":       mutate(good, `"validDomains": ["plenum.example.org"]`, `"validDomains": ["https://plenum.example.org/"]`),
		"accent":       mutate(good, `"#5B5BF7"`, `"blue"`),
		"short desc":   mutate(good, `"short": "Live polls, quizzes and Q&A in your meeting."`, `"short": "`+strings.Repeat("x", 81)+`"`),
		"no icons":     mutate(good, `"color.png"`, `""`),
		"no developer": mutate(good, `"name": "Plenum",`+"\n    \"websiteUrl\"", `"name": "",`+"\n    \"websiteUrl\""),
		"privacy http": mutate(good, `"privacyUrl": "https://`, `"privacyUrl": "ftp://`),
		"no tabs":      mutate(good, `"configurableTabs": [`, `"configurableTabsX": [`),
		"no scopes":    mutate(good, `"scopes": ["groupChat"]`, `"scopes": []`),
		"long full":    mutate(good, `"full": "Plenum live polls"`, `"full": "`+strings.Repeat("x", 101)+`"`),
		"empty full":   mutate(good, `"full": "Show a Plenum`, `"fullX": "Show a Plenum`),
		"empty short":  mutate(good, `"short": "Plenum"`, `"short": ""`),
		"wrong domain": mutate(good, `"validDomains": ["plenum.example.org"]`, `"validDomains": ["evil.example"]`),
	}
	for name, b := range cases {
		if bytes.Equal(b, good) {
			t.Fatalf("%s: mutation did not apply", name)
		}
		if ValidateTeamsManifest(b, "plenum.example.org") == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestManifest_NegativeOffice(t *testing.T) {
	good := render(t, opts, "powerpoint/manifest.xml")
	cases := map[string][]byte{
		"placeholder": mutate(good, "<Version>1.0.0.0</Version>", "<Version>{{V}}</Version>"),
		"malformed":   mutate(good, "</OfficeApp>", ""),
		"root":        mutate(mutate(good, "<OfficeApp ", "<Other "), "</OfficeApp>", "</Other>"),
		"type":        mutate(good, `xsi:type="ContentApp"`, `xsi:type="TaskPaneApp"`),
		"order":       mutate(mutate(good, "<Version>1.0.0.0</Version>", ""), "<DefaultLocale>", "<Version>1.0.0.0</Version><DefaultLocale>"),
		"unknown":     mutate(good, "<Hosts>", "<Bogus/><Hosts>"),
		"missing":     mutate(good, "<Permissions>ReadDocument</Permissions>", ""),
		"guid":        mutate(good, "<Id>"+opts.AppID(DirPowerPoint), "<Id>x"),
		"version":     mutate(good, "<Version>1.0.0.0</Version>", "<Version>1.0</Version>"),
		"permission":  mutate(good, "ReadDocument", "Everything"),
		"host":        mutate(good, `<Host Name="Presentation"/>`, `<Host Name="Document"/>`),
		"source":      mutate(good, `<SourceLocation DefaultValue="https://plenum.example.org`, `<SourceLocation DefaultValue="https://evil.example`),
		"icon http":   mutate(good, `<IconUrl DefaultValue="https://`, `<IconUrl DefaultValue="http://`),
		"domain":      mutate(good, `<AppDomain>https://plenum.example.org`, `<AppDomain>https://evil.example`),
		"name":        mutate(good, `<DisplayName DefaultValue="Plenum">`, `<DisplayName DefaultValue="">`),
		"description": mutate(good, `<Description DefaultValue="Show`, `<Description DefaultValue="`+strings.Repeat("x", 251)+`" X="`),
	}
	for name, b := range cases {
		if bytes.Equal(b, good) {
			t.Fatalf("%s: mutation did not apply", name)
		}
		if ValidateOfficeManifest(b, "plenum.example.org") == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestManifest_NegativeAppsScript(t *testing.T) {
	for name, b := range map[string]string{
		"json":     "{",
		"runtime":  `{"runtimeVersion":"DEPRECATED_ES5","timeZone":"UTC","oauthScopes":["https://www.googleapis.com/auth/script.container.ui"]}`,
		"timezone": `{"runtimeVersion":"V8","oauthScopes":["https://www.googleapis.com/auth/script.container.ui"]}`,
		"implicit": `{"runtimeVersion":"V8","timeZone":"UTC"}`,
		"broad":    `{"runtimeVersion":"V8","timeZone":"UTC","oauthScopes":["https://www.googleapis.com/auth/drive"]}`,
	} {
		if ValidateAppsScriptManifest([]byte(b)) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func unzip(t *testing.T, b []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		out[f.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	return out
}

func TestPackage_DeterminismTeams(t *testing.T) {
	a, err := TeamsPackage(src.FS(), opts)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := TeamsPackage(src.FS(), opts)
	if !bytes.Equal(a, b) {
		t.Fatal("package not deterministic")
	}
	files := unzip(t, a)
	if len(files) != 3 {
		t.Fatalf("files: %v", len(files))
	}
	if err := ValidateTeamsManifest(files["manifest.json"], "plenum.example.org"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTeamsIcons(files["color.png"], files["outline.png"]); err != nil {
		t.Fatal(err)
	}
	g, err := GoogleSlidesPackage(src.FS(), opts)
	if err != nil {
		t.Fatal(err)
	}
	gf := unzip(t, g)
	if !strings.Contains(string(gf["Code.gs"]), "https://plenum.example.org") || len(gf["Sidebar.html"]) == 0 {
		t.Fatal("google package")
	}
}

func TestPackage_NegativeMissingFiles(t *testing.T) {
	empty := fstest.MapFS{}
	if _, err := TeamsPackage(empty, opts); err == nil {
		t.Fatal("missing files accepted")
	}
	if _, err := RenderFile(empty, opts, "teams/manifest.json"); err == nil {
		t.Fatal("missing file rendered")
	}
	bad := fstest.MapFS{"teams/manifest.json": {Data: []byte("{")}}
	o := opts
	o.EntraAppID = "0f0e0d0c-0b0a-4908-8706-050403020100"
	if _, err := RenderFile(bad, o, "teams/manifest.json"); err == nil {
		t.Fatal("broken template accepted")
	}
	if b, _ := o.Render("teams/color.png", []byte("{{PUBLIC_URL}}")); string(b) != "{{PUBLIC_URL}}" {
		t.Fatal("binary file templated")
	}
}

func TestStableGUID_Determinism(t *testing.T) {
	a, b := StableGUID("x"), StableGUID("x")
	if a != b || a == StableGUID("y") || !guidRE.MatchString(a) || a[14] != '5' {
		t.Fatalf("%s %s", a, b)
	}
	if opts.AppID(DirTeams) == opts.AppID(DirPowerPoint) || opts.AppID(DirZoom) == "" {
		t.Fatal("ids collide")
	}
	if (Options{PublicURL: "::bad"}).host() != "" {
		t.Fatal("host of bad url")
	}
}
