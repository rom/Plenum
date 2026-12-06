package server

// Result sharing links. Someone who may share a presentation's results
// (auth.ActShareResults: the owner, editors and co-owners, analysts and
// admins; not viewers or moderators) creates a link for people without
// an account. The link opens /s/<token>: a read-only, printable page of
// approved aggregates, themed like the presentation, with a PDF download.
//
// Links are separate from embed links (the live big screen for iframes)
// and from sharing with colleagues (accounts with a share role):
//
//   - the token is 32 random bytes; only its hash is stored, so a
//     database dump does not reveal working links;
//   - a link shows the sessions chosen at creation ("latest" or session
//     ids), never others, and only the sections chosen (charts, quiz
//     leaderboard hidden/top N/anonymised, open text and word clouds,
//     Q&A, breakdowns);
//   - live links compute the figures on every view (cached for a few
//     seconds); frozen links store the rendered figures at creation. The
//     frozen copy is participant data: it is erased with the results
//     (erase, retention purge, deleting the presentation) and dropped when
//     the link is revoked or expires;
//   - every view re-checks that the link is active, that the creator's
//     account still exists, is enabled and may still share the results;
//   - the token travels in the page path (/s/<token>), which is redacted
//     from the access log, served with Referrer-Policy: no-referrer, and
//     in the X-Share-Token header of the API (never in a query string).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rom/plenum/internal/analytics"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
	"github.com/rom/plenum/internal/wordgroup"
)

// Result sharing limits.
const (
	shareHeader        = "X-Share-Token"
	sharePrefix        = "r1_"
	MaxShareLabel      = 120
	MaxShareSessions   = 10
	MaxShareBreakdowns = 10
	MaxShareExpiryDays = 365
	MaxLeaderboardSize = 10
	maxShareInputBytes = 8 << 10
	// maxSnapshotBytes bounds a stored frozen snapshot.
	maxSnapshotBytes = 4 << 20
	// shareCacheTTL is how long a live link's figures are reused.
	shareCacheTTL = 5 * time.Second
	shareCacheMax = 500
	// ShareLatest selects the latest session (live: whatever is latest
	// when the link is opened).
	ShareLatest = "latest"
)

// Leaderboard modes.
const (
	LeaderHidden    = "hidden"
	LeaderTop       = "top"
	LeaderAnonymous = "anonymous"
)

var shareTokenRE = regexp.MustCompile(`^` + sharePrefix + `[A-Za-z0-9_-]{43}$`)

// shareSpec is what a link shows.
type shareSpec struct {
	Sessions        []string                  `json:"sessions"`
	Questions       bool                      `json:"questions"`
	OpenText        bool                      `json:"open_text"`
	QA              bool                      `json:"qa"`
	Leaderboard     string                    `json:"leaderboard"`
	LeaderboardSize int                       `json:"leaderboard_size,omitempty"`
	Breakdowns      []analytics.BreakdownSpec `json:"breakdowns"`
	ShowCode        bool                      `json:"show_code"`
	Embed           bool                      `json:"embed"`
}

