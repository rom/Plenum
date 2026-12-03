package model

import (
	"strings"
)

// Join codes.
//
// Every presentation has a join code. By default the server picks a random
// numeric code (live.code_length digits, never starting with 0). A
// presenter may choose their own code instead ("MATH101"): 4 to 12
// characters of A–Z and 0–9. Codes are case-insensitive: they are stored
// and shown in upper case, and spaces, dashes, dots and non-breaking
// spaces typed between the characters are ignored, so "math-101" and
// "Math 101" both find "MATH101". Letters outside A–Z (å, ä, ö, ø, æ) are
// not allowed, so a code can be typed on any keyboard.
const (
	JoinCodeMin = 4
	JoinCodeMax = 12
)

// reservedJoinCodes cannot be chosen as custom codes: the names of the web
// app's own pages (a bare code in the address bar must never shadow them)
// and words that suggest an official or system message. Operators add more
// with live.reserved_codes (their organisation's name, for example).
var reservedJoinCodes = []string{
	"ACCOUNT", "ADMIN", "ADMINISTRATOR", "ANALYTICS", "API", "AUTH", "CATALOGUE", "CATALOG",
	"DASHBOARD", "DEMO", "EDIT", "EMBED", "HEALTHZ", "HELP", "HOME", "INFO",
	"INTEGRATIONS", "JOIN", "LOGIN", "LOGOUT", "MEDIA", "METRICS", "MODERATE", "NULL",
	"OFFICIAL", "PASSWORD", "PLENUM", "PRESENT", "PRESENTFROM", "READYZ", "REMOTE", "RESET",
	"RESETPASSWORD", "RESULTS", "ROOT", "SCIM", "SCREEN", "SECURITY", "SIGNIN", "SPEAKER",
	"STAFF", "SUPPORT", "SYSTEM", "TEST", "THEME", "UNDEFINED", "VERIFY",
}

// NormalizeJoinCode returns the canonical (upper case) form of a typed
// code, or "" when it is not a well-formed code.
func NormalizeJoinCode(s string) string {
	if len(s) > 64 {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - 'a' + 'A')
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= '０' && r <= '９': // full-width digits from some input methods
			b.WriteRune(r - '０' + '0')
		case r == ' ', r == '-', r == '.', r == ' ', r == ' ', r == ' ', r == '\t', r == '–', r == '—':
		default:
			return ""
		}
	}
	c := b.String()
	if len(c) < JoinCodeMin || len(c) > JoinCodeMax {
		return ""
	}
	return c
}

// IsReservedJoinCode reports whether code (canonical form) is on the
// built-in or the extra reserved list (compared case-insensitively).
func IsReservedJoinCode(code string, extra []string) bool {
	for _, w := range reservedJoinCodes {
		if code == w {
			return true
		}
	}
	for _, w := range extra {
		if n := NormalizeJoinCode(w); n != "" && n == code {
			return true
		}
	}
	return false
}

// CheckJoinCode validates a code a presenter chose and returns its
// canonical form. offensive, when set, reports text the profanity filter
// flags; every run of four or more characters of the code is checked, so
// a word cannot hide inside a longer code.
func CheckJoinCode(raw string, extra []string, offensive func(string) bool) (string, error) {
	code := NormalizeJoinCode(raw)
	if code == "" {
		return "", verr("code", "use %d to %d letters (A–Z) or digits", JoinCodeMin, JoinCodeMax)
	}
	if IsReservedJoinCode(code, extra) {
		return "", &ValidationError{Field: "code", Message: "this code is reserved"}
	}
	if offensive != nil {
		for i := 0; i < len(code); i++ {
			for j := i + JoinCodeMin; j <= len(code); j++ {
				if offensive(strings.ToLower(code[i:j])) {
					return "", &ValidationError{Field: "code", Message: "this code is not allowed"}
				}
			}
		}
	}
	return code, nil
}
