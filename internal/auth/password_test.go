package auth

import (
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
)

// cheapHash builds an encoded argon2id hash with tiny parameters so tests stay fast.
func cheapHash(pw string, m, t uint32, p uint8) string {
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte(pw), salt, t, m, p, 32)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, m, t, p,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

func TestHashPassword_Logical(t *testing.T) {
	h, err := HashPassword("Correct-Horse-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Errorf("format: %s", h)
	}
	if !VerifyPassword(h, "Correct-Horse-1") {
		t.Error("correct password rejected")
	}
	if VerifyPassword(h, "correct-horse-1") || VerifyPassword(h, "Correct-Horse-1 ") || VerifyPassword(h, "") {
		t.Error("wrong password accepted")
	}
	h2, _ := HashPassword("Correct-Horse-1")
	if h == h2 {
		t.Error("salt not random")
	}
}

func TestVerifyPassword_Encoding(t *testing.T) {
	for _, pw := range []string{"Räksmörgås-ÆØÅ", "🔐🔑emoji", "مرحبا", "a\u200bb", "nul\x00inside", "\xff\xfe"} {
		h := cheapHash(pw, 64, 1, 1)
		if !verify(h, pw) {
			t.Errorf("%q rejected", pw)
		}
	}
	// Unicode normalisation is not applied: NFC and NFD differ.
	if verify(cheapHash("å", 64, 1, 1), "å") {
		t.Error("NFD matched NFC (unexpected normalisation)")
	}
	// NUL is significant: no C-string truncation.
	if verify(cheapHash("abc\x00def", 64, 1, 1), "abc") {
		t.Error("NUL truncation")
	}
}

func TestVerifyPassword_Malformed(t *testing.T) {
	good := cheapHash("pw", 64, 1, 1)
	parts := strings.Split(good, "$")
	join := func(p []string) string { return strings.Join(p, "$") }
	with := func(i int, v string) string { c := append([]string(nil), parts...); c[i] = v; return join(c) }
	cases := map[string]string{
		"empty fields":   "$$$$$",
		"garbage":        "not-a-hash",
		"bcrypt":         "$2a$10$abcdefghijklmnopqrstuuJ8gH7r8RZpT8lQe7aYz6lTxS0lW5pW",
		"argon2i":        with(1, "argon2i"),
		"too few parts":  join(parts[:5]),
		"too many parts": good + "$x",
		"bad params":     with(3, "m=x,t=1,p=1"),
		"bad salt":       with(4, "!!!"),
		"bad key":        with(5, "!!!"),
		"empty key":      with(5, ""),
		"key too long":   with(5, base64.RawStdEncoding.EncodeToString(make([]byte, 65))),
		"truncated key":  with(5, parts[5][:len(parts[5])/2]),
		"padded base64":  with(4, parts[4]+"=="),
	}
	for name, enc := range cases {
		if verify(enc, "pw") {
			t.Errorf("%s: accepted %q", name, enc)
		}
	}
	if !verify(good, "pw") {
		t.Fatal("control hash rejected")
	}
}

func TestVerifyPassword_Security_ParamDoS(t *testing.T) {
	// Each of these would cost absurd CPU/RAM (or panic) if honoured.
	for _, params := range []string{
		"m=1048577,t=1,p=1", "m=4294967295,t=1,p=1", "m=64,t=21,p=1", "m=64,t=4294967295,p=1",
		"m=64,t=1,p=0", "m=64,t=1,p=17", "m=64,t=1,p=255", "m=64,t=1,p=256", "m=64,t=0,p=1",
		"m=-1,t=1,p=1",
	} {
		enc := "$argon2id$v=19$" + params + "$MDEyMzQ1Njc4OWFiY2RlZg$" + base64.RawStdEncoding.EncodeToString(make([]byte, 32))
		start := time.Now()
		if verify(enc, "pw") {
			t.Errorf("%s accepted", params)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%s took %v", params, d)
		}
	}
	// Boundary: the largest accepted parameters are still honoured.
	if !verify(cheapHash("pw", 64, 20, 16), "pw") {
		t.Error("t=20,p=16 rejected")
	}
}