// validate checks and normalises the spec against p.
func (sp *shareSpec) validate(p *model.Presentation) error {
	if len(sp.Sessions) == 0 {
		sp.Sessions = []string{ShareLatest}
	}
	if len(sp.Sessions) > MaxShareSessions {
		return &model.ValidationError{Field: "sessions", Message: fmt.Sprintf("at most %d sessions", MaxShareSessions)}
	}
	seen := map[string]bool{}
	var ids []string
	for _, id := range sp.Sessions {
		if id != ShareLatest && !model.ValidID(id) {
			return &model.ValidationError{Field: "sessions", Message: "unknown session"}
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sp.Sessions = ids
	switch sp.Leaderboard {
	case "":
		sp.Leaderboard = LeaderHidden
	case LeaderHidden, LeaderTop, LeaderAnonymous:
	default:
		return &model.ValidationError{Field: "leaderboard", Message: "must be hidden, top or anonymous"}
	}
	if sp.Leaderboard == LeaderHidden {
		sp.LeaderboardSize = 0
	} else if sp.LeaderboardSize == 0 {
		sp.LeaderboardSize = MaxLeaderboardSize
	} else if sp.LeaderboardSize < 1 || sp.LeaderboardSize > MaxLeaderboardSize {
		return &model.ValidationError{Field: "leaderboard_size", Message: fmt.Sprintf("must be between 1 and %d", MaxLeaderboardSize)}
	}
	if len(sp.Breakdowns) > MaxShareBreakdowns {
		return &model.ValidationError{Field: "breakdowns", Message: fmt.Sprintf("at most %d breakdowns", MaxShareBreakdowns)}
	}
	for _, b := range sp.Breakdowns {
		src, _ := p.SlideByID(b.Source)
		tgt, _ := p.SlideByID(b.Target)
		if src == nil || tgt == nil || !analytics.BreakdownSource(src) || analytics.BreakdownTarget(tgt) == "" || b.Source == b.Target ||
			(b.Statement != "" && !model.ValidID(b.Statement)) {
			return &model.ValidationError{Field: "breakdowns", Message: "each breakdown needs a single-choice source and a different supported target"}
		}
	}
	if !sp.Questions && !sp.OpenText && !sp.QA && sp.Leaderboard == LeaderHidden && len(sp.Breakdowns) == 0 {
		return &model.ValidationError{Field: "sections", Message: "choose at least one thing to share"}
	}
	return nil
}

// ---- the shared document ----

// shareDoc is what recipients see: a format-neutral, aggregate-only
// rendering of the chosen sessions and sections. Frozen links store it.
type shareDoc struct {
	Title       string         `json:"title"`
	Lang        string         `json:"lang,omitempty"`
	GeneratedAt int64          `json:"generated_at"`
	MinGroup    int            `json:"min_group"`
	Sections    []shareSection `json:"sections"`
}

type shareSection struct {
	Session      string          `json:"session"`
	Participants int             `json:"participants"`
	Slides       []shareSlide    `json:"slides"`
	QA           []shareQuestion `json:"qa,omitempty"`
}

type shareSlide struct {
	Number      int             `json:"number,omitempty"`
	Type        model.SlideType `json:"type,omitempty"`
	Kind        string          `json:"kind"` // question, leaderboard, chart, breakdown
	Title       string          `json:"title"`
	Respondents int             `json:"respondents,omitempty"`
	ShowCount   bool            `json:"show_count,omitempty"`
	Suppressed  bool            `json:"suppressed,omitempty"`
	Blocks      []shareBlock    `json:"blocks"`
}

type shareBlock struct {
	Kind      export.BlockKind `json:"kind"`
	Title     string           `json:"title,omitempty"`
	Bars      []shareBar       `json:"bars,omitempty"`
	Max       float64          `json:"max,omitempty"`
	Words     []live.WordCount `json:"words,omitempty"`
	Items     []string         `json:"items,omitempty"`
	Points    []sharePoint     `json:"points,omitempty"`
	XLabel    string           `json:"x_label,omitempty"`
	YLabel    string           `json:"y_label,omitempty"`
	Quadrants []string         `json:"quadrants,omitempty"`
	Head      []string         `json:"head,omitempty"`
	Rows      [][]string       `json:"rows,omitempty"`
	More      int              `json:"more,omitempty"`
}

type shareBar struct {
	Label     string  `json:"label"`
	Value     float64 `json:"value"`
	Display   string  `json:"display"`
	Highlight bool    `json:"highlight,omitempty"`
}

type sharePoint struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Label string  `json:"label,omitempty"`
}

type shareQuestion struct {
	Body     string   `json:"body"`
	Votes    int      `json:"votes"`
	Answered bool     `json:"answered,omitempty"`
	Replies  []string `json:"replies,omitempty"`
}

func shareBlocks(bs []export.Block) []shareBlock {
	out := make([]shareBlock, 0, len(bs))
	for _, b := range bs {
		sb := shareBlock{Kind: b.Kind, Title: b.Title, Max: b.Max, Words: b.Words, Items: b.Items, XLabel: b.XLabel, YLabel: b.YLabel,
			Quadrants: b.Quadrants, Head: b.Head, Rows: b.Rows, More: b.More}
		for _, x := range b.Bars {
			sb.Bars = append(sb.Bars, shareBar{Label: x.Label, Value: x.Value, Display: x.Display, Highlight: x.Highlight})
		}
		for _, p := range b.Points {
			sb.Points = append(sb.Points, sharePoint{X: p.X, Y: p.Y, Label: p.Label})
		}
		out = append(out, sb)
	}
	return out
}

func exportBlocks(bs []shareBlock) []export.Block {
	out := make([]export.Block, 0, len(bs))
	for _, b := range bs {
		eb := export.Block{Kind: b.Kind, Title: b.Title, Max: b.Max, Words: b.Words, Items: b.Items, XLabel: b.XLabel, YLabel: b.YLabel,
			Quadrants: b.Quadrants, Head: b.Head, Rows: b.Rows, More: b.More, Layout: "horizontal"}
		for _, x := range b.Bars {
			eb.Bars = append(eb.Bars, export.Bar{Label: x.Label, Value: x.Value, Display: x.Display, Highlight: x.Highlight})
		}
		for _, p := range b.Points {
			eb.Points = append(eb.Points, export.PlotPoint{X: p.X, Y: p.Y, Label: p.Label})
		}
		out = append(out, eb)
	}
	return out
}

// sanitizeSlide removes what a link must never show from a rendered
// slide: individual pin positions and free-text form answers (both are
// single participants' answers that no moderator approved).
func sanitizeSlide(rs *export.ReportSlide) {
	var keep []export.Block
	for _, b := range rs.Blocks {
		switch {
		case rs.Type == model.Pin && b.Kind == export.KindPlot:
			continue
		case rs.Type == model.Form && b.Kind == export.KindList:
			continue
		}
		keep = append(keep, b)
	}
	rs.Blocks = keep
}

// shareParts are the data a document is built from.
type shareParts struct {
	p    *model.Presentation
	sp   *shareSpec
	ix   *analytics.Index
	bx   *analytics.Index
	res  *store.Results
	view *live.ShareView // nil when "latest" is not selected
	lang string
}

// buildShareDoc renders the document of a link. It also returns the time
// of the oldest answer it covers (for the retention of frozen copies).
func (s *Server) buildShareDoc(ctx context.Context, p *model.Presentation, sp *shareSpec) (*shareDoc, int64, error) {
	ix, res, err := s.analyticsData(ctx, p)
	if err != nil {
		return nil, 0, err
	}
	sh := &shareParts{p: p, sp: sp, ix: ix, res: res, lang: p.Settings.Language,
		bx: analytics.NewIndex(p, ix.Sessions, res, s.breakdownMin(p))}
	if contains(sp.Sessions, ShareLatest) {
		sess, err := s.live.Get(ctx, p.ID)
		if err != nil {
			return nil, 0, err
		}
		sh.view = sess.ShareSnapshot()
	}
	now := s.now()
	doc := &shareDoc{Title: textutil.Line(p.Title, model.MaxPresTitle), Lang: p.Settings.Language, GeneratedAt: now.UnixMilli(), MinGroup: ix.MinGroup}
	since := now.UnixMilli()
	var idx []int
	for _, id := range sp.Sessions {
		var sec *shareSection
		i := -1
		if id == ShareLatest {
			i = len(ix.Sessions) - 1
			sec = sh.latestSection(i)
		} else if i = ix.SessionIndex(id); i >= 0 {
			sec = sh.storedSection(i)
		}
		if sec == nil {
			continue // erased, or never existed
		}
		if i >= 0 {
			idx = append(idx, i)
			for _, b := range sp.Breakdowns {
				if bd, err := sh.bx.Breakdown(i, b); err == nil {
					rs := bd.ReportSlide(sh.lang, 0)
					sec.Slides = append(sec.Slides, shareSlide{Kind: "breakdown", Title: rs.Title, Respondents: rs.Respondents,
						ShowCount: rs.ShowCount, Blocks: shareBlocks(rs.Blocks)})
				}
			}
		}
		doc.Sections = append(doc.Sections, *sec)
	}
	if t := oldestAnswer(ix, res, idx); t > 0 && t < since {
		since = t
	}
	return doc, since, nil
}

// suppressed reports whether a question's figures must be hidden.
func (sh *shareParts) suppressed(respondents, participants int) bool {
	return respondents > 0 && (respondents < sh.ix.MinGroup || participants < sh.ix.MinGroup)
}

func (sh *shareParts) suppressedBlocks() []shareBlock {
	l := analytics.OutLabels(sh.lang)
	return []shareBlock{{Kind: export.KindList, Items: []string{fmt.Sprintf(l.SmallGroup, sh.ix.MinGroup)}}}
}

// wanted reports whether the spec shares slides of type t.
func (sh *shareParts) wanted(t model.SlideType) bool {
	if t == model.OpenText || t == model.WordCloud {
		return sh.sp.OpenText
	}
	return sh.sp.Questions
}

// latestSection renders the current (live) results.
func (sh *shareParts) latestSection(i int) *shareSection {
	v := sh.view
	sec := &shareSection{Participants: v.Participants, Slides: []shareSlide{}}
	if i >= 0 {
		sec.Session = sh.ix.SessionLabel(i)
	}
	base := export.BuildReport(export.ReportInput{Presentation: sh.p, Results: v.Results, Now: time.Now()})
	for _, rs := range base.Slides {
		switch {
		case rs.Type == model.Leaderboard:
			if sh.sp.Leaderboard == LeaderHidden {
				continue
			}
			sl := sh.p.Slides[rs.Number-1]
			if b, ok := sh.leaderboard(v.Results[sl.ID]); ok {
				sec.Slides = append(sec.Slides, shareSlide{Number: rs.Number, Type: rs.Type, Kind: "leaderboard", Title: rs.Title, Blocks: []shareBlock{b}})
			}
		case rs.Type == model.Content:
			if sh.sp.Questions {
				sec.Slides = append(sec.Slides, shareSlide{Number: rs.Number, Type: rs.Type, Kind: "chart", Title: rs.Title, Blocks: shareBlocks(rs.Blocks)})
			}
		default:
			if !sh.wanted(rs.Type) {
				continue
			}
			sanitizeSlide(&rs)
			ss := shareSlide{Number: rs.Number, Type: rs.Type, Kind: "question", Title: rs.Title, Respondents: rs.Respondents, ShowCount: rs.ShowCount,
				Blocks: shareBlocks(rs.Blocks)}
			if sh.suppressed(rs.Respondents, v.Participants) {
				ss.Suppressed, ss.Blocks = true, sh.suppressedBlocks()
			}
			sec.Slides = append(sec.Slides, ss)
		}
	}
	if sh.sp.QA {
		for _, q := range v.Questions {
			if len(sec.QA) == export.MaxReportQuestions {
				break
			}
			sq := shareQuestion{Body: textutil.Line(q.Body, export.MaxReportTextRunes), Votes: q.Votes, Answered: q.Status == store.StatusAnswered}
			for _, r := range q.Replies {
				sq.Replies = append(sq.Replies, textutil.Line(r.Body, export.MaxReportTextRunes))
			}
			sec.QA = append(sec.QA, sq)
		}
	}
	return sec
}

// leaderboard renders the quiz leaderboard: the top N, by nickname or
// anonymised to ranks.
func (sh *shareParts) leaderboard(r *live.Results) (shareBlock, bool) {
	if r == nil || len(r.Leaderboard) == 0 {
		return shareBlock{}, false
	}
	l := export.BuildReport(export.ReportInput{Presentation: sh.p, Now: time.Now()}).L
	b := shareBlock{Kind: export.KindBars, Title: l.Score}
	for _, e := range r.Leaderboard {
		if len(b.Bars) == sh.sp.LeaderboardSize {
			break
		}
		label := "#" + strconv.Itoa(e.Rank)
		if sh.sp.Leaderboard == LeaderTop {
			label += " " + textutil.Line(e.Nickname, model.MaxNicknameRune)
		}
		b.Bars = append(b.Bars, shareBar{Label: label, Value: float64(e.Score), Display: strconv.Itoa(e.Score)})
		b.Max = max(b.Max, float64(e.Score))
	}
	return b, true
}

// storedSection renders a stored session (suppressed aggregates).
func (sh *shareParts) storedSection(i int) *shareSection {
	g := sh.ix.Session(i)
	sec := &shareSection{Session: sh.ix.SessionLabel(i), Participants: g.Participants, Slides: []shareSlide{}}
	var slides []export.ReportSlide
	slides = append(slides, sh.ix.QuestionSlides(g, sh.lang, false)...)
	slides = append(slides, sh.ix.QuestionSlides(g, sh.lang, true)...)
	l := analytics.OutLabels(sh.lang)
	el := export.BuildReport(export.ReportInput{Presentation: sh.p, Now: time.Now()}).L
	for _, rs := range slides {
		if !sh.wanted(rs.Type) {
			continue
		}
		ss := shareSlide{Number: rs.Number, Type: rs.Type, Kind: "question", Title: rs.Title, Respondents: rs.Respondents, ShowCount: rs.ShowCount,
			Blocks: shareBlocks(rs.Blocks)}
		if sh.suppressed(rs.Respondents, g.Participants) {
			ss.Suppressed, ss.Blocks = true, sh.suppressedBlocks()
		} else if rs.Type == model.OpenText {
			texts := sh.ix.Texts(i, sh.p.Slides[rs.Number-1].ID)
			if len(texts) > 0 {
				th := export.Block{Kind: export.KindBars, Title: l.Themes}
				for _, t := range convert.Themes(texts, 10) {
					th.Bars = append(th.Bars, export.Bar{Label: t.Term, Value: float64(t.Count), Display: strconv.Itoa(t.Count)})
					th.Max = max(th.Max, float64(t.Count))
				}
				list := export.Block{Kind: export.KindList, Title: el.Answers}
				// Identical replies are listed once with their count.
				groups := wordgroup.GroupReplies(sh.ix.Replies(i, sh.p.Slides[rs.Number-1].ID))
				for _, g := range groups {
					if len(list.Items) == export.MaxReportTexts {
						break
					}
					list.Items = append(list.Items, export.ReplyText(textutil.Line(g.Text, export.MaxReportTextRunes), g.Count))
				}
				list.More = len(groups) - len(list.Items)
				var bs []export.Block
				if len(th.Bars) > 0 {
					bs = append(bs, th)
				}
				ss.Blocks = append(ss.Blocks, shareBlocks(append(bs, list))...)
			}
		}
		sec.Slides = append(sec.Slides, ss)
	}
	if sh.sp.QA {
		sec.QA = storedQuestions(sh.ix, sh.res, i)
	}
	return sec
}

// storedQuestions lists the visible and answered Q&A questions asked in
// session i with their public replies (no authors, no merged duplicates).
func storedQuestions(ix *analytics.Index, res *store.Results, i int) []shareQuestion {
	from, to := sessionWindow(ix, i)
	votes := map[string]int{}
	for _, v := range res.Votes {
		votes[v.QuestionID]++
	}
	replies := map[string][]string{}
	for _, r := range res.Replies {
		if r.Visibility == model.ReplyPublic {
			replies[r.QuestionID] = append(replies[r.QuestionID], textutil.Line(r.Body, export.MaxReportTextRunes))
		}
	}
	var out []shareQuestion
	for _, q := range res.Questions {
		if q.MergedInto != "" || (q.Status != store.StatusVisible && q.Status != store.StatusAnswered) || q.CreatedAt < from || (to > 0 && q.CreatedAt >= to) {
			continue
		}
		out = append(out, shareQuestion{Body: textutil.Line(q.Body, export.MaxReportTextRunes), Votes: votes[q.ID],
			Answered: q.Status == store.StatusAnswered, Replies: replies[q.ID]})
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Votes > out[b].Votes })
	if len(out) > export.MaxReportQuestions {
		out = out[:export.MaxReportQuestions]
	}
	return out
}

