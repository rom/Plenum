package auth

import (
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

// RFC 6238 Appendix B (SHA1), truncated to 6 digits.
func TestTOTPCode_RFC6238Vectors(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	for ts, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924",
		2000000000: "279037", 20000000000: "353130",
	} {
		got, err := TOTPCode(secret, time.Unix(ts, 0))
		if err != nil || got != want {
			t.Errorf("T=%d: %q (%v), want %q", ts, got, err, want)
		}
		// Lower-case secrets are accepted.
		if got2, _ := TOTPCode(strings.ToLower(secret), time.Unix(ts, 0)); got2 != want {
			t.Errorf("lowercase secret: %q", got2)
		}
	}
	if _, err := TOTPCode("not base32!", time.Now()); err == nil {
		t.Error("bad secret accepted")
	}
}

func TestNewTOTPSecret_URI(t *testing.T) {
	s := NewTOTPSecret()
	if len(s) != 32 || s == NewTOTPSecret() {
		t.Errorf("secret %q", s)
	}
	u := TOTPURI("Plenum Ö", "åsa@example.se", s)
	if !strings.HasPrefix(u, "otpauth://totp/Plenum%20%C3%96:%C3%A5sa@example.se?") ||
		!strings.Contains(u, "secret="+s) || !strings.Contains(u, "digits=6") || !strings.Contains(u, "period=30") {
		t.Errorf("uri %s", u)
	}
}

func TestVerifyTOTP_Security_Window(t *testing.T) {
	secret := NewTOTPSecret()
	now := time.Unix(1_800_000_015, 0)
	step := now.Unix() / 30
	at := func(d time.Duration) string { c, _ := TOTPCode(secret, now.Add(d)); return c }

	for d, wantStep := range map[time.Duration]int64{0: step, -30 * time.Second: step - 1, 30 * time.Second: step + 1} {
		s, ok := VerifyTOTP(secret, at(d), now)
		if !ok || s != wantStep {
			t.Errorf("offset %v: ok=%v step=%d want %d", d, ok, s, wantStep)
		}
	}
	for _, d := range []time.Duration{-60 * time.Second, 60 * time.Second, -24 * time.Hour} {
		if c := at(d); c != at(0) && c != at(-30*time.Second) && c != at(30*time.Second) {
			if _, ok := VerifyTOTP(secret, c, now); ok {
				t.Errorf("offset %v accepted", d)
			}
		}
	}
	// Replay: the same code always maps to the same step, so a caller that
	// stores the last used step can reject a second use within the window.
	code := at(0)
	s1, _ := VerifyTOTP(secret, code, now)
	s2, ok := VerifyTOTP(secret, code, now.Add(25*time.Second))
	if !ok || s1 != s2 {
		t.Errorf("replay detection impossible: %d vs %d", s1, s2)
	}
	lastUsed := s1
	if s, ok := VerifyTOTP(secret, code, now); ok && s <= lastUsed {
		// This is what the HTTP layer checks; document the contract here.
		t.Logf("replay of step %d correctly detectable", s)
	}
}

func TestVerifyTOTP_MalformedWhitespace(t *testing.T) {
	secret := NewTOTPSecret()
	now := time.Now()
	code, _ := TOTPCode(secret, now)
	for _, c := range []string{" " + code + " ", code[:3] + " " + code[3:], "\t" + code + "\n"} {
		if _, ok := VerifyTOTP(secret, c, now); !ok {
			t.Errorf("%q rejected", c)
		}
	}
	for _, c := range []string{"", "12345", "1234567", code + "0", "abcdef", "١٢٣٤٥٦", code[:5] + "\x00", "-" + code[1:]} {
		if c == code {
			continue
		}
		if _, ok := VerifyTOTP(secret, c, now); ok {
			t.Errorf("%q accepted", c)
		}
	}
	if _, ok := VerifyTOTP("!!!", code, now); ok {
		t.Error("bad secret accepted")
	}
}