func median(ds []time.Duration) time.Duration {
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	return ds[len(ds)/2]
}

func TestVerifyPassword_Security_TimingEqualised(t *testing.T) {
	real, err := HashPassword("Some-Password-1")
	if err != nil {
		t.Fatal(err)
	}
	var known, unknown []time.Duration
	for i := 0; i < 3; i++ {
		s := time.Now()
		VerifyPassword(real, "wrong")
		known = append(known, time.Since(s))
		s = time.Now()
		if VerifyPassword("", "wrong") {
			t.Fatal("empty hash verified")
		}
		unknown = append(unknown, time.Since(s))
	}
	k, u := median(known), median(unknown)
	// The unknown-user path must do comparable argon2 work, not return instantly.
	if u < k/3 {
		t.Errorf("unknown-account verify too fast: %v vs %v", u, k)
	}
	if dummyHash == "" {
		t.Error("dummy hash not initialised")
	}
}

func TestCheckPasswordPolicy(t *testing.T) {
	ok := []string{"Abcdefghijkl", "abcdefghij12", "åäöåäöåäöåä1", "correct horse battery", "😀😀😀😀😀😀😀😀😀😀😀a"}
	for _, pw := range ok {
		if err := CheckPasswordPolicy(pw, 12); err != nil {
			t.Errorf("%q: %v", pw, err)
		}
	}
	bad := []string{"", "Short1!", "abcdefghijkl", "ABCDEFGHIJKL", "123456789012", "Password1234", "PASSWORD1234",
		"administrator", strings.Repeat("aA", 513), "åäöåäöåäöåä"}
	for _, pw := range bad {
		if err := CheckPasswordPolicy(pw, 12); !errors.Is(err, ErrWeakPassword) {
			t.Errorf("%q accepted: %v", pw, err)
		}
	}
	// Boundary: rune length, not bytes.
	if CheckPasswordPolicy("åäöåäöåäöå1", 12) == nil {
		t.Error("11 runes accepted for minLen 12")
	}
	if CheckPasswordPolicy(strings.Repeat("aA", 512), 12) != nil {
		t.Error("1024 bytes rejected")
	}
}

func TestRandomToken_HashToken(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		tok := RandomToken(32)
		if len(tok) != 43 || strings.ContainsAny(tok, "+/=") || seen[tok] {
			t.Fatalf("bad token %q", tok)
		}
		seen[tok] = true
	}
	if RandomToken(0) != "" {
		t.Error("zero-length token")
	}
	if HashToken("abc") != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Error("HashToken is not hex SHA-256")
	}
}

func TestRBAC(t *testing.T) {
	if !Can("admin", PermUserManage) || !Can("auditor", PermAuditRead) || !Can("presenter", PermPresentationOwn) {
		t.Error("expected permission missing")
	}
	if Can("presenter", PermUserManage) || Can("auditor", PermPresentationOwn) || Can("", PermAuditRead) || Can("ADMIN", PermUserManage) {
		t.Error("privilege escalation")
	}
	p := PermissionsOf("presenter")
	p[0] = PermUserManage // mutating the copy must not grant anything
	if Can("presenter", PermUserManage) {
		t.Error("PermissionsOf returned shared slice")
	}
	if got := PermissionsOf("nobody"); got == nil || len(got) != 0 {
		t.Errorf("unknown role: %#v", got)
	}
}

func TestPassword_Concurrency(t *testing.T) {
	h := cheapHash("pw", 64, 1, 1)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if verify(h, "pw") != true || verify(h, fmt.Sprint(i)) {
				t.Error("concurrent verify")
			}
		}(i)
	}
	wg.Wait()
}

// Regression: a stored hash with t=0 used to reach argon2.IDKey, which panics
// ("number of rounds too small") and crashed the login handler.
func TestVerifyPassword_Regression_ZeroRoundsNoPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic: %v", r)
		}
	}()
	if VerifyPassword("$argon2id$v=19$m=64,t=0,p=1$MDEyMzQ1Njc4OWFiY2RlZg$"+base64.RawStdEncoding.EncodeToString(make([]byte, 32)), "pw") {
		t.Fatal("accepted")
	}
}
