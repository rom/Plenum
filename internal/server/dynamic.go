package server

import (
	"context"
	"net"
	"reflect"
	"time"

	"github.com/rom/plenum/internal/ai"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/ratelimit"
)

// dynamic is the part of the server built from the configuration that an
// administrator can change while it runs (Admin → Settings). It is
// immutable once published: a change builds a new one, reusing the
// components whose settings did not change (so rate-limit buckets, LTI key
// caches and SAML metadata survive unrelated edits), and swaps it in
// atomically. Handlers read it once per use through s.d() or s.cfg().
type dynamic struct {
	cfg     *config.Config
	csp     string
	trusted []*net.IPNet
	oidc    *auth.OIDC
	lim     limiters
	rbac    *auth.Policy // role permissions plus configured grants
	ai      *ai.Client
	aiLim   *ratelimit.Limiter
	rehLim  *ratelimit.Limiter // rehearsal starts per user
	saml    *auth.SAML
	ssoErr  error
	scim    *scimState
	integ   integState
	google  *googleImport // signed-in Google Slides import (nil: off)
	lti     *ltiState     // LMS integration (nil when lti.enabled is false)
	comp    *complianceState
}

// buildDynamic builds the components for cfg. With prev, components whose
// settings are unchanged are taken over.
func (s *Server) buildDynamic(cfg *config.Config, prev *dynamic) *dynamic {
	d := &dynamic{cfg: cfg, csp: buildCSP(cfg), rbac: auth.NewPolicy(cfg.RBAC.Grants)}
	same := func(part func(*config.Config) any) bool {
		return prev != nil && reflect.DeepEqual(part(prev.cfg), part(cfg))
	}
	for _, c := range cfg.Server.TrustedProxies {
		if _, n, err := net.ParseCIDR(c); err == nil {
			d.trusted = append(d.trusted, n)
		}
	}
	if same(func(c *config.Config) any { return c.Auth.OIDC }) {
		d.oidc = prev.oidc
	} else if cfg.Auth.OIDC.Enabled {
		d.oidc = auth.NewOIDC(cfg.Auth.OIDC)
	}
	if same(func(c *config.Config) any { return c.RateLimit }) {
		d.lim = prev.lim
	} else {
		d.lim = s.newLimiters(cfg.RateLimit)
	}
	if same(func(c *config.Config) any { return c.Rehearsal.StartsPerHour }) {
		d.rehLim = prev.rehLim
	} else if n := cfg.Rehearsal.StartsPerHour; n > 0 {
		d.rehLim = s.rl.New("rehearsal", float64(n)/60, max(1, n/4), 10000)
	}
	if same(func(c *config.Config) any { return c.AI }) {
		d.ai, d.aiLim = prev.ai, prev.aiLim
	} else {
		s.initAI(d)
	}
	if same(func(c *config.Config) any { return c.Auth.SAML }) {
		d.saml, d.ssoErr = prev.saml, prev.ssoErr
		if same(func(c *config.Config) any { return c.SCIM }) {
			d.scim = prev.scim
		} else {
			s.initSCIM(d)
		}
	} else {
		s.initSSO(d)
	}
	if same(func(c *config.Config) any { return c.Compliance.DSAR }) {
		d.comp = prev.comp
	} else {
		s.initCompliance(d)
	}
	if prev != nil && prev.csp == d.csp && same(func(c *config.Config) any {
		return []any{c.Integrations, c.Branding.ProductName, c.RateLimit.Enabled}
	}) {
		d.integ = prev.integ
	} else {
		s.initIntegrations(d)
		if prev != nil {
			d.integ.fs = prev.integ.fs // keep a replaced source (tests)
		}
	}
	if same(func(c *config.Config) any { return []any{c.Integrations.Google, c.Integrations.PresentFrom} }) {
		d.google = prev.google
	} else {
		s.initGoogleImport(d)
	}
	if same(func(c *config.Config) any { return []any{c.LTI, c.RateLimit.Enabled} }) {
		d.lti = prev.lti
	} else {
		s.initLTI(d)
	}
	if d.lti != nil && (prev == nil || prev.lti != d.lti || prev.csp != d.csp ||
		!reflect.DeepEqual(prev.cfg.Integrations, cfg.Integrations)) {
		s.refreshLTICSPFor(context.Background(), d)
	}
	return d
}