// sessionWindow is the time range of session i: from its start (the first
// session also takes anything older) to the start of the next (0: open).
func sessionWindow(ix *analytics.Index, i int) (int64, int64) {
	var from, to int64
	if i > 0 {
		from = ix.Sessions[i].StartedAt
	}
	if i+1 < len(ix.Sessions) {
		to = ix.Sessions[i+1].StartedAt
	}
	return from, to
}

// oldestAnswer is the time of the oldest answer, entry, question or join
// in the sessions idx (0 when there is none).
func oldestAnswer(ix *analytics.Index, res *store.Results, idx []int) int64 {
	var oldest int64
	see := func(ms int64) {
		for _, i := range idx {
			from, to := sessionWindow(ix, i)
			if ms >= from && (to == 0 || ms < to) && (oldest == 0 || ms < oldest) {
				oldest = ms
				return
			}
		}
	}
	for _, r := range res.Responses {
		see(r.CreatedAt)
	}
	for _, e := range res.Entries {
		see(e.CreatedAt)
	}
	for _, q := range res.Questions {
		see(q.CreatedAt)
	}
	for _, p := range res.Participants {
		see(p.CreatedAt)
	}
	return oldest
}

// shareReport turns a document into a PDF report (aggregates only).
func (s *Server) shareReport(r *http.Request, p *model.Presentation, doc *shareDoc) *export.Report {
	rep := export.BuildReport(export.ReportInput{Presentation: p, Now: time.UnixMilli(doc.GeneratedAt)})
	rep.Title, rep.Slides, rep.Questions, rep.Followup = doc.Title, nil, nil, nil
	rep.Logo = s.reportLogo(r, p)
	multi := len(doc.Sections) > 1
	participants := 0
	for _, sec := range doc.Sections {
		participants = max(participants, sec.Participants)
		suffix := ""
		if multi && sec.Session != "" {
			suffix = " · " + sec.Session
		}
		for _, sl := range sec.Slides {
			if len(rep.Slides) < export.MaxReportSlides {
				rep.Slides = append(rep.Slides, export.ReportSlide{Number: sl.Number, Type: sl.Type, Title: sl.Title + suffix,
					Respondents: sl.Respondents, ShowCount: sl.ShowCount, Blocks: exportBlocks(sl.Blocks)})
			}
		}
		if len(sec.QA) > 0 && len(rep.Slides) < export.MaxReportSlides {
			b := export.Block{Kind: export.KindTable, Head: []string{rep.L.QA, rep.L.Votes}}
			for _, q := range sec.QA {
				b.Rows = append(b.Rows, []string{q.Body, strconv.Itoa(q.Votes)})
				for _, a := range q.Replies {
					b.Rows = append(b.Rows, []string{"– " + a, ""})
				}
			}
			if len(b.Rows) > export.MaxReportRows {
				b.More = len(b.Rows) - export.MaxReportRows
				b.Rows = b.Rows[:export.MaxReportRows]
			}
			rep.Slides = append(rep.Slides, export.ReportSlide{Title: rep.L.QA + suffix, Blocks: []export.Block{b}})
		}
	}
	rep.Participants = participants
	export.AddDataTables(rep)
	return rep
}

