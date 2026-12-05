package auth

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPasswordHashVerify(t *testing.T) {
	h, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("format %q", h)
	}
	if !VerifyPassword(h, "correct horse battery staple") {
		t.Fatal("verify failed")
	}
	if VerifyPassword(h, "correct horse battery stapl") || VerifyPassword(h, "") {
		t.Fatal("wrong password verified")
	}
	h2, _ := HashPassword("correct horse battery staple")
	if h == h2 {
		t.Fatal("salt not random")
	}
}

func TestVerifyPassword_Malformed(t *testing.T) {
	good, _ := HashPassword("pw-123456789")
	parts := strings.Split(good, "$")
	mut := func(i int, v string) string {
		p := append([]string(nil), parts...)
		p[i] = v
		return strings.Join(p, "$")
	}
	bad := []string{
		"", "plain", "$argon2i$v=19$m=19456,t=2,p=1$x$y", mut(1, "bcrypt"),
		mut(2, "v=18"), mut(2, "vx"), mut(3, "m=x"), mut(3, "m=10,t=2,p=1"), mut(3, "m=19456,t=99,p=1"),
		mut(3, "m=19456,t=2,p=0"), mut(4, "!!!"), mut(4, "YQ"), mut(5, "!!!"), mut(5, "YWJj"),
		good + "$extra",
	}
	for _, b := range bad {
		if VerifyPassword(b, "pw-123456789") {
			t.Errorf("malformed hash verified: %q", b)
		}
	}
	long := strings.Repeat("x", MaxPasswordBytes+1)
	if VerifyPassword(good, long) {
		t.Fatal("over-long password verified")
	}
	if _, err := HashPassword(long); err == nil {
		t.Fatal("over-long password hashed")
	}
}