// newLimiters builds the per-address limiters (none when rate limiting is
// off).
func (s *Server) newLimiters(rl config.RateLimit) limiters {
	if !rl.Enabled {
		return limiters{}
	}
	const keys = 200000
	l := limiters{
		join:    s.rl.New("join", rl.JoinPerMinutePerIP, int(rl.JoinPerMinutePerIP/4)+10, keys),
		respond: s.rl.New("respond", rl.RespondPerMinute, int(rl.RespondPerMinute/3)+5, keys),
		qa:      s.rl.New("qa", rl.QAPerMinute, int(rl.QAPerMinute/2)+2, keys),
		upvote:  s.rl.New("upvote", rl.UpvotePerMinute, int(rl.UpvotePerMinute/3)+5, keys),
		react:   s.rl.New("react", 120, 20, keys),
		login:   s.rl.New("login", rl.LoginPerMinutePerIP, int(rl.LoginPerMinutePerIP/2)+2, keys),
		api:     s.rl.New("api", rl.APIPerMinutePerIP, int(rl.APIPerMinutePerIP/4)+20, keys),
	}
	if rl.CodeMissesPerMinutePerIP > 0 {
		l.codeMiss = s.rl.New("code_miss", rl.CodeMissesPerMinutePerIP, int(rl.CodeMissesPerMinutePerIP), keys)
	}
	l.forgot = s.rl.New("forgot", rl.LoginPerMinutePerIP, int(rl.LoginPerMinutePerIP/2)+2, keys)
	l.search = s.rl.New("search", 60, 30, keys)
	l.shareView = s.rl.New("share_view", 60, 20, keys)
	l.codeChange = s.rl.New("code_change", 10, 5, keys)
	l.effectPlay = s.rl.New("effect_play", 20, 6, keys)
	return l
}

// running returns the configuration the server can run with now: desired,
// except that keys that only apply after a restart keep the value the
// process started with.
func (s *Server) running(desired *config.Config) *config.Config {
	r := *desired
	for _, f := range config.Schema() {
		if f.Restart {
			f.Copy(&r, s.settings.boot)
		}
	}
	return &r
}

// pendingRestart lists the restart-only keys whose saved value differs
// from the one in use.
func (s *Server) pendingRestart(desired *config.Config) []string {
	out := []string{}
	for _, f := range config.Schema() {
		if f.Restart && !f.Equal(desired, s.settings.boot) {
			out = append(out, f.Key)
		}
	}
	return out
}

// apply makes a validated configuration the running one. Callers hold
// s.settings.mu. next was built by buildDynamic from s.d(). Components
// outside the dynamic value are updated first, so once s.cfg() shows a
// change, all of it is in effect.
func (s *Server) apply(next *dynamic) {
	prev := s.d()
	p, c := prev.cfg, next.cfg
	if s.live != nil {
		if !reflect.DeepEqual(p.Moderation, c.Moderation) {
			s.live.SetModeration(moderation.New(c.Moderation.ExtraWords, c.Moderation.AllowWords), moderation.Mode(c.Moderation.ProfanityFilter))
		}
		if p.Privacy.BreakdownMinGroupSize != c.Privacy.BreakdownMinGroupSize {
			s.live.SetMinGroup(c.Privacy.BreakdownMinGroupSize)
		}
	}
	if !reflect.DeepEqual(p.Mail, c.Mail) {
		s.applyMail(c.Mail)
	}
	s.dyn.Store(next)
	if next.saml != nil && next.saml != prev.saml {
		select {
		case s.settings.samlKick <- struct{}{}:
		default:
		}
	}
}

// runSAMLRefresh re-reads IdP metadata until ctx ends: at once for a new
// SAML set-up with a metadata URL, then every metadata_refresh.
func (s *Server) runSAMLRefresh(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	var last *auth.SAML
	var next time.Time
	for {
		d := s.d()
		if sp := d.saml; sp != nil {
			now := s.now()
			switch {
			case sp != last:
				last, next = sp, now.Add(d.cfg.Auth.SAML.MetadataRefresh)
				if d.cfg.Auth.SAML.IDPMetadataURL != "" {
					s.refreshSAML(ctx, sp)
				}
			case !now.Before(next):
				next = now.Add(d.cfg.Auth.SAML.MetadataRefresh)
				s.refreshSAML(ctx, sp)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.settings.samlKick:
		}
	}
}
