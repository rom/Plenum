package server

// Sharing with several colleagues at once from the share dialog's "@"
// syntax: "@ada @bo carl@example.com". Each token is resolved with the same
// rules as the colleague search (handleUserSearch) and the single grant
// (handleGrantAccess): a mention matches what the search would suggest to
// the caller, an e-mail address must belong to an enabled account, and the
// grant goes through shareRefusal and the per-presentation limit. Every
// token costs one unit of the per-user search rate limit, so a bulk request
// cannot look up more accounts than the same number of searches.

import (
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// MaxBulkShareTokens bounds one bulk share request.
const MaxBulkShareTokens = 20

// bulkShareResult is the outcome for one token.
type bulkShareResult struct {
	Token string `json:"token"`
	// Status: shared, updated, unchanged, not_found, ambiguous, too_short,
	// email_required, invalid, duplicate, owner, self, role_not_allowed,
	// limit.
	Status     string            `json:"status"`
	User       *store.UserMatch  `json:"user,omitempty"`
	Candidates []store.UserMatch `json:"candidates,omitempty"`
	Notified   bool              `json:"notified,omitempty"`
}

// shareRefusal says why target cannot get role on p from me ("" when it can).
func shareRefusal(p *model.Presentation, me, target *store.User, role string) (status int, code, msg string) {
	switch {
	case target.ID == p.OwnerID:
		return http.StatusConflict, "owner", "this person owns the presentation"
	case target.ID == me.ID:
		return http.StatusConflict, "self", "you cannot change your own access"
	case !auth.ShareRoleFits(target.Role, role):
		return http.StatusUnprocessableEntity, "role_not_allowed", "this person's account role cannot use that access level"
	}
	return 0, "", ""
}

// mentionName is the part after "@": letters, digits and . _ ' - only.
func mentionName(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > 120 {
		return false
	}
	for _, r := range s {
		if !(r == '.' || r == '_' || r == '-' || r == '\'' || unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}

// pickMention chooses the account a mention means among the search
// results: the only one, or the only one whose address before the "@",
// full name or first name equals the mention.
func pickMention(q string, list []store.UserMatch) (*store.UserMatch, bool) {
	if len(list) == 1 {
		return &list[0], true
	}
	exact := exactMentions(q, list)
	if len(exact) != 1 {
		return nil, false
	}
	return &exact[0], true
}

// exactMentions keeps the accounts whose address before the "@", full
// name or first name equals mention q.
func exactMentions(q string, list []store.UserMatch) []store.UserMatch {
	q = strings.ToLower(q)
	spaced := strings.NewReplacer(".", " ", "_", " ").Replace(q)
	var out []store.UserMatch
	for _, u := range list {
		local, _, _ := strings.Cut(strings.ToLower(u.Email), "@")
		name := strings.ToLower(strings.TrimSpace(u.Name))
		first, _, _ := strings.Cut(name, " ")
		if local == q || name == q || name == spaced || first == q {
			out = append(out, u)
		}
	}
	return out
}

func (s *Server) handleBulkGrantAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActShare)
	if !ok {
		return
	}
	var in struct {
		Tokens []string  `json:"tokens"`
		Role   string    `json:"role"`
		Caps   *[]string `json:"caps"`
		Notify bool      `json:"notify"`
	}
	if err := decode(w, r, 16<<10, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !auth.ValidShareRole(in.Role) {
		s.fail(w, r, errShareRole)
		return
	}
	if _, err := grantCaps(in.Role, in.Caps, "", ""); err != nil {
		s.fail(w, r, err)
		return
	}
	if len(in.Tokens) == 0 || len(in.Tokens) > MaxBulkShareTokens {
		s.fail(w, r, &model.ValidationError{Field: "tokens", Message: "give 1 to 20 names or e-mail addresses"})
		return
	}
	me := principalFrom(r.Context()).user
	if s.d().lim.search != nil && !s.d().lim.search.AllowN(me.ID, float64(len(in.Tokens))) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many requests, wait a moment")
		return
	}
	exact := s.cfg().Sharing.UserSearch == "exact"
	notify := in.Notify && s.mailer.enabled.Load() && s.cfg().Sharing.Notify
	seenTok := map[string]bool{}
	seenUser := map[string]bool{}
	out := make([]bulkShareResult, 0, len(in.Tokens))
	for _, raw := range in.Tokens {
		tok := textutil.Line(raw, 320)
		res := bulkShareResult{Token: tok}
		key := strings.ToLower(strings.TrimSpace(tok))
		if seenTok[key] {
			res.Status = "duplicate"
			out = append(out, res)
			continue
		}
		seenTok[key] = true
		target, status, err := s.resolveShareToken(r, key, exact, me, &res)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if target == nil {
			res.Status = status
			out = append(out, res)
			continue
		}
		res.User = &store.UserMatch{ID: target.ID, Email: target.Email, Name: target.Name}
		if seenUser[target.ID] {
			res.Status = "duplicate"
			out = append(out, res)
			continue
		}
		seenUser[target.ID] = true
		if _, code, _ := shareRefusal(p, me, target, in.Role); code != "" {
			res.Status = code
			out = append(out, res)
			continue
		}
		before, beforeCaps, err := s.store.GetGrant(r.Context(), p.ID, target.ID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			s.fail(w, r, err)
			return
		}
		caps, _ := grantCaps(in.Role, in.Caps, before, beforeCaps)
		if before == in.Role && caps == beforeCaps {
			res.Status = "unchanged"
			out = append(out, res)
			continue
		}
		if before == "" {
			n, err := s.store.CountGrants(r.Context(), p.ID)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if n >= store.MaxGrantsPerPresentation {
				res.Status = "limit"
				out = append(out, res)
				continue
			}
		}
		previous, err := s.store.PutGrant(r.Context(), &store.Grant{PresentationID: p.ID, UserID: target.ID, Role: in.Role, Caps: caps, GrantedBy: me.ID})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		action := "share.grant"
		res.Status = "shared"
		if previous != "" {
			res.Status, action = "updated", "share.update"
		}
		detail := grantDetail(target, in.Role, caps, previous, beforeCaps)
		detail["via"] = "bulk"
		s.audit(r.Context(), r, "", action, "presentation", p.ID, "success", detail)
		if previous == "" && notify {
			res.Notified = s.notifyShare(me, target, p, in.Role)
		}
		out = append(out, res)
	}
	writeJSON(w, http.StatusOK, map[string]any{"role": in.Role, "results": out})
}

// resolveShareToken finds the enabled account a token names. It returns
// the account, or nil and a status; ambiguous mentions fill res.Candidates
// (only accounts the colleague search would also suggest to the caller).
func (s *Server) resolveShareToken(r *http.Request, tok string, exact bool, me *store.User, res *bulkShareResult) (*store.User, string, error) {
	email := tok
	mention := strings.HasPrefix(tok, "@")
	if mention {
		email = tok[1:]
		mention = !strings.Contains(email, "@")
	}
	if !mention {
		email = store.NormalizeEmail(email)
		if !validEmail(email) {
			return nil, "invalid", nil
		}
		u, err := s.store.GetUserByEmail(r.Context(), email)
		if errors.Is(err, store.ErrNotFound) || err == nil && u.Disabled {
			return nil, "not_found", nil
		}
		return u, "", err
	}
	q := email
	n := utf8.RuneCountInString(q)
	switch {
	case !mentionName(q):
		return nil, "invalid", nil
	case exact:
		return nil, "email_required", nil
	case n < 2:
		return nil, "too_short", nil
	}
	limit := MaxUserSearchResults
	if n < 3 {
		// Shorter than the search allows ("@bo"): only exact matches count,
		// so it lists nobody the search would not show for a longer query.
		limit = 4 * MaxUserSearchResults
	}
	list, err := s.store.SearchUsers(r.Context(), q, false, me.ID, limit)
	if err == nil && len(list) == 0 && strings.ContainsAny(q, "._") {
		// "@ada.lovelace" also finds the name "Ada Lovelace".
		list, err = s.store.SearchUsers(r.Context(), strings.NewReplacer(".", " ", "_", " ").Replace(q), false, me.ID, limit)
	}
	if err != nil {
		return nil, "", err
	}
	if n < 3 {
		list = exactMentions(q, list)
	}
	if len(list) == 0 {
		return nil, "not_found", nil
	}
	m, ok := pickMention(q, list)
	if !ok {
		res.Candidates = list
		if len(res.Candidates) > MaxUserSearchResults {
			res.Candidates = res.Candidates[:MaxUserSearchResults]
		}
		return nil, "ambiguous", nil
	}
	u, err := s.store.GetUser(r.Context(), m.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, "not_found", nil
	}
	return u, "", err
}