func TestCheckPolicy(t *testing.T) {
	ok := []string{"correct horse battery", "Lösenord-Säkert-9", "ääääbbbbccccdddd"}
	for _, p := range ok {
		if err := CheckPolicy(p, 12); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
	bad := []string{"short", "Password2024!", "Sommar2026!!!", "123456789012345", "aaaaaaaaaaaaaaa", "            ", "password1234"[:8] + "1234", "Password123", "lösenord1234", "\xff\xfe" + strings.Repeat("a", 20),
		strings.Repeat("ab", 200), "abcabcabcabc"}
	for _, p := range bad {
		if err := CheckPolicy(p, 12); err == nil {
			t.Errorf("%q accepted", p)
		}
	}
}

func TestRandomToken(t *testing.T) {
	a, b := RandomToken(32), RandomToken(32)
	if a == b || len(a) != 43 {
		t.Fatalf("%q %q", a, b)
	}
}

// RFC 6238 Appendix B test vectors (SHA1, truncated to 6 digits).
func TestTOTP_RFC6238(t *testing.T) {
	secret := b32.EncodeToString([]byte("12345678901234567890"))
	vectors := map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"}
	for ts, want := range vectors {
		got, err := TOTPCode(secret, time.Unix(ts, 0))
		if err != nil || got != want {
			t.Errorf("t=%d got %s want %s (%v)", ts, got, want, err)
		}
	}
	if _, err := TOTPCode("not base32!", time.Now()); err == nil {
		t.Fatal("bad secret accepted")
	}
}

// RFC 6238 Appendix B test vectors for SHA256 and SHA512 (each with its
// own key length from the RFC), truncated to their last 6 digits.
func TestTOTP_RFC6238_SHA2(t *testing.T) {
	cases := []struct {
		alg, key string
		want     map[int64]string
	}{
		{TOTPSHA256, "12345678901234567890123456789012", map[int64]string{59: "119246", 1111111109: "084774", 1111111111: "062674", 1234567890: "819424", 2000000000: "698825", 20000000000: "737706"}},
		{TOTPSHA512, "1234567890123456789012345678901234567890123456789012345678901234", map[int64]string{59: "693936", 1111111109: "091201", 1111111111: "943326", 1234567890: "441116", 2000000000: "618901", 20000000000: "863826"}},
	}
	for _, c := range cases {
		secret := b32.EncodeToString([]byte(c.key))
		for ts, want := range c.want {
			for _, alg := range []string{c.alg, strings.ToLower(c.alg)} {
				if got, err := TOTPCodeWith(alg, secret, time.Unix(ts, 0)); err != nil || got != want {
					t.Errorf("%s t=%d got %s want %s (%v)", alg, ts, got, want, err)
				}
			}
		}
	}
	if _, err := TOTPCodeWith("MD5", "GEZDGNBV", time.Now()); err == nil {
		t.Fatal("unknown algorithm accepted")
	}
	if got, _ := TOTPCodeWith("", "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", time.Unix(59, 0)); got != "287082" {
		t.Fatal("empty algorithm is not SHA1:", got)
	}
}

func TestDetectTOTP(t *testing.T) {
	secret := NewTOTPSecret()
	now := time.Unix(1_800_000_000, 0)
	for _, alg := range TOTPAlgorithms {
		code, _ := TOTPCodeWith(alg, secret, now)
		got, step, ok := DetectTOTP(secret, code, now)
		if !ok || got != alg || step != now.Unix()/30 {
			// A code can collide across algorithms (1 in 10^6); SHA1 is tried first.
			if !(ok && got == TOTPSHA1) {
				t.Errorf("%s: detected %q step %d ok %v", alg, got, step, ok)
			}
		}
		// After detection, only that algorithm verifies.
		for _, other := range TOTPAlgorithms {
			oc, _ := TOTPCodeWith(other, secret, now)
			if _, ok := VerifyTOTPWith(alg, secret, oc, now, 0); ok != (other == alg || oc == code) {
				t.Errorf("verify %s with a %s code: %v", alg, other, ok)
			}
		}
		prev, _ := TOTPCodeWith(alg, secret, now.Add(-30*time.Second))
		if a, _, ok := DetectTOTP(secret, prev, now); !ok || (a != alg && a != TOTPSHA1) {
			t.Errorf("%s: previous step not accepted", alg)
		}
	}
	if a, step, ok := DetectTOTP(secret, "000000x", now); ok || a != "" || step != 0 {
		t.Fatal("bad code detected")
	}
	if _, ok := VerifyTOTPWith("MD5", secret, "123456", now, 0); ok {
		t.Fatal("unknown algorithm verified")
	}
}

func TestVerifyTOTP(t *testing.T) {
	secret := NewTOTPSecret()
	now := time.Unix(1_800_000_000, 0)
	code, _ := TOTPCode(secret, now)
	step, ok := VerifyTOTP(secret, code, now, 0)
	if !ok || step != now.Unix()/30 {
		t.Fatal("valid code rejected")
	}
	// Replay protection: same step rejected.
	if _, ok := VerifyTOTP(secret, code, now, step); ok {
		t.Fatal("replay accepted")
	}
	// Skew of one step either way accepted, two rejected.
	prev, _ := TOTPCode(secret, now.Add(-30*time.Second))
	if _, ok := VerifyTOTP(secret, prev, now, 0); !ok {
		t.Fatal("skew -1 rejected")
	}
	old, _ := TOTPCode(secret, now.Add(-90*time.Second))
	if _, ok := VerifyTOTP(secret, old, now, 0); ok {
		t.Fatal("skew -3 accepted")
	}
	// Whitespace is tolerated.
	if _, ok := VerifyTOTP(secret, " "+code[:3]+" "+code[3:]+" ", now, 0); !ok {
		t.Fatal("spaced code rejected")
	}
	for _, bad := range []string{"", "12345", "1234567", "12a456", "１２３４５６"} {
		if _, ok := VerifyTOTP(secret, bad, now, 0); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, ok := VerifyTOTP("!!", code, now, 0); ok {
		t.Fatal("bad secret")
	}
	if _, ok := VerifyTOTP("", code, now, 0); ok {
		t.Fatal("empty secret")
	}
	// Lowercase and padded secrets decode.
	if _, ok := VerifyTOTP(strings.ToLower(secret)+"====", code, now, 0); !ok {
		t.Fatal("lowercase secret")
	}
}

func TestTOTPURI(t *testing.T) {
	u := TOTPURI("Plenum Test", "a@b.se", "ABC")
	for _, want := range []string{"otpauth://totp/Plenum%20Test:a@b.se?", "secret=ABC", "issuer=Plenum+Test", "digits=6", "period=30"} {
		if !strings.Contains(u, want) {
			t.Errorf("%s missing %s", u, want)
		}
	}
}

func TestRBAC(t *testing.T) {
	if !ValidRole(RoleAdmin) || !ValidRole(RoleAnalyst) || ValidRole("root") {
		t.Fatal("ValidRole")
	}
	if !Can(RoleAdmin, PermUsersManage) || Can(RolePresenter, PermUsersManage) || Can(RoleAnalyst, PermPresentationCreate) || Can("x", PermMediaUpload) {
		t.Fatal("Can")
	}
	type tc struct {
		role, user, owner string
		a                 Action
		want              bool
	}
	cases := []tc{
		{RolePresenter, "u1", "u1", ActWrite, true},
		{RolePresenter, "u1", "u2", ActWrite, false},
		{RolePresenter, "u1", "u2", ActRead, false},
		{RolePresenter, "u1", "u1", ActPresent, true},
		{RolePresenter, "", "", ActRead, false}, // empty ids never "own"
		{RoleAnalyst, "u1", "u2", ActRead, true},
		{RoleAnalyst, "u1", "u2", ActResults, true},
		{RoleAnalyst, "u1", "u1", ActWrite, false},
		{RoleAnalyst, "u1", "u2", ActPresent, false},
		{RoleAdmin, "u1", "u2", ActWrite, true},
		{RoleAdmin, "u1", "u2", Action(99), false},
	}
	for _, c := range cases {
		if got := CanOnPresentation(c.role, c.user, c.owner, c.a); got != c.want {
			t.Errorf("%+v got %v", c, got)
		}
	}
	if len(Permissions(RoleAdmin)) != 18 || len(Permissions(RoleAnalyst)) != 4 || Permissions("nobody") != nil {
		t.Fatal("Permissions")
	}
}

func TestSigner(t *testing.T) {
	s := NewSigner([]byte("master-secret-master-secret-1234"), "participant")
	tok := s.Sign("pres:abc")
	if p, err := s.Verify(tok); err != nil || p != "pres:abc" {
		t.Fatal("round trip")
	}
	other := NewSigner([]byte("master-secret-master-secret-1234"), "oidc")
	if _, err := other.Verify(tok); err == nil {
		t.Fatal("cross-purpose token accepted")
	}
	bad := []string{"", "nodot", ".mac", tok + "x", strings.Replace(tok, "pres", "prez", 1), strings.Repeat("a", 5000) + "." + "x"}
	for _, b := range bad {
		if _, err := s.Verify(b); err == nil {
			t.Errorf("%q verified", b)
		}
	}
}

func TestSigner_Concurrency(t *testing.T) {
	s := NewSigner([]byte("k"), "p")
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				if _, err := s.Verify(s.Sign("x")); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
}

func TestHashToken(t *testing.T) {
	a := HashToken("abc")
	if a != HashToken("abc") || a == HashToken("abd") || len(a) != 43 {
		t.Fatal("HashToken")
	}
}

func TestLoadOrCreateSecret(t *testing.T) {
	if b, err := LoadOrCreateSecret("configured", "/nonexistent"); err != nil || string(b) != "configured" {
		t.Fatal("configured")
	}
	dir := t.TempDir()
	a, err := LoadOrCreateSecret("", dir)
	if err != nil || len(a) < 32 {
		t.Fatal(err)
	}
	st, _ := os.Stat(filepath.Join(dir, "secret.key"))
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
	b, err := LoadOrCreateSecret("", dir)
	if err != nil || string(a) != string(b) {
		t.Fatal("not persisted")
	}
	short := t.TempDir()
	os.WriteFile(filepath.Join(short, "secret.key"), []byte("short"), 0o600)
	if _, err := LoadOrCreateSecret("", short); err == nil {
		t.Fatal("short secret accepted")
	}
	if _, err := LoadOrCreateSecret("", filepath.Join(dir, "missing", "deeper")); err == nil {
		t.Fatal("unwritable dir accepted")
	}
	// A directory named secret.key cannot be read.
	weird := t.TempDir()
	os.Mkdir(filepath.Join(weird, "secret.key"), 0o700)
	if _, err := LoadOrCreateSecret("", weird); err == nil {
		t.Fatal("directory secret accepted")
	}
}

func TestPKCEChallenge(t *testing.T) {
	// RFC 7636 Appendix B.
	if got := PKCEChallenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatal(got)
	}
}

func FuzzVerify(f *testing.F) {
	s := NewSigner([]byte("fuzz-key"), "p")
	f.Add(s.Sign("hello"))
	f.Add("a.b")
	f.Add("")
	f.Fuzz(func(t *testing.T, tok string) {
		p, err := s.Verify(tok)
		if err == nil && s.Sign(p) != tok {
			t.Fatalf("accepted forged token %q", tok)
		}
	})
}