// ---- cache of live documents ----

type shareCacheEntry struct {
	doc *shareDoc
	pid string
	at  time.Time
}

type shareCache struct {
	mu sync.Mutex
	m  map[string]shareCacheEntry
}

func (c *shareCache) get(id string, now time.Time) *shareDoc {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[id]
	if !ok || now.Sub(e.at) > shareCacheTTL || now.Before(e.at) {
		return nil
	}
	return e.doc
}

func (c *shareCache) put(id, pid string, doc *shareDoc, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) >= shareCacheMax {
		c.m = map[string]shareCacheEntry{}
	}
	c.m[id] = shareCacheEntry{doc: doc, pid: pid, at: now}
}

// drop forgets the documents of a presentation ("" forgets all), so that
// erased results disappear from live links at once.
func (c *shareCache) drop(pid string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, e := range c.m {
		if pid == "" || e.pid == pid {
			delete(c.m, id)
		}
	}
}

// ---- operator API ----

type shareInput struct {
	Label string `json:"label"`
	Mode  string `json:"mode"`
	// ExpiresInDays: 0 means the link does not expire.
	ExpiresInDays int `json:"expires_in_days"`
	shareSpec
}

type shareView struct {
	store.ResultShare
	Spec          shareSpec `json:"spec"`
	State         string    `json:"state"` // active, revoked, expired, erased
	CreatedByName string    `json:"created_by_name,omitempty"`
}

