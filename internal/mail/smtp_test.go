package mail

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP is a tiny SMTP server for tests: EHLO, optional STARTTLS or
// implicit TLS, AUTH PLAIN, MAIL, RCPT, DATA, QUIT.
type fakeSMTP struct {
	t        *testing.T
	ln       net.Listener
	tlsCfg   *tls.Config
	starttls bool // advertise STARTTLS
	implicit bool // TLS from the first byte
	authUser string
	authPass string
	stall    bool // accept but never greet
	rejectTo string
	mu       sync.Mutex
	got      []received
	authed   []string
}

type received struct {
	from, to string
	data     string
	tls      bool
}

func selfSigned(t *testing.T) (*tls.Config, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}, pool
}

func startSMTP(t *testing.T, f *fakeSMTP) (host string, port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f.t, f.ln = t, ln
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	a := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", a.Port
}

func (f *fakeSMTP) serve(c net.Conn) {
	defer c.Close()
	if f.stall {
		_, _ = io.Copy(io.Discard, c)
		return
	}
	secure := false
	if f.implicit {
		tc := tls.Server(c, f.tlsCfg)
		if tc.Handshake() != nil {
			return
		}
		c, secure = tc, true
	}
	r := bufio.NewReader(c)
	w := func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
	w("220 fake ESMTP")
	var cur received
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		cmd := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(cmd, "EHLO"):
			ext := []string{"250-fake"}
			if f.starttls && !secure {
				ext = append(ext, "250-STARTTLS")
			}
			if f.authUser != "" {
				ext = append(ext, "250-AUTH PLAIN")
			}
			ext = append(ext, "250 8BITMIME")
			w(strings.Join(ext, "\r\n"))
		case cmd == "STARTTLS":
			w("220 go ahead")
			tc := tls.Server(c, f.tlsCfg)
			if tc.Handshake() != nil {
				return
			}
			c, secure = tc, true
			r = bufio.NewReader(c)
		case strings.HasPrefix(cmd, "AUTH PLAIN"):
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(line[len("AUTH PLAIN"):]))
			parts := strings.Split(string(raw), "\x00")
			if len(parts) == 3 && parts[1] == f.authUser && parts[2] == f.authPass {
				f.mu.Lock()
				f.authed = append(f.authed, parts[1])
				f.mu.Unlock()
				w("235 ok")
			} else {
				w("535 bad credentials")
			}
		case strings.HasPrefix(cmd, "MAIL FROM:"):
			cur = received{from: line[10:], tls: secure}
			w("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO:"):
			if f.rejectTo != "" && strings.Contains(line, f.rejectTo) {
				w("550 no such user")
				continue
			}
			cur.to = line[8:]
			w("250 ok")
		case cmd == "DATA":
			w("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			cur.data = b.String()
			f.mu.Lock()
			f.got = append(f.got, cur)
			f.mu.Unlock()
			w("250 queued")
		case cmd == "QUIT":
			w("221 bye")
			return
		default:
			w("250 ok")
		}
	}
}

func (f *fakeSMTP) messages() []received {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]received(nil), f.got...)
}

var testMsg = Message{To: "ada@example.com", Subject: "Hej “åäö” – test", Text: "Plain body åäö\nline 2", HTML: "<p>Html body åäö</p>"}

