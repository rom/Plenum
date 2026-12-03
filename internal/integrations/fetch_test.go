package integrations

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

// fakeDNS resolves test host names; tests never touch the network.
type fakeDNS map[string][]string

func (d fakeDNS) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	v, ok := d[host]
	if !ok {
		return nil, errors.New("no such host")
	}
	var out []netip.Addr
	for _, s := range v {
		out = append(out, netip.MustParseAddr(s))
	}
	return out, nil
}

func loopbackOnly(ip netip.Addr) bool { return ip.Unmap() == netip.MustParseAddr("127.0.0.1") }

// testFetcher talks to an httptest TLS server reachable as
// example.com (the name in httptest's certificate).
func testFetcher(ts *httptest.Server, dns fakeDNS) *Fetcher {
	if dns == nil {
		dns = fakeDNS{}
	}
	if _, ok := dns["example.com"]; !ok {
		dns["example.com"] = []string{"127.0.0.1"}
	}
	return &Fetcher{
		AllowedHosts: []string{"example.com", "*.example.com"},
		MaxBytes:     1 << 20,
		Timeout:      2 * time.Second,
		Resolver:     dns,
		AddrAllowed:  loopbackOnly,
		RootCAs:      ts.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs,
		AnyPort:      true,
	}
}

func hostURL(ts *httptest.Server, host, p string) string {
	u, _ := url.Parse(ts.URL)
	return "https://" + host + ":" + u.Port() + p
}

func mustCheck(t *testing.T, f *Fetcher, raw string) *url.URL {
	t.Helper()
	u, err := f.CheckURL(raw)
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return u
}

func TestHostAllowed_Logic(t *testing.T) {
	list := []string{"docs.google.com", "*.googleusercontent.com"}
	for host, want := range map[string]bool{
		"docs.google.com": true, "DOCS.google.com.": true, "a.googleusercontent.com": true, "x.y.googleusercontent.com": true,
		"googleusercontent.com": false, "evilgoogleusercontent.com": false, "docs.google.com.evil.example": false,
		"google.com": false, "": false,
	} {
		if HostAllowed(list, host) != want {
			t.Errorf("%q: want %v", host, want)
		}
	}
}

func TestPublicAddr_Security(t *testing.T) {
	for s, want := range map[string]bool{
		"8.8.8.8": true, "2606:4700::1111": true, "142.250.74.14": true,
		"127.0.0.1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "0.1.2.3": false, "224.0.0.1": false, "255.255.255.255": false,
		"192.0.2.1": false, "198.18.0.1": false, "240.0.0.1": false, "::1": false, "::": false, "fe80::1": false,
		"fc00::1": false, "fd12::1": false, "ff02::1": false, "::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false,
		"64:ff9b::a00:1": false, "2001:db8::1": false, "2002:a00:1::": false,
	} {
		if PublicAddr(netip.MustParseAddr(s)) != want {
			t.Errorf("%s: want %v", s, want)
		}
	}
	if PublicAddr(netip.Addr{}) {
		t.Error("zero address")
	}
}

func TestCheckURL_Security(t *testing.T) {
	f := &Fetcher{AllowedHosts: []string{"docs.google.com", "*.example.com"}}
	for raw, want := range map[string]error{
		"https://docs.google.com/presentation/d/abc/edit":      nil,
		"https://docs.google.com:443/presentation":             nil,
		"  https://a.example.com/deck.pptx#frag  ":             nil,
		"http://docs.google.com/presentation":                  ErrBadURL,
		"ftp://docs.google.com/x":                              ErrBadURL,
		"https://user:pw@docs.google.com/x":                    ErrBadURL,
		"https://docs.google.com:8443/x":                       ErrBadURL,
		"https:docs.google.com":                                ErrBadURL,
		"//docs.google.com/x":                                  ErrBadURL,
		"https://evil.example/x":                               ErrHost,
		"https://docs.google.com.evil.example/x":               ErrHost,
		"https://127.0.0.1/x":                                  ErrHost,
		"https://[::1]/x":                                      ErrHost,
		"https://%zz":                                          ErrBadURL,
		"https://docs.google.com/" + strings.Repeat("a", 2100): ErrBadURL,
	} {
		_, err := f.CheckURL(raw)
		if !errors.Is(err, want) && !(want == nil && err == nil) {
			t.Errorf("%q: %v, want %v", raw, err, want)
		}
	}
	u := mustCheck(t, f, "https://a.example.com/deck.pptx#frag")
	if u.Fragment != "" {
		t.Error("fragment kept")
	}
	// Literal addresses are refused even when someone allow-lists them.
	g := &Fetcher{AllowedHosts: []string{"127.0.0.1"}}
	if _, err := g.CheckURL("https://127.0.0.1/x"); !errors.Is(err, ErrHost) {
		t.Errorf("literal: %v", err)
	}
}

func TestExportURL_Logic(t *testing.T) {
	for in, want := range map[string]string{
		"https://docs.google.com/presentation/d/1AbCdEfGhIjKlMn_-op/edit?usp=sharing#slide=id.p": "https://docs.google.com/presentation/d/1AbCdEfGhIjKlMn_-op/export/pptx",
		"https://docs.google.com/presentation/d/1AbCdEfGhIjKlMn_-op":                             "https://docs.google.com/presentation/d/1AbCdEfGhIjKlMn_-op/export/pptx",
		"https://docs.google.com/document/d/1AbCdEfGhIjKlMn/edit":                                "https://docs.google.com/document/d/1AbCdEfGhIjKlMn/edit",
		"https://files.example.com/deck.pptx?x=1":                                                "https://files.example.com/deck.pptx?x=1",
	} {
		u, _ := url.Parse(in)
		if got := ExportURL(u).String(); got != want {
			t.Errorf("%s → %s", in, got)
		}
	}
}

