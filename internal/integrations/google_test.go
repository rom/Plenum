package integrations_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/integrations"
	"github.com/rom/plenum/internal/integrations/googletest"
)

const verifier = "a-pkce-verifier-that-is-long-enough-for-rfc7636-0123"

func consent(t *testing.T, f *googletest.Fake, g *integrations.GoogleClient) string {
	t.Helper()
	code, state, err := f.Authorize(g.AuthCodeURL("st4te", verifier))
	if err != nil || state != "st4te" {
		t.Fatalf("%v %q", err, state)
	}
	return code
}

func TestGoogleClient_LogicImport(t *testing.T) {
	f := googletest.New(t.Cleanup)
	f.AddFile("deck0123456789", googletest.File{Name: "Quarterly", MimeType: integrations.GoogleSlidesMIME, Data: []byte("PK\x03\x04deck")})
	g := f.Client("https://plenum.example.org/import/google")
	au, _ := url.Parse(g.AuthCodeURL("s", verifier))
	q := au.Query()
	if q.Get("access_type") != "online" || q.Get("scope") != "https://www.googleapis.com/auth/drive.readonly" || q.Get("redirect_uri") != g.RedirectURL ||
		q.Get("code_challenge_method") != "S256" || strings.Contains(au.String(), verifier) {
		t.Fatalf("auth URL: %s", au)
	}
	ctx := context.Background()
	tok, err := g.Exchange(ctx, consent(t, f, g), verifier)
	if err != nil || tok == "" {
		t.Fatal(err)
	}
	file, data, err := g.ExportPPTX(ctx, tok, "deck0123456789")
	if err != nil || file.Name != "Quarterly" || string(data) != "PK\x03\x04deck" {
		t.Fatalf("%v %+v %q", err, file, data)
	}
	if err := g.Revoke(ctx, tok); err != nil || len(f.Revoked()) != 1 {
		t.Fatalf("revoke: %v %v", err, f.Revoked())
	}
	// A revoked token no longer reads Drive.
	if _, err := g.File(ctx, tok, "deck0123456789"); !errors.Is(err, integrations.ErrGoogleAccess) {
		t.Fatalf("after revoke: %v", err)
	}
}

func TestGoogleClient_SecurityPKCEAndState(t *testing.T) {
	f := googletest.New(t.Cleanup)
	g := f.Client("https://plenum.example.org/import/google")
	ctx := context.Background()
	code := consent(t, f, g)
	// The wrong verifier (an intercepted code without the verifier) fails,
	// and the code is burnt.
	if _, err := g.Exchange(ctx, code, verifier+"x"); !errors.Is(err, integrations.ErrGoogleToken) {
		t.Fatalf("PKCE mismatch: %v", err)
	}
	if _, err := g.Exchange(ctx, code, verifier); !errors.Is(err, integrations.ErrGoogleToken) {
		t.Fatalf("code reuse: %v", err)
	}
	// A code issued for another redirect URI fails.
	other := f.Client("https://evil.example.com/cb")
	code = consent(t, f, other)
	if _, err := g.Exchange(ctx, code, verifier); !errors.Is(err, integrations.ErrGoogleToken) {
		t.Fatalf("redirect mismatch: %v", err)
	}
	// Token endpoint errors.
	f.FailTokens(500)
	if _, err := g.Exchange(ctx, consent(t, f, g), verifier); !errors.Is(err, integrations.ErrGoogleToken) {
		t.Fatalf("token error: %v", err)
	}
}