func (s *Server) shareState(x *store.ResultShare) string {
	switch {
	case x.RevokedAt > 0:
		return "revoked"
	case x.ExpiresAt > 0 && s.now().UnixMilli() >= x.ExpiresAt:
		return "expired"
	case x.ErasedAt > 0:
		return "erased"
	}
	return "active"
}

func (s *Server) shareViewOf(ctx context.Context, x store.ResultShare, names map[string]string) shareView {
	v := shareView{ResultShare: x, State: s.shareState(&x)}
	_ = json.Unmarshal([]byte(x.Spec), &v.Spec)
	if names != nil {
		if n, ok := names[x.CreatedBy]; ok {
			v.CreatedByName = n
		} else if u, err := s.store.GetUser(ctx, x.CreatedBy); err == nil {
			v.CreatedByName = u.Name
			if v.CreatedByName == "" {
				v.CreatedByName = u.Email
			}
			names[x.CreatedBy] = v.CreatedByName
		} else {
			names[x.CreatedBy] = ""
		}
	}
	return v
}

func (s *Server) shareURL(tok string) string {
	return strings.TrimRight(s.cfg().Server.PublicURL, "/") + "/s/" + tok
}

func (s *Server) handleListResultShares(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActShareResults)
	if !ok {
		return
	}
	list, err := s.store.ListResultShares(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	names := map[string]string{}
	out := make([]shareView, 0, len(list))
	for _, x := range list {
		out = append(out, s.shareViewOf(r.Context(), x, names))
	}
	writeJSON(w, http.StatusOK, map[string]any{"links": out, "embed_enabled": s.cfg().Integrations.Embed.Enabled,
		"max_expiry_days": MaxShareExpiryDays, "max_leaderboard": MaxLeaderboardSize, "min_group": max(s.cfg().Privacy.MinGroupSize, 1)})
}