func TestFetch_LogicDownloadsAndFollowsAllowedRedirect(t *testing.T) {
	var ts *httptest.Server
	ts = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, hostURL(ts, "cdn.example.com", "/file"), http.StatusFound)
		case "/file":
			if r.Header.Get("User-Agent") == "" || r.Header.Get("Cookie") != "" {
				w.WriteHeader(400)
				return
			}
			_, _ = w.Write([]byte("PK\x03\x04deck"))
		}
	}))
	defer ts.Close()
	f := testFetcher(ts, fakeDNS{"cdn.example.com": {"127.0.0.1"}})
	b, err := f.Fetch(context.Background(), mustCheck(t, f, hostURL(ts, "example.com", "/start")))
	if err != nil || string(b) != "PK\x03\x04deck" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestFetch_SecurityRedirects(t *testing.T) {
	var ts *httptest.Server
	ts = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/to-http":
			http.Redirect(w, r, "http://example.com/file", http.StatusFound)
		case "/to-other":
			http.Redirect(w, r, hostURL(ts, "evil.test", "/file"), http.StatusFound)
		case "/to-private":
			http.Redirect(w, r, hostURL(ts, "internal.example.com", "/file"), http.StatusFound)
		case "/to-ip":
			http.Redirect(w, r, "https://169.254.169.254/latest/meta-data", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		}
	}))
	defer ts.Close()
	// internal.example.com is allow-listed by name but resolves to a
	// private address: the dialler refuses it (DNS-based SSRF).
	f := testFetcher(ts, fakeDNS{"internal.example.com": {"10.0.0.5"}})
	for p, want := range map[string]error{
		"/to-http": ErrBadURL, "/to-other": ErrHost, "/to-private": ErrPrivate, "/to-ip": ErrHost, "/loop": ErrRedirects,
	} {
		_, err := f.Fetch(context.Background(), mustCheck(t, f, hostURL(ts, "example.com", p)))
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", p, err, want)
		}
	}
}

func TestFetch_SecurityPrivateResolution(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("x")) }))
	defer ts.Close()
	// A name with one public and one private address is refused as a
	// whole; the default policy (no AddrAllowed) refuses loopback.
	f := testFetcher(ts, fakeDNS{"mixed.example.com": {"8.8.8.8", "10.0.0.1"}, "empty.example.com": {}})
	for host, want := range map[string]error{"mixed.example.com": ErrPrivate, "empty.example.com": ErrFetch, "unknown.example.com": ErrFetch} {
		if _, err := f.Fetch(context.Background(), mustCheck(t, f, hostURL(ts, host, "/"))); !errors.Is(err, want) {
			t.Errorf("%s: %v", host, err)
		}
	}
	f.AddrAllowed = nil
	if _, err := f.Fetch(context.Background(), mustCheck(t, f, hostURL(ts, "example.com", "/"))); !errors.Is(err, ErrPrivate) {
		t.Errorf("loopback with default policy: %v", err)
	}
}

func TestFetch_SizeLimits(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		big := strings.Repeat("a", 2048)
		switch r.URL.Path {
		case "/declared":
			w.Header().Set("Content-Length", "2048")
			_, _ = w.Write([]byte(big))
		case "/chunked":
			w.(http.Flusher).Flush() // no Content-Length
			_, _ = w.Write([]byte(big))
		case "/exact":
			_, _ = w.Write([]byte(big[:1024]))
		}
	}))
	defer ts.Close()
	f := testFetcher(ts, nil)
	f.MaxBytes = 1024
	for p, want := range map[string]error{"/declared": ErrTooLarge, "/chunked": ErrTooLarge, "/exact": nil} {
		b, err := f.Fetch(context.Background(), mustCheck(t, f, hostURL(ts, "example.com", p)))
		if !errors.Is(err, want) && !(want == nil && err == nil) {
			t.Errorf("%s: %v", p, err)
		}
		if want == nil && len(b) != 1024 {
			t.Errorf("%s: %d bytes", p, len(b))
		}
	}
}

func TestFetch_ResilienceStatusAndTimeout(t *testing.T) {
	release := make(chan struct{})
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/missing":
			http.NotFound(w, r)
		case "/slow":
			select {
			case <-release:
			case <-r.Context().Done():
			}
			// Never answer: returning normally would send an empty 200,
			// which can reach the client just as its timeout fires.
			panic(http.ErrAbortHandler)
		}
	}))
	defer ts.Close()
	defer close(release)
	f := testFetcher(ts, nil)
	f.Timeout = 200 * time.Millisecond
	for _, p := range []string{"/missing", "/slow"} {
		start := time.Now()
		_, err := f.Fetch(context.Background(), mustCheck(t, f, hostURL(ts, "example.com", p)))
		if !errors.Is(err, ErrFetch) || time.Since(start) > 2*time.Second {
			t.Errorf("%s: %v after %v", p, err, time.Since(start))
		}
	}
	// A server that is not there.
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	_, port, _ := net.SplitHostPort(addr)
	if _, err := f.Fetch(context.Background(), mustCheck(t, f, "https://example.com:"+port+"/")); !errors.Is(err, ErrFetch) {
		t.Errorf("closed port: %v", err)
	}
	if _, err := f.Fetch(context.Background(), &url.URL{Scheme: "https", Host: "example.com", Path: "/\x7f"}); err == nil {
		t.Error("bad request accepted")
	}
}
