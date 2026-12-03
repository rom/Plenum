// Package integrations holds the server-side parts of the presentation
// tool and meeting integrations: manifest rendering and validation, the
// Teams and Google Slides packages, and the SSRF-safe downloader behind
// "Present in Plenum" (/present-from).
package integrations

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Fetch errors. Callers map them to HTTP statuses; none of them carries
// details of the remote server back to the user.
var (
	ErrBadURL     = errors.New("integrations: the link must be an https URL")
	ErrHost       = errors.New("integrations: this host is not allowed")
	ErrPrivate    = errors.New("integrations: the host resolves to a private or reserved address")
	ErrTooLarge   = errors.New("integrations: the file is too large")
	ErrFetch      = errors.New("integrations: the file could not be downloaded")
	ErrRedirects  = errors.New("integrations: too many redirects")
	errNoAddress  = errors.New("integrations: no address")
	maxRedirects  = 5
	maxURLLength  = 2048
	googleSlideRE = regexp.MustCompile(`^/presentation/d/([A-Za-z0-9_-]{10,200})(/.*)?$`)
)

// Fetcher downloads files from allow-listed https hosts. Every hop
// (including redirects) must be https, on an allow-listed host and resolve
// only to public unicast addresses; the connection is made to the address
// that was checked, so DNS rebinding cannot swap it afterwards. Proxies
// from the environment are ignored on purpose.
type Fetcher struct {
	AllowedHosts []string
	MaxBytes     int64
	Timeout      time.Duration
	// Resolver looks up host addresses (nil: net.DefaultResolver).
	Resolver interface {
		LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
	}
	// AddrAllowed decides whether an address may be dialled (nil:
	// PublicAddr). Tests point it at httptest servers on loopback.
	AddrAllowed func(netip.Addr) bool
	// RootCAs overrides the system roots (tests).
	RootCAs *x509.CertPool
	// AnyPort allows ports other than 443 (tests).
	AnyPort bool
}

// HostAllowed reports whether host matches the allow-list. "*.example.com"
// matches sub-domains of example.com but not example.com itself.
func HostAllowed(allowed []string, host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" {
		return false
	}
	for _, a := range allowed {
		if suffix, ok := strings.CutPrefix(a, "*."); ok {
			if strings.HasSuffix(host, "."+suffix) {
				return true
			}
		} else if host == a {
			return true
		}
	}
	return false
}

// PublicAddr reports whether ip is a public unicast address: not loopback,
// private (RFC 1918, ULA), link-local, CGNAT, multicast, unspecified,
// documentation, benchmarking or otherwise reserved.
func PublicAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

var reserved = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "255.255.255.255/32",
		"64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16", "fc00::/7", "fec0::/10",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// CheckURL parses and checks a link before anything is fetched.
func (f *Fetcher) CheckURL(raw string) (*url.URL, error) {
	if len(raw) > maxURLLength {
		return nil, ErrBadURL
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" {
		return nil, ErrBadURL
	}
	if p := u.Port(); p != "" && p != "443" && !f.AnyPort {
		return nil, ErrBadURL
	}
	if !HostAllowed(f.AllowedHosts, u.Hostname()) {
		return nil, ErrHost
	}
	if _, err := netip.ParseAddr(strings.Trim(u.Hostname(), "[]")); err == nil {
		return nil, ErrHost // literal addresses are never on the allow-list
	}
	u.Fragment = ""
	return u, nil
}

// ExportURL turns a Google Slides link into its PowerPoint export link;
// other links are returned unchanged.
func ExportURL(u *url.URL) *url.URL {
	if !strings.EqualFold(u.Hostname(), "docs.google.com") {
		return u
	}
	m := googleSlideRE.FindStringSubmatch(u.Path)
	if m == nil {
		return u
	}
	out := *u
	out.Path = "/presentation/d/" + m[1] + "/export/pptx"
	out.RawPath, out.RawQuery, out.Fragment, out.RawFragment = "", "", "", ""
	return &out
}

func (f *Fetcher) allowedAddr(ip netip.Addr) bool {
	if f.AddrAllowed != nil {
		return f.AddrAllowed(ip)
	}
	return PublicAddr(ip)
}

// dial resolves host, refuses any non-public address and connects to the
// checked address.
func (f *Fetcher) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var res interface {
		LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
	} = net.DefaultResolver
	if f.Resolver != nil {
		res = f.Resolver
	}
	ips, err := res.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, errNoAddress
	}
	for _, ip := range ips {
		if !f.allowedAddr(ip) {
			return nil, ErrPrivate
		}
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	var last error
	for _, ip := range ips {
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	return nil, last
}

func (f *Fetcher) client() *http.Client {
	tr := &http.Transport{
		Proxy:                  nil,
		DialContext:            f.dial,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: f.RootCAs},
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  f.Timeout,
		MaxResponseHeaderBytes: 64 << 10,
		DisableKeepAlives:      true,
		ForceAttemptHTTP2:      true,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   f.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return ErrRedirects
			}
			if _, err := f.CheckURL(req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
}

// Client returns an HTTP client with the fetcher's protections: public
// addresses only, no proxies, timeouts, and redirects only to https
// allow-listed hosts. Callers check the first URL themselves.
func (f *Fetcher) Client() *http.Client { return f.client() }

// StatusError is a non-200 answer of the remote server.
type StatusError struct{ Code int }

func (e *StatusError) Error() string { return fmt.Sprintf("status %d", e.Code) }

// Fetch downloads u (already checked with CheckURL) up to MaxBytes.
func (f *Fetcher) Fetch(ctx context.Context, u *url.URL) ([]byte, error) {
	return f.FetchWith(ctx, u, http.Header{
		"User-Agent": {"Plenum-PresentFrom/1"},
		"Accept":     {"application/vnd.openxmlformats-officedocument.presentationml.presentation, application/octet-stream;q=0.9, */*;q=0.1"},
	})
}

// FetchWith is Fetch with the given request headers (for example a bearer
// token, which the HTTP client drops on redirects to another host). A
// non-200 answer is an ErrFetch that wraps a *StatusError.
func (f *Fetcher) FetchWith(ctx context.Context, u *url.URL, h http.Header) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrBadURL
	}
	for k, v := range h {
		req.Header[k] = v
	}
	resp, err := f.client().Do(req)
	if err != nil {
		for _, e := range []error{ErrBadURL, ErrHost, ErrPrivate, ErrRedirects} {
			if errors.Is(err, e) {
				return nil, e
			}
		}
		return nil, fmt.Errorf("%w: %v", ErrFetch, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %w", ErrFetch, &StatusError{Code: resp.StatusCode})
	}
	if resp.ContentLength > f.MaxBytes {
		return nil, ErrTooLarge
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, f.MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFetch, err)
	}
	if int64(len(b)) > f.MaxBytes {
		return nil, ErrTooLarge
	}
	return b, nil
}