func TestGoogleClient_NegativeFiles(t *testing.T) {
	f := googletest.New(t.Cleanup)
	f.AddFile("sheet012345678", googletest.File{Name: "Budget", MimeType: "application/vnd.google-apps.spreadsheet"})
	f.AddFile("bigdeck0123456", googletest.File{Name: "Big", MimeType: integrations.GoogleSlidesMIME, Data: make([]byte, 2<<20)})
	f.AddFile("evildeck012345", googletest.File{Name: "Evil", MimeType: integrations.GoogleSlidesMIME, ExportRedirect: "https://evil.test/x"})
	f.AddFile("hopdeck0123456", googletest.File{Name: "Hop", MimeType: integrations.GoogleSlidesMIME, Data: []byte("PK\x03\x04hop")})
	f.AddFile("movedeck012345", googletest.File{Name: "Moved", MimeType: integrations.GoogleSlidesMIME, ExportRedirect: f.DownloadURL("/download?id=hopdeck0123456")})
	g := f.Client("https://plenum.example.org/import/google")
	ctx := context.Background()
	tok, err := g.Exchange(ctx, consent(t, f, g), verifier)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]error{
		"sheet012345678": integrations.ErrNotSlides,
		"bigdeck0123456": integrations.ErrTooLarge,
		"evildeck012345": integrations.ErrHost,
		"missing0123456": integrations.ErrGoogleAccess,
	} {
		if _, _, err := g.ExportPPTX(ctx, tok, id); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", id, err, want)
		}
	}
	// An allowed redirect is followed, without the bearer token (the fake
	// refuses requests that carry one).
	if _, data, err := g.ExportPPTX(ctx, tok, "movedeck012345"); err != nil || string(data) != "PK\x03\x04hop" {
		t.Fatalf("redirect: %v %q", err, data)
	}
	if _, err := g.File(ctx, "not-a-token", "hopdeck0123456"); !errors.Is(err, integrations.ErrGoogleAccess) {
		t.Fatalf("bad token: %v", err)
	}
}

func TestGoogleClient_LogicTestCredentials(t *testing.T) {
	f := googletest.New(t.Cleanup)
	g := f.Client("https://plenum.example.org/import/google")
	ctx := context.Background()
	if err := g.TestCredentials(ctx); err != nil {
		t.Fatalf("valid client: %v", err)
	}
	g.ClientSecret = "wrong"
	if err := g.TestCredentials(ctx); !errors.Is(err, integrations.ErrGoogleClient) {
		t.Fatalf("wrong secret: %v", err)
	}
	f.FailTokens(503)
	if err := g.TestCredentials(ctx); !errors.Is(err, integrations.ErrFetch) {
		t.Fatalf("outage: %v", err)
	}
	g.TokenURL = "https://unknown.invalid/token"
	if err := g.TestCredentials(ctx); !errors.Is(err, integrations.ErrFetch) {
		t.Fatalf("unreachable: %v", err)
	}
	g.TokenURL = "://bad"
	if err := g.TestCredentials(ctx); err == nil {
		t.Fatal("bad URL accepted")
	}
	g.RevokeURL = "://bad"
	if err := g.Revoke(ctx, "x"); err == nil {
		t.Fatal("bad revoke URL accepted")
	}
	g.RevokeURL = "https://unknown.invalid/revoke"
	if err := g.Revoke(ctx, "x"); err == nil {
		t.Fatal("unreachable revoke accepted")
	}
	g.RevokeURL = f.URL("/nope")
	if err := g.Revoke(ctx, "x"); err == nil {
		t.Fatal("404 revoke accepted")
	}
	g.DriveURL = "://bad"
	if _, _, err := g.ExportPPTX(ctx, "t", "abcdefghijkl"); err == nil {
		t.Fatal("bad drive URL accepted")
	}
}

func TestGoogleFileID_Boundary(t *testing.T) {
	id := "1AbC-dEf_GhIjKlMnOp"
	for raw, want := range map[string]string{
		id: id,
		"https://docs.google.com/presentation/d/" + id + "/edit#slide=id.p":   id,
		"https://docs.google.com/presentation/u/1/d/" + id + "/edit":          id,
		" https://drive.google.com/file/d/" + id + "/view?usp=sharing ":       id,
		"https://drive.google.com/open?id=" + id:                              id,
		"https://DOCS.google.com/presentation/d/" + id:                        id,
		"http://docs.google.com/presentation/d/" + id:                         "",
		"https://evil.example/presentation/d/" + id:                           "",
		"https://user@docs.google.com/presentation/d/" + id:                   "",
		"https://docs.google.com/spreadsheets/d/" + id:                        "",
		"https://drive.google.com/open?id=short":                              "",
		"short":                                                               "",
		"https://docs.google.com/presentation/d/" + strings.Repeat("a", 2100): "",
		"%zz": "",
	} {
		got, err := integrations.GoogleFileID(raw)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("%q: %q %v", raw, got, err)
		}
	}
}