func newTestSMTP(t *testing.T, host string, port int, sec, user, pass string, pool *x509.CertPool) *SMTP {
	t.Helper()
	s, err := NewSMTP(SMTPConfig{Host: host, Port: port, Username: user, Password: pass, From: "Plenum <noreply@plenum.test>",
		Security: sec, Timeout: 3 * time.Second, TLSConfig: &tls.Config{RootCAs: pool, ServerName: "localhost", MinVersion: tls.VersionTLS12}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSMTP_StartTLSWithAuth(t *testing.T) {
	cfg, pool := selfSigned(t)
	f := &fakeSMTP{tlsCfg: cfg, starttls: true, authUser: "plenum", authPass: "pw"}
	host, port := startSMTP(t, f)
	s := newTestSMTP(t, host, port, "starttls", "plenum", "pw", pool)
	if err := s.Send(context.Background(), testMsg); err != nil {
		t.Fatal(err)
	}
	got := f.messages()
	if len(got) != 1 || !got[0].tls || !strings.Contains(got[0].to, "ada@example.com") || !strings.Contains(got[0].from, "noreply@plenum.test") {
		t.Fatalf("received %+v", got)
	}
	checkMIME(t, got[0].data)
}

func checkMIME(t *testing.T, data string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	dec := new(mime.WordDecoder)
	subj, err := dec.DecodeHeader(m.Header.Get("Subject"))
	if err != nil || subj != testMsg.Subject {
		t.Fatalf("subject %q %v", subj, err)
	}
	if m.Header.Get("Auto-Submitted") != "auto-generated" || m.Header.Get("Message-Id") == "" || m.Header.Get("Date") == "" {
		t.Fatalf("headers %v", m.Header)
	}
	_, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	mr := multipart.NewReader(m.Body, params["boundary"])
	var parts []string
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(quotedprintable.NewReader(p))
		parts = append(parts, p.Header.Get("Content-Type")+"|"+strings.ReplaceAll(string(b), "\r\n", "\n"))
	}
	if len(parts) != 2 || parts[0] != "text/plain; charset=utf-8|"+testMsg.Text || parts[1] != "text/html; charset=utf-8|"+testMsg.HTML {
		t.Fatalf("parts %q", parts)
	}
}

func TestSMTP_ImplicitTLS(t *testing.T) {
	cfg, pool := selfSigned(t)
	f := &fakeSMTP{tlsCfg: cfg, implicit: true}
	host, port := startSMTP(t, f)
	if err := newTestSMTP(t, host, port, "tls", "", "", pool).Send(context.Background(), testMsg); err != nil {
		t.Fatal(err)
	}
	if got := f.messages(); len(got) != 1 || !got[0].tls {
		t.Fatalf("%+v", got)
	}
	// An untrusted certificate is refused.
	if err := newTestSMTP(t, host, port, "tls", "", "", x509.NewCertPool()).Send(context.Background(), testMsg); err == nil {
		t.Fatal("untrusted certificate accepted")
	}
}

func TestSMTP_PlainLocalRelay(t *testing.T) {
	f := &fakeSMTP{}
	host, port := startSMTP(t, f)
	s := newTestSMTP(t, host, port, "none", "", "", nil)
	msg := testMsg
	msg.HTML = ""
	if err := s.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if got := f.messages(); len(got) != 1 || got[0].tls || strings.Contains(got[0].data, "text/html") {
		t.Fatalf("%+v", got)
	}
}

func TestSMTP_Negative(t *testing.T) {
	cfg, pool := selfSigned(t)
	ctx := context.Background()
	// STARTTLS required but not offered: no silent downgrade.
	f := &fakeSMTP{tlsCfg: cfg}
	host, port := startSMTP(t, f)
	if err := newTestSMTP(t, host, port, "starttls", "", "", pool).Send(ctx, testMsg); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("downgrade: %v", err)
	}
	// Credentials configured but the server offers no AUTH.
	f2 := &fakeSMTP{tlsCfg: cfg, starttls: true}
	host, port = startSMTP(t, f2)
	if err := newTestSMTP(t, host, port, "starttls", "u", "p", pool).Send(ctx, testMsg); err == nil || !strings.Contains(err.Error(), "AUTH") {
		t.Fatalf("no auth: %v", err)
	}
	// Wrong password.
	f3 := &fakeSMTP{tlsCfg: cfg, starttls: true, authUser: "u", authPass: "right"}
	host, port = startSMTP(t, f3)
	if err := newTestSMTP(t, host, port, "starttls", "u", "wrong", pool).Send(ctx, testMsg); err == nil {
		t.Fatal("bad credentials accepted")
	}
	// Recipient refused.
	f4 := &fakeSMTP{rejectTo: "ada@"}
	host, port = startSMTP(t, f4)
	if err := newTestSMTP(t, host, port, "none", "", "", nil).Send(ctx, testMsg); err == nil {
		t.Fatal("rejected recipient")
	}
	// A server that never answers hits the timeout.
	f5 := &fakeSMTP{stall: true}
	host, port = startSMTP(t, f5)
	s := newTestSMTP(t, host, port, "none", "", "", nil)
	s.cfg.Timeout = 200 * time.Millisecond
	start := time.Now()
	if err := s.Send(ctx, testMsg); err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("stall: %v after %v", err, time.Since(start))
	}
	// Nothing listening.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if err := newTestSMTP(t, "127.0.0.1", closed, "none", "", "", nil).Send(ctx, testMsg); err == nil {
		t.Fatal("connect to closed port")
	}
	// Header injection never reaches the wire.
	for _, bad := range []Message{{To: "a@b.se\r\nBcc: x@y.se", Subject: "s"}, {To: "a@b.se", Subject: "s\r\nBcc: x@y.se"},
		{To: "", Subject: "s"}, {To: "no-at-sign", Subject: "s"}, {To: "a@b.se, c@d.se", Subject: "s"}, {To: "<a@b.se>", Subject: "s"}} {
		if err := newTestSMTP(t, "127.0.0.1", closed, "none", "", "", nil).Send(ctx, bad); err != ErrInvalid {
			t.Errorf("%q: %v", bad.To, err)
		}
	}
	if err := newTestSMTP(t, "127.0.0.1", closed, "none", "", "", nil).Send(ctx, Message{To: "@", Subject: "s"}); err != ErrInvalid {
		t.Errorf("unparseable address: %v", err)
	}
}

func TestNewSMTP_Negative(t *testing.T) {
	if _, err := NewSMTP(SMTPConfig{From: "nope", Security: "tls"}); err == nil {
		t.Fatal("bad from")
	}
	if _, err := NewSMTP(SMTPConfig{From: "a@b.se", Security: "ssl"}); err == nil {
		t.Fatal("bad security")
	}
	s, err := NewSMTP(SMTPConfig{Host: "h", From: "a@b.se", Security: "tls"})
	if err != nil || s.cfg.Timeout != 15*time.Second || s.tlsConfig().ServerName != "h" || s.tlsConfig().MinVersion != tls.VersionTLS12 {
		t.Fatalf("defaults %v %+v", err, s)
	}
}
