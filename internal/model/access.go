package model

import (
	"regexp"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// Participant access policy (opt-in exam mode).
//
// By default (AccessOpen) anyone with the join code can take part without
// logging in. With AccessSSO the participant must first sign in through the
// configured OpenID Connect provider; optionally only some e-mail domains
// and/or IdP groups are admitted. Only a pseudonymous per-presentation id is
// kept (see the server's participant SSO flow).
//
// With AccessLTI only learners who open the presentation from a learning
// management system (an LTI 1.3 launch) can take part; their participant
// id is a pseudonym of their LMS identity, so grades can be sent back.
const (
	AccessOpen = "open"
	AccessSSO  = "sso"
	AccessLTI  = "lti"
)

// Bounds of the access policy.
const (
	MaxAccessDomains = 20
	MaxAccessGroups  = 20
	MaxAccessGroup   = 200 // runes per group name
)

var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// AccessSSORequired reports whether participants must sign in.
func (s Settings) AccessSSORequired() bool { return s.ParticipantAccess == AccessSSO }

// AccessLTIRequired reports whether participants must come from an LMS.
func (s Settings) AccessLTIRequired() bool { return s.ParticipantAccess == AccessLTI }

// normalizeAccess validates the policy. "open" is stored as "" so existing
// documents are unchanged; domains and groups only apply to "sso" and are
// dropped otherwise.
func normalizeAccess(s *Settings) error {
	switch strings.TrimSpace(s.ParticipantAccess) {
	case "", AccessOpen:
		s.ParticipantAccess, s.AccessDomains, s.AccessGroups = "", nil, nil
		return nil
	case AccessSSO:
		s.ParticipantAccess = AccessSSO
	case AccessLTI:
		s.ParticipantAccess, s.AccessDomains, s.AccessGroups = AccessLTI, nil, nil
		return nil
	default:
		return verr("settings.participant_access", "must be open, sso or lti")
	}
	if len(s.AccessDomains) > MaxAccessDomains {
		return verr("settings.access_domains", "at most %d domains", MaxAccessDomains)
	}
	if len(s.AccessGroups) > MaxAccessGroups {
		return verr("settings.access_groups", "at most %d groups", MaxAccessGroups)
	}
	var doms []string
	seen := map[string]bool{}
	for _, d := range s.AccessDomains {
		d = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(d), "@"))
		if d == "" || seen[d] {
			continue
		}
		if len(d) > 253 || !domainRe.MatchString(d) {
			return verr("settings.access_domains", "%q is not a domain name", textutil.Line(d, 40))
		}
		seen[d] = true
		doms = append(doms, d)
	}
	var groups []string
	seen = map[string]bool{}
	for _, g := range s.AccessGroups {
		g = textutil.Line(g, MaxAccessGroup)
		if g == "" || seen[g] {
			continue
		}
		seen[g] = true
		groups = append(groups, g)
	}
	s.AccessDomains, s.AccessGroups = doms, groups
	return nil
}
