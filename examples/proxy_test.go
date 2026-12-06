package examples

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// realtimeRoutes reads every Server-Sent Events (…/stream) and WebSocket
// (…/ws) route from the server's route table, with {placeholders} filled in.
func realtimeRoutes(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile("../internal/server/routes.go")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`"GET (/api/v1/[^" ]+/(?:stream|ws))"`)
	ph := regexp.MustCompile(`\{[a-z]+\}`)
	var out []string
	for _, m := range re.FindAllStringSubmatch(string(b), -1) {
		out = append(out, ph.ReplaceAllString(m[1], "x1"))
	}
	if len(out) < 10 {
		t.Fatalf("found only %d realtime routes: %v", len(out), out)
	}
	return out
}

func readExample(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestProxyExamples_CoverRealtimeRoutes checks that the nginx and Apache
// examples send every stream and WebSocket route through their unbuffered,
// long-timeout rules, so a new route cannot be forgotten in the examples.
func TestProxyExamples_CoverRealtimeRoutes(t *testing.T) {
	routes := realtimeRoutes(t)

	nginx := readExample(t, "nginx/plenum.conf")
	nm := regexp.MustCompile(`location ~ (\S+) \{`).FindStringSubmatch(nginx)
	if nm == nil {
		t.Fatal("nginx: no regex location for the streams")
	}
	nre := regexp.MustCompile(nm[1])

	apache := readExample(t, "apache/plenum.conf")
	var sse, ws *regexp.Regexp
	for _, m := range regexp.MustCompile(`(?m)^\s*ProxyPassMatch "([^"]+)"\s+"([^"]+)"(.*)$`).FindAllStringSubmatch(apache, -1) {
		re := regexp.MustCompile(m[1])
		opts := m[3]
		if !strings.Contains(opts, "timeout=3600") {
			t.Errorf("apache: %s without timeout=3600", m[1])
		}
		switch {
		case strings.HasSuffix(m[2], "/stream"):
			sse = re
			if !strings.Contains(opts, "flushpackets=on") {
				t.Errorf("apache: stream rule without flushpackets=on")
			}
		case strings.HasSuffix(m[2], "/ws"):
			ws = re
			if !strings.Contains(opts, "upgrade=websocket") {
				t.Errorf("apache: ws rule without upgrade=websocket")
			}
		}
	}
	if sse == nil || ws == nil {
		t.Fatal("apache: missing ProxyPassMatch for …/stream or …/ws")
	}
	for _, r := range routes {
		if !nre.MatchString(r) {
			t.Errorf("nginx: %s not matched by %s", r, nm[1])
		}
		want, other := sse, ws
		if strings.HasSuffix(r, "/ws") {
			want, other = ws, sse
		}
		if !want.MatchString(r) || other.MatchString(r) {
			t.Errorf("apache: %s not matched by exactly the right rule", r)
		}
	}
	for _, r := range []string{"/api/v1/presentations/x1", "/api/v1/streams", "/stream"} {
		if sse.MatchString(r) || ws.MatchString(r) {
			t.Errorf("apache: ordinary path %s caught by a stream rule", r)
		}
	}
}

// TestProxyExamples_Apache checks the settings INSTALLATION.md promises.
func TestProxyExamples_Apache(t *testing.T) {
	a := readExample(t, "apache/plenum.conf")
	// The stream rules must come before the general ProxyPass.
	if i, j := strings.Index(a, "ProxyPassMatch"), strings.Index(a, "ProxyPass        /"); i < 0 || j < 0 || i > j {
		t.Error("apache: ProxyPassMatch must precede ProxyPass /")
	}
	for _, want := range []string{
		"SSLEngine on",
		"/etc/letsencrypt/live/plenum.example.org/fullchain.pem",
		"ProxyPreserveHost On",
		"ProxyAddHeaders On",
		`RequestHeader set X-Forwarded-Proto "https"`,
		"LimitRequestBody 73400320",
		"RewriteCond %{HTTP:Content-Length} -gt73400320",
		"RewriteRule ^ - [R=413,L]",
		"acme-challenge",
		"no-gzip=1",
		"env=!plenum_stream",
		`server.trusted_proxies ["127.0.0.1/32"]`,
	} {
		if !strings.Contains(a, want) {
			t.Errorf("apache: missing %q", want)
		}
	}
	readme := readExample(t, "README.md")
	if !strings.Contains(readme, "(apache/plenum.conf)") {
		t.Error("examples/README.md does not list apache/plenum.conf")
	}
	inst := readExample(t, "../docs/INSTALLATION.md")
	if !strings.Contains(inst, "examples/apache/plenum.conf") {
		t.Error("INSTALLATION.md does not link the Apache example")
	}
}
