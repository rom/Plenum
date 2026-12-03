package auth

// Policy is the role permission table plus the extra grants an
// installation configures (config rbac.grants). Only permissions listed in
// Grantable can be granted this way, so a configuration mistake cannot hand
// out administration rights.
type Policy struct {
	extra map[string]map[Permission]bool
}

// Grantable lists the permissions the configuration may grant to roles
// that do not have them by default.
var Grantable = []Permission{PermTemplatePublish, PermCatalogueReview}

// IsGrantable reports whether p may be granted by configuration.
func IsGrantable(p Permission) bool {
	for _, g := range Grantable {
		if g == p {
			return true
		}
	}
	return false
}

// NewPolicy builds a policy from role → extra permissions. Unknown roles
// and permissions that are not grantable are ignored (the configuration is
// validated before).
func NewPolicy(grants map[string][]string) *Policy {
	p := &Policy{extra: map[string]map[Permission]bool{}}
	for role, perms := range grants {
		if !ValidRole(role) {
			continue
		}
		for _, x := range perms {
			if IsGrantable(Permission(x)) {
				if p.extra[role] == nil {
					p.extra[role] = map[Permission]bool{}
				}
				p.extra[role][Permission(x)] = true
			}
		}
	}
	return p
}

// Can reports whether role has permission perm by default or by grant.
func (p *Policy) Can(role string, perm Permission) bool {
	if Can(role, perm) {
		return true
	}
	return p != nil && p.extra[role][perm]
}

// Permissions lists the permissions of a role including grants.
func (p *Policy) Permissions(role string) []Permission {
	out := Permissions(role)
	for _, g := range Grantable {
		if !Can(role, g) && p.Can(role, g) {
			out = append(out, g)
		}
	}
	return out
}