func (s *Server) handleCreateResultShare(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActShareResults)
	if !ok {
		return
	}
	var in shareInput
	if err := decode(w, r, maxShareInputBytes, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.Label = textutil.Line(in.Label, MaxShareLabel)
	switch {
	case in.Label == "":
		s.fail(w, r, &model.ValidationError{Field: "label", Message: "enter a label"})
		return
	case in.Mode != store.ShareModeLive && in.Mode != store.ShareModeFrozen:
		s.fail(w, r, &model.ValidationError{Field: "mode", Message: "must be live or frozen"})
		return
	case in.ExpiresInDays < 0 || in.ExpiresInDays > MaxShareExpiryDays:
		s.fail(w, r, &model.ValidationError{Field: "expires_in_days", Message: fmt.Sprintf("must be between 0 and %d", MaxShareExpiryDays)})
		return
	}
	sp := in.shareSpec
	if err := sp.validate(p); err != nil {
		s.fail(w, r, err)
		return
	}
	if sp.Embed && !s.cfg().Integrations.Embed.Enabled {
		sp.Embed = false
	}
	now := s.now()
	x := &store.ResultShare{ID: model.NewID(), PresentationID: p.ID, Label: in.Label, Mode: in.Mode,
		CreatedBy: principalFrom(r.Context()).user.ID, CreatedAt: now.UnixMilli()}
	if in.ExpiresInDays > 0 {
		x.ExpiresAt = now.Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour).UnixMilli()
	}
	// Sessions must exist when the link is made (a live link whose
	// session is erased later just shows nothing).
	ix, _, err := s.analyticsData(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, id := range sp.Sessions {
		if id != ShareLatest && ix.SessionIndex(id) < 0 {
			writeErr(w, http.StatusNotFound, "not_found", "unknown session")
			return
		}
	}
	if in.Mode == store.ShareModeFrozen {
		doc, since, err := s.buildShareDoc(r.Context(), p, &sp)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		b, _ := json.Marshal(doc)
		if len(b) > maxSnapshotBytes {
			writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "the snapshot is too large: choose fewer sessions or sections")
			return
		}
		x.Snapshot, x.DataSince = string(b), since
	}
	b, _ := json.Marshal(sp)
	x.Spec = string(b)
	tok := sharePrefix + auth.RandomToken(32)
	x.TokenHash = auth.HashToken(tok)
	if err := s.store.CreateResultShare(r.Context(), x); err != nil {
		if errors.Is(err, store.ErrTooManyShares) {
			writeErr(w, http.StatusConflict, "limit", "this presentation has too many active result links")
			return
		}
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "result_share.create", "presentation", p.ID, "success", map[string]any{"share": x.ID, "label": x.Label,
		"mode": x.Mode, "expires_at": x.ExpiresAt, "sessions": sp.Sessions, "qa": sp.QA, "open_text": sp.OpenText,
		"leaderboard": sp.Leaderboard, "breakdowns": len(sp.Breakdowns), "show_code": sp.ShowCode, "embed": sp.Embed})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"link": s.shareViewOf(r.Context(), *x, map[string]string{}), "url": s.shareURL(tok), "token": tok})
}

