package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Links between presentations (see live/links.go and docs/ARCHITECTURE.md).
//
// Following a link is two presenter requests, each served by the node that
// owns its presentation: POST …/{target}/live/enter starts the target (at
// the linked slide) with the way back, then POST …/{origin}/live/leave
// stops the origin and sends its phones to the target. Both need the
// present permission on both presentations, checked here against the
// database, never taken from the document or the client: a link in a
// slide is only a suggestion. Participants have no way to move a session.

// maxResolveRefs bounds one resolve request (the editor sends every link
// of a presentation at once: at most MaxSlides × MaxSlideLinks plus the
// next presentation, which no real deck comes near).
const maxResolveRefs = 200

// Link target status (resolve): ok (the caller may present it), read_only
// (may open it but not present it), archived, slide_missing (the
// presentation is there but the slide is gone) and unavailable (deleted,
// in the trash, never existed or not shared with the caller: these are
// deliberately indistinguishable).
const (
	linkOK           = "ok"
	linkReadOnly     = "read_only"
	linkArchived     = "archived"
	linkSlideMissing = "slide_missing"
	linkUnavailable  = "unavailable"
)

type linkInfo struct {
	Presentation string `json:"presentation"`
	Slide        string `json:"slide,omitempty"`
	Status       string `json:"status"`
	Title        string `json:"title,omitempty"`
	SlideTitle   string `json:"slide_title,omitempty"`
	SlideIndex   int    `json:"slide_index"`
	Slides       int    `json:"slides,omitempty"`
}

// linkResolver looks presentations up once per request on behalf of one
// user.
type linkResolver struct {
	s     *Server
	u     *store.User
	cache map[string]*resolved
}

type resolved struct {
	p   *model.Presentation
	sub auth.Subject
}

func (s *Server) linkResolver(u *store.User) *linkResolver {
	return &linkResolver{s: s, u: u, cache: map[string]*resolved{}}
}

// get returns the presentation if the user may at least read it.
func (lr *linkResolver) get(ctx context.Context, id string) (*resolved, error) {
	if x, ok := lr.cache[id]; ok {
		return x, nil
	}
	var x *resolved
	if model.ValidID(id) {
		p, err := lr.s.store.GetPresentation(ctx, id)
		switch {
		case err == nil:
			sub, err := lr.s.subjectFor(ctx, lr.u, p)
			if err != nil {
				return nil, err
			}
			if auth.Allowed(sub, auth.ActRead) {
				x = &resolved{p: p, sub: sub}
			}
		case !errors.Is(err, store.ErrNotFound):
			return nil, err
		}
	}
	lr.cache[id] = x
	return x, nil
}

func (lr *linkResolver) info(ctx context.Context, ref model.LinkRef) (linkInfo, error) {
	out := linkInfo{Presentation: ref.Presentation, Slide: ref.Slide, Status: linkUnavailable, SlideIndex: -1}
	x, err := lr.get(ctx, ref.Presentation)
	if err != nil || x == nil {
		return out, err
	}
	out.Title, out.Slides = x.p.Title, len(x.p.Slides)
	switch {
	case x.p.Archived:
		out.Status = linkArchived
	case auth.Allowed(x.sub, auth.ActPresent):
		out.Status = linkOK
	default:
		out.Status = linkReadOnly
	}
	if ref.Slide != "" {
		sl, i := x.p.SlideByID(ref.Slide)
		if sl == nil {
			if out.Status == linkOK || out.Status == linkReadOnly {
				out.Status = linkSlideMissing
			}
		} else {
			out.SlideTitle, out.SlideIndex = sl.Title, i
		}
	}
	return out, nil
}

// presentable returns a presentation the user may present now, or
// store.ErrNotFound (also for one they may not see or present: existence
// is not revealed).
func (lr *linkResolver) presentable(ctx context.Context, id string) (*model.Presentation, error) {
	x, err := lr.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if x == nil || !auth.Allowed(x.sub, auth.ActPresent) {
		return nil, store.ErrNotFound
	}
	return x.p, nil
}