func TestSealer_Logical_Security(t *testing.T) {
	if _, err := NewSealer(strings.Repeat("k", 31)); err == nil {
		t.Error("short key accepted")
	}
	s, err := NewSealer(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	for _, pt := range []string{"", "JBSWY3DPEHPK3PXP", "Åäö 😀 \x00 \xff", strings.Repeat("x", 100000)} {
		sealed, err := s.Seal(pt)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(sealed, "v1:") || (pt != "" && strings.Contains(sealed, pt)) {
			t.Errorf("sealed format: %.40s", sealed)
		}
		got, err := s.Open(sealed)
		if err != nil || got != pt {
			t.Errorf("round trip: %v", err)
		}
	}
	a, _ := s.Seal("same")
	b, _ := s.Seal("same")
	if a == b {
		t.Error("nonce reuse: identical ciphertexts")
	}
	other, _ := NewSealer(strings.Repeat("j", 32))
	if _, err := other.Open(a); err == nil {
		t.Error("opened with wrong key")
	}
	// Tampering with any byte fails authentication.
	// Tampering with any byte of nonce, ciphertext or tag fails authentication.
	ct, _ := base64.StdEncoding.DecodeString(a[3:])
	for i := range ct {
		mod := append([]byte(nil), ct...)
		mod[i] ^= 0x01
		if _, err := s.Open("v1:" + base64.StdEncoding.EncodeToString(mod)); err == nil {
			t.Fatalf("tampered byte %d opened", i)
		}
	}
	for _, bad := range []string{"", "v2:" + a[3:], "v1:!!!", "v1:", "v1:AAAA", a[:len(a)-8]} {
		if _, err := s.Open(bad); err == nil {
			t.Errorf("Open(%q) succeeded", bad)
		}
	}
}

func TestSealer_Concurrency(t *testing.T) {
	s, _ := NewSealer(strings.Repeat("c", 40))
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				pt := strings.Repeat(string(rune('a'+i)), j)
				sealed, err := s.Seal(pt)
				if err != nil {
					t.Error(err)
					return
				}
				if got, err := s.Open(sealed); err != nil || got != pt {
					t.Error("concurrent round trip failed")
					return
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestRecoveryCodes_Security_SingleUse(t *testing.T) {
	codes, stored := NewRecoveryCodes(10)
	if len(codes) != 10 {
		t.Fatal(len(codes))
	}
	seen := map[string]bool{}
	for _, c := range codes {
		if len(c) != 11 || c[5] != '-' || seen[c] || strings.ContainsAny(c, "01ilo") {
			t.Errorf("code %q", c)
		}
		seen[c] = true
		if strings.Contains(stored, c) {
			t.Error("plain code stored")
		}
	}
	// Use the third code (with whitespace and upper case), then try to reuse it.
	next, ok := ConsumeRecoveryCode(stored, "  "+strings.ToUpper(codes[2])+"\n")
	if !ok {
		t.Fatal("valid code rejected")
	}
	var hashes []string
	_ = json.Unmarshal([]byte(next), &hashes)
	if len(hashes) != 9 {
		t.Errorf("remaining %d", len(hashes))
	}
	if again, ok := ConsumeRecoveryCode(next, codes[2]); ok || again != next {
		t.Error("recovery code reused")
	}
	// Remaining codes still work, one at a time, until none are left.
	cur := next
	for i, c := range codes {
		if i == 2 {
			continue
		}
		if cur, ok = ConsumeRecoveryCode(cur, c); !ok {
			t.Fatalf("code %d rejected", i)
		}
	}
	if cur != "[]" {
		t.Errorf("exhausted list: %s", cur)
	}
	for _, bad := range []string{"", "not json", "{}", "null"} {
		if out, ok := ConsumeRecoveryCode(bad, codes[0]); ok || out != bad {
			t.Errorf("stored %q: ok=%v", bad, ok)
		}
	}
	if _, ok := ConsumeRecoveryCode(stored, ""); ok {
		t.Error("empty code accepted")
	}
	if c, s := NewRecoveryCodes(0); len(c) != 0 || s != "[]" {
		t.Errorf("zero codes: %v %s", c, s)
	}
}
