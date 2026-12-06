package server

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/rom/plenum/internal/ai"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// AI features. Every endpoint answers with the deterministic built-in
// result when AI is off, the presentation opted out, the caller is over
// the per-user limit or the provider fails; "source" tells the client
// which one it got. Prompts never contain participant ids, nicknames,
// e-mail answers or hidden/pending entries.

var (
	errAIOptOut    = errors.New("ai: presentation opted out")
	errAIUserLimit = errors.New("ai: per-user limit")
)

// Limits on what is collected for one AI call.
const (
	aiMaxItemsPerSlide = 200
	aiMaxQuestions     = 200
)

func (s *Server) initAI(d *dynamic) {
	d.ai = ai.New(d.cfg.AI, nil)
	per := d.cfg.AI.RateLimitPerHour
	if per < 1 {
		per = 1
	}
	d.aiLim = s.rl.New("ai", float64(per)/60, max(1, per/4), 50000)
}

// aiMeta is the provenance part of every AI response.
type aiMeta struct {
	// Source is "ai" when the result is AI-generated, else "fallback".
	Source    string `json:"source"`
	Reason    string `json:"reason,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Residency string `json:"residency,omitempty"`
}

func aiReason(err error) string {
	switch {
	case errors.Is(err, errAIOptOut):
		return "opted_out"
	case errors.Is(err, errAIUserLimit):
		return "rate_limited"
	default:
		return ai.Reason(err)
	}
}

// aiGate decides whether an AI call may be made for the caller and p
// (nil for calls that are not about a presentation).
func (s *Server) aiGate(r *http.Request, p *model.Presentation) error {
	if !s.d().ai.Enabled() {
		return ai.ErrDisabled
	}
	if p != nil && p.Settings.AIOptOut {
		return errAIOptOut
	}
	if !s.d().aiLim.Allow(principalFrom(r.Context()).user.ID) {
		return errAIUserLimit
	}
	return nil
}

// aiDone audits an AI call (sizes only, never content) and returns the
// provenance for the response.
func (s *Server) aiDone(r *http.Request, feature, targetType, targetID string, m ai.Meta, items int, err error) aiMeta {
	out := aiMeta{Source: "ai", Provider: m.Provider, Residency: m.Residency}
	outcome := "success"
	if err != nil {
		out = aiMeta{Source: "fallback", Reason: aiReason(err)}
		outcome = "fallback"
	}
	if errors.Is(err, ai.ErrDisabled) {
		return out
	}
	if err != nil && m.Attempts > 0 {
		s.log.Warn("ai call failed", "feature", feature, "provider", m.Provider, "reason", out.Reason)
	}
	s.audit(r.Context(), r, "", "ai."+feature, targetType, targetID, outcome, map[string]any{
		"provider": m.Provider, "kind": m.Kind, "model": m.Model, "residency": m.Residency, "attempts": m.Attempts,
		"input_chars": m.InputChars, "output_chars": m.OutputChars, "items": items,
		"duration_ms": m.Duration.Milliseconds(), "reason": out.Reason,
	})
	return out
}

// handleAIStatus tells the client whether AI features are available.
func (s *Server) handleAIStatus(w http.ResponseWriter, r *http.Request) {
	type prov struct {
		Name      string `json:"name"`
		Kind      string `json:"kind"`
		Residency string `json:"residency"`
	}
	ps := []prov{}
	if s.d().ai.Enabled() {
		for _, p := range s.d().ai.Providers() {
			ps = append(ps, prov{Name: p.Name, Kind: p.Kind, Residency: p.Residency})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": s.d().ai.Enabled(), "providers": ps, "residency": s.aiResidency(),
		"features": []string{"questions", "summary", "followups", "quiz"}, "max_input_chars": s.d().ai.MaxInputChars(),
	})
}

func (s *Server) aiResidency() []string {
	if !s.d().ai.Enabled() {
		return []string{}
	}
	return s.d().ai.Residency()
}

// aiOverview is the admin overview of the AI configuration.
func (s *Server) aiOverview() map[string]any {
	return map[string]any{"enabled": s.d().ai.Enabled(), "providers": s.d().ai.Providers(),
		"rate_limit_per_hour": s.cfg().AI.RateLimitPerHour, "max_input_chars": s.cfg().AI.MaxInputChars}
}

// ---- question generation ----

// handleAIQuestions drafts questions from a PowerPoint file or an outline
// (the same body and query parameters as POST /convert/slides).
func (s *Server) handleAIQuestions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opts := convert.SuggestOptions{Language: q.Get("language"), IncludeContent: q.Get("include_content") == "1",
		AddQA: q.Get("qa") != "0", AddRating: q.Get("rating") != "0"}
	if !validLang(opts.Language) {
		opts.Language = "en"
	}
	body, err := readBody(w, r, convert.MaxPPTXBytes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var src []convert.SourceSlide
	if bytes.HasPrefix(body, []byte("PK\x03\x04")) {
		src, err = convert.ParsePPTX(body)
	} else {
		src, err = convert.ParseOutline(string(body))
	}
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "unsupported", err.Error())
		return
	}
	title := textutil.Line(q.Get("title"), 120)
	if title == "" {
		title = src[0].Title
	}
	var slides []model.Slide
	var m ai.Meta
	err = s.aiGate(r, nil)
	if err == nil {
		in := ai.QuestionsInput{Title: title, Language: opts.Language}
		for _, sl := range src {
			in.Slides = append(in.Slides, ai.SourceSlide{Title: sl.Title, Bullets: sl.Bullets, Notes: sl.Notes})
		}
		slides, m, err = s.d().ai.Questions(r.Context(), in)
	}
	var p *model.Presentation
	if err == nil {
		// Title, language and the optional Q&A and rating slides come
		// from the deterministic generator; the questions from the AI.
		p = convert.Suggest(title, nil, convert.SuggestOptions{Language: opts.Language, AddQA: opts.AddQA, AddRating: opts.AddRating})
		p.Slides = append(slides, p.Slides...)
		if nerr := model.Normalize(p); nerr != nil {
			err = fmt.Errorf("%w: %v", ai.ErrInvalidOutput, nerr)
		}
	}
	meta := s.aiDone(r, "questions", "convert", "", m, len(src), err)
	resp := map[string]any{"source": src, "ai": meta}
	if err != nil {
		resp["images"] = s.storeSlideImages(r, src, opts.IncludeContent)
		p = convert.Suggest(title, src, opts)
		if err := model.Normalize(p); err != nil {
			s.fail(w, r, err)
			return
		}
	} else {
		for i := range src {
			src[i].ImageData = nil
		}
	}
	resp["presentation"] = p
	writeJSON(w, http.StatusOK, resp)
}

// ---- data collection (privacy rules live here) ----

// aiCollect gathers the participant text the AI may see for p: visible
// open-text entries, word-cloud words that are not hidden, free-text form
// answers (never e-mail fields, and none while text moderation is on) and
// visible Q&A questions with their vote counts. Nicknames and participant
// ids are never collected. slideID limits it to one slide ("" = all).
func aiCollect(sess *live.Session, p *model.Presentation, slideID string) ([]ai.Item, []string) {
	var items []ai.Item
	for _, sl := range p.Slides {
		if slideID != "" && sl.ID != slideID {
			continue
		}
		res, err := sess.ResultsFor(sl.ID)
		if err != nil {
			continue
		}
		items = append(items, slideItems(sl, res, p.Settings.TextModeration)...)
	}
	var top []string
	if slideID == "" {
		qa, qtop := aiQuestions(sess)
		items, top = append(items, qa...), qtop
	}
	return items, top
}

// aiQuestions returns the visible Q&A questions (never pending or hidden
// ones) with their vote counts, and their texts.
func aiQuestions(sess *live.Session) ([]ai.Item, []string) {
	var items []ai.Item
	var top []string
	for _, q := range sess.Snapshot().Questions {
		if q.Status == store.StatusHidden || q.Status == store.StatusPending || len(top) >= aiMaxQuestions {
			continue
		}
		items = append(items, ai.Item{Question: "Q&A", Text: q.Body, Votes: q.Votes})
		top = append(top, q.Body)
	}
	return items, top
}

func slideItems(sl model.Slide, res *live.Results, moderated bool) []ai.Item {
	var out []ai.Item
	add := func(q, text string, votes int) {
		if len(out) < aiMaxItemsPerSlide {
			out = append(out, ai.Item{Question: q, Text: text, Votes: votes})
		}
	}
	switch sl.Type {
	case model.OpenText:
		for _, e := range res.Entries {
			if e.Status == store.StatusVisible {
				// A grouped reply counts its identical replies as votes.
				votes := 0
				if e.Count > 1 {
					votes = e.Count
				}
				add(sl.Title, e.Body, votes)
			}
		}
	case model.WordCloud:
		for _, wc := range res.Words {
			add(sl.Title, wc.Text, wc.Count)
		}
	case model.Form:
		if moderated {
			return nil
		}
		for _, f := range res.Fields {
			if !f.Kind.Text() || f.Hidden {
				continue
			}
			for _, t := range f.Texts {
				add(sl.Title+" — "+f.Label, t, 0)
			}
		}
	}
	return out
}

func itemTexts(items []ai.Item) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		if it.Votes > 1 {
			out = append(out, strings.Repeat(it.Text+"\n", min(it.Votes, 4)))
		} else {
			out = append(out, it.Text)
		}
	}
	return out
}

// aiPresentation loads p for a results-level AI feature and its session.
func (s *Server) aiPresentation(w http.ResponseWriter, r *http.Request) (*model.Presentation, *live.Session, bool) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return nil, nil, false
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, false
	}
	return p, sess, true
}

// ---- summaries ----

// handleAISummary groups open answers and Q&A into themes with quotes.
// ?slide=<id> limits it to one slide.
func (s *Server) handleAISummary(w http.ResponseWriter, r *http.Request) {
	p, sess, ok := s.aiPresentation(w, r)
	if !ok {
		return
	}
	slideID := r.URL.Query().Get("slide")
	if slideID != "" {
		if sl, _ := p.SlideByID(slideID); sl == nil {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
	}
	items, _ := aiCollect(sess, p, slideID)
	var sum *ai.Summary
	var m ai.Meta
	err := ai.ErrEmpty
	if len(items) > 0 {
		if err = s.aiGate(r, p); err == nil {
			sum, m, err = s.d().ai.Summarize(r.Context(), ai.SummaryInput{Title: p.Title, Items: items, Language: p.Settings.Language})
		}
	}
	var meta aiMeta
	if errors.Is(err, ai.ErrEmpty) && len(items) == 0 {
		meta = aiMeta{Source: "fallback", Reason: "empty"}
	} else {
		meta = s.aiDone(r, "summary", "presentation", p.ID, m, len(items), err)
	}
	if err != nil {
		sum = fallbackSummary(itemTexts(items))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ai": meta, "overview": sum.Overview, "themes": sum.Themes, "items": len(items)})
}

// fallbackSummary is the deterministic keyword-theme summary.
func fallbackSummary(texts []string) *ai.Summary {
	out := &ai.Summary{Themes: []ai.Theme{}}
	for _, t := range convert.Themes(texts, ai.MaxThemes) {
		out.Themes = append(out.Themes, ai.Theme{Title: capitalizeFirst(t.Term), Quotes: []string{t.Example}, Count: t.Count})
	}
	return out
}

func capitalizeFirst(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// ---- follow-up suggestions ----

// handleAIFollowUps suggests next questions from the results so far.
// ?slide=<id> focuses on one question (the console's "Ask follow-up"):
// only that slide's results and answers are used, plus visible Q&A
// questions with &qa=1, and only open-text and multiple choice questions
// are suggested.
func (s *Server) handleAIFollowUps(w http.ResponseWriter, r *http.Request) {
	p, sess, ok := s.aiPresentation(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	focus := q.Get("slide")
	var in ai.FollowUpInput
	var items []ai.Item
	var top []string
	var lines []ai.ResultLine
	if focus != "" {
		sl, _ := p.SlideByID(focus)
		if sl == nil {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		in.Focus, in.Types = sl.Title, []string{string(model.MultipleChoice), string(model.OpenText)}
		items, _ = aiCollect(sess, p, sl.ID)
		if sl.Type.Interactive() {
			if res, err := sess.ResultsFor(sl.ID); err == nil {
				lines = append(lines, ai.ResultLine{Question: sl.Title, Type: string(sl.Type), Result: resultText(res)})
			}
		}
		if q.Get("qa") == "1" {
			qa, qtop := aiQuestions(sess)
			items, top = append(items, qa...), qtop
		}
	} else {
		items, top = aiCollect(sess, p, "")
		for _, sl := range p.Slides {
			if !sl.Type.Interactive() {
				continue
			}
			if res, err := sess.ResultsFor(sl.ID); err == nil && res.Respondents > 0 {
				lines = append(lines, ai.ResultLine{Question: sl.Title, Type: string(sl.Type), Result: resultText(res)})
			}
		}
	}
	var fs []ai.FollowUp
	var m ai.Meta
	err := ai.ErrEmpty
	if len(items)+len(lines) > 0 {
		if err = s.aiGate(r, p); err == nil {
			in.Title, in.Results, in.Items, in.Language = p.Title, lines, items, p.Settings.Language
			fs, m, err = s.d().ai.FollowUps(r.Context(), in)
		}
	}
	var meta aiMeta
	if errors.Is(err, ai.ErrEmpty) && len(items)+len(lines) == 0 {
		meta = aiMeta{Source: "fallback", Reason: "empty"}
	} else {
		meta = s.aiDone(r, "followups", "presentation", p.ID, m, len(items)+len(lines), err)
	}
	if err != nil {
		fs = []ai.FollowUp{}
		rp := convert.Summarize(p.Title, itemTexts(items), top, p.Settings.Language)
		for i, sl := range rp.Slides {
			if sl.Type == model.Content || model.NormalizeSlide(&rp.Slides[i], i) != nil {
				continue
			}
			if len(in.Types) > 0 && !slices.Contains(in.Types, string(sl.Type)) {
				continue
			}
			fs = append(fs, ai.FollowUp{Slide: rp.Slides[i]})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ai": meta, "suggestions": fs})
}

// resultText renders aggregated results of one slide as plain text: counts,
// percentages and averages only, never who answered.
func resultText(res *live.Results) string {
	var parts []string
	for _, o := range res.Options {
		parts = append(parts, fmt.Sprintf("%s: %d (%.0f%%)", o.Label, o.Count, o.Percent))
	}
	for _, st := range res.Statements {
		parts = append(parts, fmt.Sprintf("%s: average %.1f (n=%d)", st.Label, st.Average, st.Count))
	}
	for i, rk := range res.Ranking {
		parts = append(parts, fmt.Sprintf("#%d %s", i+1, rk.Label))
	}
	for _, pt := range res.Points {
		parts = append(parts, fmt.Sprintf("%s: %.1f points on average", pt.Label, pt.Average))
	}
	if n := res.Number; n != nil {
		parts = append(parts, fmt.Sprintf("mean %.2f, median %.2f, min %.2f, max %.2f", n.Mean, n.Median, n.Min, n.Max))
	}
	for i, wc := range res.Words {
		if i >= 15 {
			break
		}
		parts = append(parts, fmt.Sprintf("%s (%d)", wc.Text, wc.Count))
	}
	return fmt.Sprintf("%d respondents. %s", res.Respondents, strings.Join(parts, "; "))
}