// handleResolveLinks reports, for the caller, what each link target is:
// title, slide title and position, and whether they may present it. The
// editor uses it to show link titles and broken links.
func (s *Server) handleResolveLinks(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Refs []model.LinkRef `json:"refs"`
	}
	if err := decode(w, r, 64<<10, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if len(in.Refs) > maxResolveRefs {
		s.fail(w, r, &model.ValidationError{Field: "refs", Message: "too many links"})
		return
	}
	lr := s.linkResolver(principalFrom(r.Context()).user)
	out := make([]linkInfo, 0, len(in.Refs))
	for _, ref := range in.Refs {
		li, err := lr.info(r.Context(), ref)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out = append(out, li)
	}
	writeJSON(w, http.StatusOK, map[string]any{"links": out})
}

// linkStep is one entry of the way back as the console sends it.
type linkStep struct {
	ID    string `json:"id"`
	Slide string `json:"slide"`
	Via   string `json:"via"`
}

// maxStackIn bounds the way back a console may send (it is trimmed to
// live.MaxLinkDepth after checking).
const maxStackIn = 64

// handleLinkEnter makes the presentation the live one after a link (or a
// step back): it starts at the requested slide, with the way back. Every
// step of the way back is checked: steps the caller may no longer present
// are dropped, titles come from the database.
func (s *Server) handleLinkEnter(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	var in struct {
		Slide string     `json:"slide"`
		Via   string     `json:"via"`
		Stack []linkStep `json:"stack"`
	}
	if err := decode(w, r, 16<<10, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if (in.Via != "back" && !live.ValidVia(in.Via)) || (in.Slide != "" && !model.ValidID(in.Slide)) || len(in.Stack) > maxStackIn {
		s.fail(w, r, live.ErrBadAction)
		return
	}
	if p.Archived {
		writeErr(w, http.StatusConflict, "archived", "this presentation is archived")
		return
	}
	lr := s.linkResolver(principalFrom(r.Context()).user)
	stack := make([]live.LinkFrame, 0, len(in.Stack))
	for _, st := range in.Stack {
		if !live.ValidVia(st.Via) || (st.Slide != "" && !model.ValidID(st.Slide)) {
			s.fail(w, r, live.ErrBadAction)
			return
		}
		sp, err := lr.presentable(r.Context(), st.ID)
		if errors.Is(err, store.ErrNotFound) {
			continue // deleted or unshared since: no way back there
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		stack = append(stack, live.LinkFrame{ID: sp.ID, Slide: st.Slide, Title: sp.Title, Via: st.Via})
	}
	// A chain starts presentations by itself only so many times in a row
	// (also with a confirmed loop); then the presenter starts the next one.
	if in.Via == live.ViaAuto && live.AutoHops(stack) > model.MaxAutoHops {
		writeErr(w, http.StatusConflict, "chain_limit", "too many presentations started automatically in a row")
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	found, err := sess.EnterLinked(in.Slide, stack)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.trackRun(r.Context(), r, p, sess, "start")
	from := ""
	if len(stack) > 0 && in.Via != "back" {
		from = stack[len(stack)-1].ID
	}
	s.audit(r.Context(), r, "", "live.link_enter", "presentation", p.ID, "success",
		map[string]any{"via": in.Via, "from": from, "slide": in.Slide, "slide_found": found, "depth": len(stack)})
	writeJSON(w, http.StatusOK, map[string]any{"frame": sess.Snapshot(), "slide_found": found})
}

// handleLinkLeave hands the audience of the presentation over to another
// one the caller may present: the presentation stops and its phones move
// on. The target's code, title and join rules come from the database.
func (s *Server) handleLinkLeave(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	var in struct {
		To  string `json:"to"`
		Via string `json:"via"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if (in.Via != "back" && !live.ValidVia(in.Via)) || in.To == p.ID {
		s.fail(w, r, live.ErrBadAction)
		return
	}
	lr := s.linkResolver(principalFrom(r.Context()).user)
	to, err := lr.presentable(r.Context(), in.To)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.audit(r.Context(), r, "", "live.link_leave", "presentation", p.ID, "denied", map[string]any{"to": textutil.Line(in.To, 32), "via": in.Via})
		}
		s.fail(w, r, err)
		return
	}
	if to.Archived {
		writeErr(w, http.StatusConflict, "archived", "this presentation is archived")
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := sess.LeaveTo(live.LinkTarget{ID: to.ID, Title: to.Title, Code: to.Code, QROnly: to.Settings.JoinQROnly}); err != nil {
		s.fail(w, r, err)
		return
	}
	s.trackRun(r.Context(), r, p, sess, "stop")
	s.audit(r.Context(), r, "", "live.link_leave", "presentation", p.ID, "success", map[string]any{"to": to.ID, "via": in.Via})
	writeJSON(w, http.StatusOK, sess.Snapshot())
}

// linkWarning names a link (or the next presentation) whose target cannot
// be found for the importing user. The reference is kept as it is: the
// editor shows it as broken and lets the user choose a new target.
type linkWarning struct {
	Code         string `json:"code"`
	Field        string `json:"field"`
	Presentation string `json:"presentation"`
	Slide        string `json:"slide,omitempty"`
	Title        string `json:"title,omitempty"`
}

// linkWarnings checks the references of an imported presentation.
func (s *Server) linkWarnings(ctx context.Context, u *store.User, p *model.Presentation) ([]linkWarning, error) {
	refs, fields := p.Refs()
	if len(refs) == 0 {
		return nil, nil
	}
	titles := refTitles(p)
	lr := s.linkResolver(u)
	var out []linkWarning
	for i, ref := range refs {
		li, err := lr.info(ctx, ref)
		if err != nil {
			return nil, err
		}
		if li.Status == linkOK || li.Status == linkReadOnly || li.Status == linkArchived {
			continue
		}
		out = append(out, linkWarning{Code: "unresolved_link", Field: fields[i], Presentation: ref.Presentation, Slide: ref.Slide, Title: titles[i]})
	}
	return out, nil
}

// refTitles returns the title hint of every reference, in Refs order.
func refTitles(p *model.Presentation) []string {
	var out []string
	for _, s := range p.Slides {
		for _, l := range s.Links {
			out = append(out, l.Title)
		}
	}
	if n := p.Settings.Next; n != nil {
		out = append(out, n.Title)
	}
	return out
}

// chainWalk follows the chain of next presentations from `to`, through
// presentations the caller can read, and reports whether it reaches
// `from`. path holds the titles on the way (the last one is `from`'s on a
// loop). The walk stops at a presentation the caller cannot read, at one
// without a next presentation, at one seen before (a loop not through
// `from`, refused when that presentation was saved) or after
// model.MaxChainWalk steps.
func (lr *linkResolver) chainWalk(ctx context.Context, from, to string) (loop bool, path []string, err error) {
	seen := map[string]bool{}
	for id := to; id != "" && len(path) < model.MaxChainWalk; {
		if id == from {
			if x, err := lr.get(ctx, from); err == nil && x != nil {
				path = append(path, x.p.Title)
			}
			return true, path, nil
		}
		if seen[id] {
			return false, path, nil
		}
		seen[id] = true
		x, err := lr.get(ctx, id)
		if err != nil || x == nil {
			return false, path, err
		}
		path = append(path, x.p.Title)
		id = ""
		if n := x.p.Settings.Next; n != nil {
			id = n.Presentation
		}
	}
	return false, path, nil
}

// checkChain refuses a next presentation that leads back to this one
// unless the loop is confirmed (allow_loop). It runs only when the next
// presentation or its confirmation changed, so a change elsewhere in the
// chain does not block saving unrelated edits.
func (s *Server) checkChain(ctx context.Context, u *store.User, p, old *model.Presentation) error {
	n := p.Settings.Next
	if n != nil && n.Presentation == p.ID {
		return &model.ValidationError{Field: "settings.next", Message: "a presentation cannot follow itself"}
	}
	if n == nil || n.AllowLoop {
		return nil
	}
	if old != nil && old.Settings.Next != nil && *old.Settings.Next == *n {
		return nil
	}
	loop, _, err := s.linkResolver(u).chainWalk(ctx, p.ID, n.Presentation)
	if err != nil {
		return err
	}
	if loop {
		return &model.ValidationError{Field: "settings.next", Message: "the next presentations lead back to this one; confirm the loop"}
	}
	return nil
}

// handleChainCheck tells the editor whether choosing `to` as the next
// presentation of `from` makes a loop, before it is saved.
func (s *Server) handleChainCheck(w http.ResponseWriter, r *http.Request) {
	var in struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !model.ValidID(in.From) || !model.ValidID(in.To) {
		s.fail(w, r, &model.ValidationError{Field: "to", Message: "invalid presentation id"})
		return
	}
	loop, path, err := s.linkResolver(principalFrom(r.Context()).user).chainWalk(r.Context(), in.From, in.To)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if path == nil {
		path = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"loop": loop, "path": path})
}
