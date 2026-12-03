package scim

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func resource(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	err := json.Unmarshal([]byte(`{
		"id": "u1", "externalId": "Ext-1", "userName": "Alice@Example.se", "active": true,
		"name": {"givenName": "Alice", "familyName": "Ek"},
		"emails": [{"value": "alice@example.se", "type": "work", "primary": true}, {"value": "a@home.se", "type": "home"}],
		"meta": {"created": "2026-01-02T03:04:05Z", "version": "W/\"1\""},
		"count": 3,
		"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User": {"department": "Math"}
	}`), &m)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestFilter_LogicMatches(t *testing.T) {
	r := resource(t)
	for f, want := range map[string]bool{
		`userName eq "alice@example.se"`:                     true, // userName is case-insensitive
		`USERNAME Eq "ALICE@EXAMPLE.SE"`:                     true,
		`userName eq "bob@example.se"`:                       false,
		`externalId eq "Ext-1"`:                              true,
		`externalId eq "ext-1"`:                              false, // caseExact
		`id eq "u1"`:                                         true,
		`emails[type eq "work"].value eq "alice@example.se"`: true,
		`emails[type eq "home"].value eq "alice@example.se"`: false,
		`emails[type eq "work" and primary eq true]`:         true,
		`emails eq "a@home.se"`:                              true,
		`emails.value ew "@home.se"`:                         true,
		`emails.type eq "other"`:                             false,
		`name.givenName sw "Al"`:                             true,
		`name.familyName co "k"`:                             true,
		`active eq true`:                                     true,
		`active ne true`:                                     false,
		`active eq "true"`:                                   false,
		`active gt true`:                                     false,
		`count gt 2 and count lt 4`:                          true,
		`count ge 3 and count le 3`:                          true,
		`count eq "3"`:                                       false,
		`meta.created gt "2026-01-01T00:00:00Z"`:             true,
		`meta.version eq "W/\"1\""`:                          true,
		`title pr`:                                           false,
		`userName pr`:                                        true,
		`title eq null`:                                      true,
		`userName ne null`:                                   true,
		`title ne "x"`:                                       true,
		`not (userName eq "x")`:                              true,
		`(userName eq "x" or active eq true) and id eq "u1"`: true,
		`userName eq "x" or userName eq "y"`:                 false,
		`urn:ietf:params:scim:schemas:core:2.0:User:userName eq "alice@example.se"`:       true,
		`urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department eq "math"`: true,
		`nosuch[type eq "x"]`:        false,
		`name[givenName eq "Alice"]`: true,
	} {
		e, err := ParseFilter(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if got := e.Match(r); got != want {
			t.Errorf("%s: got %v want %v", f, got, want)
		}
	}
	if !MatchElement(mustFilter(t, `value eq "x"`), map[string]any{"value": "x"}) {
		t.Fatal("MatchElement")
	}
}

func mustFilter(t *testing.T, s string) Expr {
	e, err := ParseFilter(s)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestFilter_Malformed(t *testing.T) {
	for _, f := range []string{
		``, `userName`, `userName eq`, `userName xx "a"`, `userName eq "a`, `userName eq "\x"`, `(userName eq "a"`,
		`userName eq "a")`, `not userName eq "a"`, `emails[type eq "a"`, `emails[type eq "a"].`, `emails[type eq "a"].value`,
		`a.b.c eq "x"`, `a!b eq "x"`, `userName eq bogus`, `userName eq 1e999`, `name.givenName[value eq "x"]`,
		`userName eq "a" and`, `[`, `"x" eq "y"`, strings.Repeat("(", 40) + `a eq "b"` + strings.Repeat(")", 40),
		strings.Repeat(`a eq "b" or `, 80) + `a eq "b"`, strings.Repeat("a", MaxFilterLength+1),
	} {
		if _, err := ParseFilter(f); !errors.Is(err, ErrInvalidFilter) {
			t.Errorf("%q: %v", f, err)
		}
	}
}

func TestPath_Logic(t *testing.T) {
	for in, want := range map[string]string{
		"active":                       "active",
		"name.givenName":               "name.givenname",
		`emails[type eq "work"].value`: "emails[…].value",
		`members[value eq "u1"]`:       "members[…]",
		"urn:ietf:params:scim:schemas:core:2.0:User:userName":                   "username",
		"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department": "urn:ietf:params:scim:schemas:extension:enterprise:2.0:user:department",
	} {
		p, err := ParsePath(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if p.String() != want {
			t.Errorf("%s: %s", in, p.String())
		}
	}
	p, _ := ParsePath(`members[value eq "u1"]`)
	if !p.Filter.Match(map[string]any{"value": "u1"}) || p.Filter.Match(map[string]any{"value": "u2"}) {
		t.Fatal("member filter")
	}
}

func TestPath_Malformed(t *testing.T) {
	for _, in := range []string{"", " ", "a.b.c", "a]b[", `emails[type eq]`, `emails[type eq "w"]x`, `emails[type eq "w"].`,
		`name.givenName[value eq "x"]`, "bad name", strings.Repeat("a", MaxFilterLength+1)} {
		if _, err := ParsePath(in); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestResources_Logic(t *testing.T) {
	spc := ServiceProviderConfig("https://x/scim/v2")
	if spc["patch"].(map[string]any)["supported"] != true {
		t.Fatal(spc)
	}
	if rt := ResourceTypes("b"); len(rt) != 2 || rt[0]["endpoint"] != "/Users" {
		t.Fatal(rt)
	}
	if s := Schemas("b"); len(s) != 2 || s[0]["id"] != SchemaUser {
		t.Fatal(s)
	}
	e := NewError(400, "invalidFilter", "bad")
	d := e.Document()
	if d["status"] != "400" || d["scimType"] != "invalidFilter" || e.Error() != "bad" {
		t.Fatal(d)
	}
	if _, ok := NewError(404, "", "x").Document()["scimType"]; ok {
		t.Fatal("empty scimType rendered")
	}
}

func FuzzSCIMFilter(f *testing.F) {
	for _, s := range []string{`userName eq "a"`, `emails[type eq "work"].value eq "x"`, `not (a pr) or b gt 1`, `(`, `"`, `a[b[c eq 1]]`} {
		f.Add(s)
	}
	r := map[string]any{"userName": "a", "emails": []any{map[string]any{"type": "work", "value": "x"}}}
	f.Fuzz(func(t *testing.T, s string) {
		e, err := ParseFilter(s)
		if err != nil {
			if !errors.Is(err, ErrInvalidFilter) {
				t.Fatalf("unwrapped error %v", err)
			}
			return
		}
		_ = e.Match(r)
		if p, err := ParsePath(s); err == nil && p.Attr == "" {
			t.Fatal("empty attribute")
		}
	})
}
