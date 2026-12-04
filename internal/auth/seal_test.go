package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestSealString(t *testing.T) {
	m := []byte("0123456789abcdef0123456789abcdef")
	s, err := SealString(m, "settings", "mail.password", "hunter2")
	if err != nil || !strings.HasPrefix(s, "v1.") || strings.Contains(s, "hunter2") {
		t.Fatalf("%q %v", s, err)
	}
	if s2, _ := SealString(m, "settings", "mail.password", "hunter2"); s2 == s {
		t.Fatal("nonce reused")
	}
	if v, err := OpenString(m, "settings", "mail.password", s); err != nil || v != "hunter2" {
		t.Fatalf("%q %v", v, err)
	}
	for name, c := range map[string]struct{ master, purpose, aad, sealed string }{
		"other master":  {"another master secret 0123456789", "settings", "mail.password", s},
		"other purpose": {string(m), "lti", "mail.password", s},
		"moved":         {string(m), "settings", "metrics.token", s},
		"no prefix":     {string(m), "settings", "mail.password", strings.TrimPrefix(s, "v1.")},
		"bad base64":    {string(m), "settings", "mail.password", "v1.***"},
		"short":         {string(m), "settings", "mail.password", "v1.AAAA"},
		"tampered":      {string(m), "settings", "mail.password", s[:len(s)-2] + "AA"},
	} {
		if _, err := OpenString([]byte(c.master), c.purpose, c.aad, c.sealed); !errors.Is(err, ErrSealed) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
