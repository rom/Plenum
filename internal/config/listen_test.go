package config

import (
	"strings"
	"testing"
)

func port(n int) *int { return &n }

func TestApplyListen(t *testing.T) {
	cases := []struct {
		name       string
		listen     string // starting server.listen
		publicURL  string // starting server.public_url
		o          ListenOverride
		wantListen string
		wantURL    string
		wantErr    string
	}{
		{name: "no override is a no-op", wantListen: "127.0.0.1:8080", wantURL: "http://localhost:8080"},
		{name: "port only; localhost public URL follows", o: ListenOverride{Port: port(9000)}, wantListen: "127.0.0.1:9000", wantURL: "http://localhost:9000"},
		{name: "address only keeps port", o: ListenOverride{Address: "0.0.0.0"}, wantListen: "0.0.0.0:8080", wantURL: "http://localhost:8080"},
		{name: "address and port", o: ListenOverride{Address: "192.0.2.10", Port: port(443)}, wantListen: "192.0.2.10:443", wantURL: "http://localhost:443"},
		{name: "IPv6 address, bracketed or not", o: ListenOverride{Address: "[::1]", Port: port(8081)}, wantListen: "[::1]:8081", wantURL: "http://localhost:8081"},
		{name: "IPv6 any", o: ListenOverride{Address: "::"}, wantListen: "[::]:8080", wantURL: "http://localhost:8080"},
		{name: "empty host via -listen means all interfaces", o: ListenOverride{Listen: ":7000"}, wantListen: ":7000", wantURL: "http://localhost:7000"},
		{name: "full listen", o: ListenOverride{Listen: "0.0.0.0:8443"}, wantListen: "0.0.0.0:8443", wantURL: "http://localhost:8443"},
		{name: "host name", o: ListenOverride{Address: "plenum.internal"}, wantListen: "plenum.internal:8080", wantURL: "http://localhost:8080"},
		{name: "port 0 picks a free port; public URL untouched", o: ListenOverride{Port: port(0)}, wantListen: "127.0.0.1:0", wantURL: "http://localhost:8080"},
		{name: "explicit public URL wins, trailing slash trimmed", o: ListenOverride{Port: port(9000), PublicURL: "https://live.example.org/"}, wantListen: "127.0.0.1:9000", wantURL: "https://live.example.org"},
		{name: "non-local public URL does not follow the port", publicURL: "https://live.example.org", o: ListenOverride{Port: port(9000)}, wantListen: "127.0.0.1:9000", wantURL: "https://live.example.org"},
		{name: "127.0.0.1 public URL follows", publicURL: "http://127.0.0.1:8080", o: ListenOverride{Port: port(9001)}, wantListen: "127.0.0.1:9001", wantURL: "http://127.0.0.1:9001"},
		{name: "public URL on another port does not follow", publicURL: "http://localhost:3000", o: ListenOverride{Port: port(9001)}, wantListen: "127.0.0.1:9001", wantURL: "http://localhost:3000"},
		{name: "boundary: port 65535", o: ListenOverride{Port: port(65535)}, wantListen: "127.0.0.1:65535", wantURL: "http://localhost:65535"},
		{name: "whitespace trimmed", o: ListenOverride{Listen: " 0.0.0.0:81 "}, wantListen: "0.0.0.0:81", wantURL: "http://localhost:81"},

		{name: "negative: listen and port together", o: ListenOverride{Listen: "0.0.0.0:1", Port: port(2)}, wantErr: "not both"},
		{name: "negative: listen and address together", o: ListenOverride{Listen: "0.0.0.0:1", Address: "::"}, wantErr: "not both"},
		{name: "boundary: port 65536", o: ListenOverride{Port: port(65536)}, wantErr: "0 to 65535"},
		{name: "boundary: port -1", o: ListenOverride{Port: port(-1)}, wantErr: "0 to 65535"},
		{name: "malformed: listen without port", o: ListenOverride{Listen: "0.0.0.0"}, wantErr: "host:port"},
		{name: "malformed: listen with text port", o: ListenOverride{Listen: "0.0.0.0:http"}, wantErr: "0 to 65535"},
		{name: "malformed: listen with bad host", o: ListenOverride{Listen: "bad host:80"}, wantErr: "host name"},
		{name: "malformed: address with space", o: ListenOverride{Address: "bad host"}, wantErr: "host name"},
		{name: "malformed: address with port", o: ListenOverride{Address: "1.2.3.4:80"}, wantErr: "host name"},
		{name: "malformed: label starting with dash", o: ListenOverride{Address: "-a.example"}, wantErr: "host name"},
		{name: "malformed: empty label", o: ListenOverride{Address: "a..b"}, wantErr: "host name"},
		{name: "size: label too long", o: ListenOverride{Address: strings.Repeat("a", 64)}, wantErr: "host name"},
		{name: "size: host name too long", o: ListenOverride{Address: strings.Repeat("a.", 127) + "aa"}, wantErr: "too long"},
		{name: "malformed: relative public URL", o: ListenOverride{PublicURL: "/join"}, wantErr: "absolute http(s)"},
		{name: "malformed: ftp public URL", o: ListenOverride{PublicURL: "ftp://x"}, wantErr: "absolute http(s)"},
		{name: "unexpected: broken configured listen", listen: "nonsense", o: ListenOverride{Port: port(1)}, wantErr: "server.listen"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := Default()
			if tc.listen != "" {
				c.Server.Listen = tc.listen
			}
			if tc.publicURL != "" {
				c.Server.PublicURL = tc.publicURL
			}
			err := c.ApplyListen(tc.o)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.Server.Listen != tc.wantListen || c.Server.PublicURL != tc.wantURL {
				t.Fatalf("got listen=%q public_url=%q, want %q %q", c.Server.Listen, c.Server.PublicURL, tc.wantListen, tc.wantURL)
			}
		})
	}
}

func TestListenOverrideEmpty(t *testing.T) {
	if !(ListenOverride{}).Empty() || (ListenOverride{Port: port(0)}).Empty() {
		t.Fatal("Empty must treat an explicit port 0 as given")
	}
}
