package config

import (
	"strings"
	"testing"
)

func TestParse_RBACGrants(t *testing.T) {
	c, err := Parse(strings.NewReader("rbac:\n  grants:\n    presenter: [template.publish]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.RBAC.Grants["presenter"]; len(got) != 1 || got[0] != "template.publish" {
		t.Fatalf("%v", c.RBAC.Grants)
	}
}

func TestParse_NegativeRBACGrants(t *testing.T) {
	for in, want := range map[string]string{
		"rbac:\n  grants:\n    wizard: [template.publish]\n": "unknown role",
		"rbac:\n  grants:\n    presenter: [users.manage]\n":  "cannot be granted",
		"rbac:\n  grantz: {}\n":                              "grantz",
	} {
		_, err := Parse(strings.NewReader(in))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", in, err)
		}
	}
}
