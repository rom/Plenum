package config

import "strings"

// RBAC adjusts the role permission table. Grants adds permissions to a
// role on top of its defaults, for example
//
//	rbac:
//	  grants:
//	    presenter: [template.publish]
//
// Only the permissions in GrantablePermissions can be granted, so a typo
// or a copied snippet cannot hand out administration rights.
type RBAC struct {
	Grants map[string][]string `yaml:"grants"`
}

// GrantablePermissions mirrors auth.Grantable (kept here so config does not
// depend on the auth package).
var GrantablePermissions = []string{"template.publish", "catalogue.review"}

func (c *Config) validateRBAC(add func(string, ...any)) {
	for role, perms := range c.RBAC.Grants {
		if !validRole(role) {
			add("rbac.grants: unknown role %q", role)
			continue
		}
		for _, p := range perms {
			ok := false
			for _, g := range GrantablePermissions {
				ok = ok || g == p
			}
			if !ok {
				add("rbac.grants.%s: %q cannot be granted (allowed: %s)", role, p, strings.Join(GrantablePermissions, ", "))
			}
		}
	}
}