func (s *Server) handleRevokeResultShare(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActShareResults)
	if !ok {
		return
	}
	sid := r.PathValue("sid")
	if !model.ValidID(sid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if err := s.store.RevokeResultShare(r.Context(), p.ID, sid, principalFrom(r.Context()).user.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.shares.drop(p.ID)
	s.audit(r.Context(), r, "", "result_share.revoke", "presentation", p.ID, "success", map[string]any{"share": sid})
	w.WriteHeader(http.StatusNoContent)
}

// ---- recipients ----

// shareAccess is an opened link.
type shareAccess struct {
	x    *store.ResultShare
	p    *model.Presentation
	spec shareSpec
}

// openShare resolves a token. It writes the error response itself.
func (s *Server) openShare(w http.ResponseWriter, r *http.Request, tok string) (*shareAccess, bool) {
	if s.d().lim.shareView != nil && !s.d().lim.shareView.Allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
		return nil, false
	}
	a, code := s.resolveShare(r.Context(), tok)
	switch code {
	case "":
		return a, true
	case "share_invalid":
		writeErr(w, http.StatusNotFound, code, "this link does not exist")
	case "share_revoked":
		writeErr(w, http.StatusGone, code, "this link was revoked")
	case "share_expired":
		writeErr(w, http.StatusGone, code, "this link has expired")
	case "share_erased":
		writeErr(w, http.StatusGone, code, "these results were erased")
	case "share_unavailable":
		writeErr(w, http.StatusGone, code, "these results are no longer available")
	default:
		writeErr(w, http.StatusServiceUnavailable, "unavailable", "try again later")
	}
	return nil, false
}

// resolveShare checks a token and the link behind it. The code is "" for
// a usable link, otherwise an error code (or "error" for a failure).
func (s *Server) resolveShare(ctx context.Context, tok string) (*shareAccess, string) {
	if !shareTokenRE.MatchString(tok) {
		return nil, "share_invalid"
	}
	x, err := s.store.ResultShareByToken(ctx, auth.HashToken(tok))
	if errors.Is(err, store.ErrNotFound) {
		return nil, "share_invalid"
	} else if err != nil {
		return nil, "error"
	}
	switch s.shareState(x) {
	case "revoked":
		return nil, "share_revoked"
	case "expired":
		return nil, "share_expired"
	case "erased":
		return nil, "share_erased"
	}
	p, err := s.store.GetPresentation(ctx, x.PresentationID)
	if err != nil || p.Archived {
		return nil, "share_unavailable"
	}
	u, err := s.store.GetUser(ctx, x.CreatedBy)
	if err != nil || u.Disabled {
		return nil, "share_unavailable"
	}
	if sub, err := s.subjectFor(ctx, u, p); err != nil || !auth.Allowed(sub, auth.ActShareResults) {
		return nil, "share_unavailable"
	}
	a := &shareAccess{x: x, p: p}
	if err := json.Unmarshal([]byte(x.Spec), &a.spec); err != nil {
		return nil, "share_unavailable"
	}
	return a, ""
}

// shareDocument returns the document of an opened link.
func (s *Server) shareDocument(ctx context.Context, a *shareAccess) (*shareDoc, error) {
	if a.x.Mode == store.ShareModeFrozen {
		var doc shareDoc
		if err := json.Unmarshal([]byte(a.x.Snapshot), &doc); err != nil {
			return nil, err
		}
		return &doc, nil
	}
	now := s.now()
	if doc := s.shares.get(a.x.ID, now); doc != nil {
		return doc, nil
	}
	// The presentation may have changed since the link was made: drop
	// breakdowns that no longer fit instead of failing.
	sp := a.spec
	var bds []analytics.BreakdownSpec
	for _, b := range sp.Breakdowns {
		one := shareSpec{Sessions: []string{ShareLatest}, Breakdowns: []analytics.BreakdownSpec{b}, Questions: true}
		if one.validate(a.p) == nil {
			bds = append(bds, b)
		}
	}
	sp.Breakdowns = bds
	doc, _, err := s.buildShareDoc(ctx, a.p, &sp)
	if err != nil {
		return nil, err
	}
	s.shares.put(a.x.ID, a.p.ID, doc, now)
	return doc, nil
}

type sharePublic struct {
	Mode      string    `json:"mode"`
	CreatedAt int64     `json:"created_at"`
	ExpiresAt int64     `json:"expires_at,omitempty"`
	Embed     bool      `json:"embed"`
	Code      string    `json:"code,omitempty"`
	JoinURL   string    `json:"join_url,omitempty"`
	Theme     string    `json:"theme"`
	Font      string    `json:"font,omitempty"`
	Primary   string    `json:"primary_color,omitempty"`
	Accent    string    `json:"accent_color,omitempty"`
	Doc       *shareDoc `json:"doc"`
}

func shareHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
}

// handleSharedResults is the recipients' API: the document of a link.
func (s *Server) handleSharedResults(w http.ResponseWriter, r *http.Request) {
	shareHeaders(w)
	a, ok := s.openShare(w, r, r.Header.Get(shareHeader))
	if !ok {
		return
	}
	doc, err := s.shareDocument(r.Context(), a)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	now := s.now().UnixMilli()
	if first, err := s.store.RecordResultShareView(r.Context(), a.x.ID, now); err != nil {
		s.log.Warn("recording a result link view failed", "err", err)
	} else if first {
		s.audit(r.Context(), r, "result-link", "result_share.first_view", "presentation", a.p.ID, "success", map[string]any{"share": a.x.ID})
	}
	set := a.p.Settings
	out := sharePublic{Mode: a.x.Mode, CreatedAt: a.x.CreatedAt, ExpiresAt: a.x.ExpiresAt, Embed: a.spec.Embed,
		Theme: set.Theme, Font: set.Font, Primary: set.PrimaryColor, Accent: set.AccentColor, Doc: doc}
	if a.spec.ShowCode && !a.p.Archived {
		out.Code = a.p.Code
		out.JoinURL = strings.TrimRight(s.cfg().Server.PublicURL, "/") + "/j/" + a.p.Code
	}
	writeJSON(w, http.StatusOK, out)
}

// handleSharedResultsPDF downloads the document of a link as PDF.
func (s *Server) handleSharedResultsPDF(w http.ResponseWriter, r *http.Request) {
	shareHeaders(w)
	a, ok := s.openShare(w, r, r.Header.Get(shareHeader))
	if !ok {
		return
	}
	doc, err := s.shareDocument(r.Context(), a)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var buf strings.Builder
	if err := export.WritePDF(&buf, s.shareReport(r, a.p, doc)); err != nil {
		s.fail(w, r, err)
		return
	}
	name := safeFilename(doc.Title) + "-results-" + time.UnixMilli(doc.GeneratedAt).UTC().Format("20060102") + ".pdf"
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write([]byte(buf.String()))
}

// handleSharePage serves the app for /s/<token>. The page may be framed
// (by integrations.frame_ancestors) only when embedding is on and the
// link allows it; it is never indexed and never sends a Referer.
func (s *Server) handleSharePage(w http.ResponseWriter, r *http.Request) {
	shareHeaders(w)
	if s.d().lim.shareView != nil && !s.d().lim.shareView.Allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
		return
	}
	if s.cfg().Integrations.Embed.Enabled {
		if a, code := s.resolveShare(r.Context(), r.PathValue("token")); code == "" && a.spec.Embed {
			w.Header().Set("Content-Security-Policy", s.d().integ.cspEmbed)
		}
	}
	s.handleStatic(w, r)
}

// redactPath hides secrets in request paths before they are logged: the
// token of a result link.
func redactPath(p string) string {
	if strings.HasPrefix(p, "/s/") {
		return "/s/[redacted]"
	}
	return p
}
