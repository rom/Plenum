package server

// The quiz generator: a wizard that builds a quiz from the content
// catalogue and the built-in question bank, or from questions written as
// plain text or CSV. The questions endpoints only return a preview (no
// changes); the build endpoints validate the (possibly edited) questions
// again, add the common slides and either create a presentation or
// return the slides for the editor to insert. The picking and parsing
// live in internal/quizgen.

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"sync"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/questionbank"
	"github.com/rom/plenum/internal/quizgen"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Limits of the quiz generator's requests.
const (
	maxQuizgenRequest = quizgen.MaxTextBytes + 32<<10
	// maxQuizSets bounds the quiz sets read for one request (each is a
	// version read; their questions join the pool).
	maxQuizSets = 20
)

// Question sources of the generator.
const (
	sourceBank = "bank"
	sourceText = "text"
	sourceCSV  = "csv"
	sourceAI   = "ai"
)

var (
	quizBankOnce sync.Once
	quizBank     *questionbank.Bank
)

// bankQuestions is the embedded question bank, loaded once.
func bankQuestions() *questionbank.Bank {
	quizBankOnce.Do(func() {
		if b, err := questionbank.Load(); err == nil {
			quizBank = b
		} else {
			// The bank is embedded and tested; only a broken build gets here.
			quizBank = &questionbank.Bank{}
		}
	})
	return quizBank
}

// quizgenQuestion is one question of a preview or a build request.
type quizgenQuestion struct {
	Key    string         `json:"key"`
	Slide  model.Slide    `json:"slide"`
	Origin quizgen.Origin `json:"origin"`
}

type quizgenRequest struct {
	Source string `json:"source"`
	quizgen.Spec
	// Text is the pasted text of the text and csv sources, or the text
	// the ai source bases its questions on.
	Text string `json:"text"`
	// Topic and Difficulty (0 mixed, 1-5) are for the ai source.
	Topic      string `json:"topic"`
	Difficulty int    `json:"difficulty"`
}

// quizCandidates lists the questions the caller may use in language
// lang with all of tags: the catalogue's quiz questions and the questions
// of its quiz sets (at most maxDrawPool items and maxQuizSets sets), then
// the built-in bank. Catalogue questions come first, so a bank question
// that is also installed in the catalogue keeps its provenance.
func (s *Server) quizCandidates(ctx context.Context, c *catalogueCtx, lang string, tags []string) ([]quizgen.Candidate, error) {
	approvedOnly := s.approvedOnly(ctx)
	var out []quizgen.Candidate
	q := c.viewerQuery()
	q.Kind, q.SlideType, q.Language, q.Tags, q.Limit, q.Sort = model.KindQuestion, string(model.Quiz), lang, tags, store.MaxCataloguePage, "used"
	if approvedOnly {
		q.Status = model.StatusApproved
	}
	for n := 0; n < maxDrawPool; {
		page, _, err := s.store.SearchCatalogue(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, it := range page {
			n++
			v := c.usableVersion(it, approvedOnly)
			if v == 0 || !auth.CanUseCatalogue(c.actor, c.ref(it), approvedOnly) {
				continue
			}
			out = append(out, quizgen.Candidate{Key: it.ID, Group: it.TranslationGroup, Title: it.Title, Kind: it.QuizKind, Topic: it.Topic,
				Difficulty: it.Difficulty, Tags: it.Tags,
				Origin: quizgen.Origin{Kind: quizgen.OriginCatalogue, Item: it.ID, Version: v, Topic: it.Topic, Difficulty: it.Difficulty}})
		}
		if len(page) < q.Limit {
			break
		}
		q.Offset += q.Limit
	}
	q.Kind, q.SlideType, q.Offset, q.Limit = model.KindQuiz, "", 0, maxQuizSets
	sets, _, err := s.store.SearchCatalogue(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, it := range sets {
		v := c.usableVersion(it, approvedOnly)
		if v == 0 || !auth.CanUseCatalogue(c.actor, c.ref(it), approvedOnly) {
			continue
		}
		ver, err := s.store.GetCatalogueVersion(ctx, it.ID, v)
		if err != nil {
			return nil, err
		}
		for i := range ver.Doc.Slides {
			sl := ver.Doc.Slides[i]
			if sl.Type != model.Quiz {
				continue
			}
			out = append(out, quizgen.Candidate{Key: it.ID + "#" + strconv.Itoa(i), Title: sl.Title, Kind: quizgen.KindName(&sl), Topic: it.Topic,
				Difficulty: it.Difficulty, Tags: it.Tags, Slide: &sl,
				Origin: quizgen.Origin{Kind: quizgen.OriginCatalogue, Item: it.ID, Version: v, Index: i, Topic: it.Topic, Difficulty: it.Difficulty}})
		}
	}
	for _, bq := range bankQuestions().Questions {
		sl, ok := bq.Slides[lang]
		if !ok || sl.Type != model.Quiz {
			continue
		}
		bt, _ := model.NormalizeTags(bq.Tags)
		out = append(out, quizgen.Candidate{Key: "bank:" + bq.ID, Group: starterGroupPrefix + bq.ID, Title: sl.Title, Kind: quizgen.KindName(&sl),
			Topic: bq.Topic[lang], Difficulty: bq.Difficulty, Tags: bt, Slide: &sl,
			Origin: quizgen.Origin{Kind: quizgen.OriginBank, Bank: bq.ID, Topic: bq.Topic[lang], Difficulty: bq.Difficulty}})
	}
	return out, nil
}

// handleQuizgenTopics lists the topics of the quiz questions the caller
// can use in a language, with the number of questions in each.
func (s *Server) handleQuizgenTopics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	lang := r.URL.Query().Get("language")
	if !validLang(lang) {
		s.fail(w, r, &model.ValidationError{Field: "language", Message: "unknown language"})
		return
	}
	c, err := s.catalogueCtx(ctx, principalFrom(ctx).user)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cands, err := s.quizCandidates(ctx, c, lang, nil)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"topics": quizgen.Topics(cands), "total": len(quizgen.Unique(cands)), "max_questions": quizgen.MaxQuestions})
}

// handleQuizgenQuestions previews questions for a new quiz (the
// dashboard) and handlePresQuizgenQuestions for a quiz added to a
// presentation the caller may edit. Nothing is stored.
func (s *Server) handleQuizgenQuestions(w http.ResponseWriter, r *http.Request) {
	s.quizgenQuestions(w, r, nil)
}

func (s *Server) handlePresQuizgenQuestions(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	s.quizgenQuestions(w, r, p)
}

func (s *Server) quizgenQuestions(w http.ResponseWriter, r *http.Request, p *model.Presentation) {
	var in quizgenRequest
	if err := decode(w, r, maxQuizgenRequest, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	switch in.Source {
	case sourceBank:
		s.quizgenBank(w, r, &in.Spec)
	case sourceText, sourceCSV:
		s.quizgenText(w, r, &in)
	case sourceAI:
		s.quizgenAI(w, r, p, &in)
	default:
		s.fail(w, r, &model.ValidationError{Field: "source", Message: "must be bank, text, csv or ai"})
	}
}

// quizgenBank picks questions from the catalogue and the bank.
func (s *Server) quizgenBank(w http.ResponseWriter, r *http.Request, sp *quizgen.Spec) {
	if err := sp.Normalize(); err != nil {
		s.fail(w, r, err)
		return
	}
	ctx := r.Context()
	c, err := s.catalogueCtx(ctx, principalFrom(ctx).user)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cands, err := s.quizCandidates(ctx, c, sp.Language, sp.Tags)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	picked, available := quizgen.Pick(cands, *sp, rand.IntN)
	out := []quizgenQuestion{}
	for _, x := range picked {
		sl := x.Slide
		if sl == nil {
			ver, err := s.store.GetCatalogueVersion(ctx, x.Origin.Item, x.Origin.Version)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if len(ver.Doc.Slides) == 0 || ver.Doc.Slides[0].Type != model.Quiz {
				continue
			}
			sl = &ver.Doc.Slides[0]
		}
		q := *sl
		q.Branching, q.Hidden, q.Source = nil, false, nil
		out = append(out, quizgenQuestion{Key: x.Key, Slide: q, Origin: x.Origin})
	}
	writeJSON(w, http.StatusOK, map[string]any{"questions": out, "available": available, "issues": []quizgen.Issue{}})
}

// quizgenText parses questions written as plain text or CSV.
func (s *Server) quizgenText(w http.ResponseWriter, r *http.Request, in *quizgenRequest) {
	if !validLang(in.Language) {
		s.fail(w, r, &model.ValidationError{Field: "language", Message: "unknown language"})
		return
	}
	if len(in.Text) > quizgen.MaxTextBytes {
		s.fail(w, r, &model.ValidationError{Field: "text", Message: "the text is too long"})
		return
	}
	out := []quizgenQuestion{}
	issues := []quizgen.Issue{}
	if in.Source == sourceText {
		qs, is := quizgen.ParseText(in.Text, in.Language)
		for _, q := range qs {
			out = append(out, quizgenQuestion{Key: "text:" + strconv.Itoa(q.Line), Slide: q.Slide, Origin: quizgen.Origin{Kind: quizgen.OriginText, Line: q.Line}})
		}
		issues = append(issues, is...)
	} else {
		res, err := convert.ImportQuestions(convert.FormatCSV, []byte(in.Text), "", in.Language)
		if errors.Is(err, convert.ErrInvalid) {
			issues = append(issues, quizgen.Issue{Message: textutil.Line(err.Error(), 300)})
		} else if err != nil && res == nil {
			s.fail(w, r, err)
			return
		}
		if res != nil {
			for _, e := range res.Errors {
				issues = append(issues, quizgen.Issue{Line: e.Row, Message: e.Message})
			}
			if res.Presentation != nil {
				for i, sl := range res.Presentation.Slides {
					if sl.Type != model.Quiz {
						issues = append(issues, quizgen.Issue{Code: quizgen.IssueNotQuiz, Message: textutil.Line(sl.Title, 120)})
						continue
					}
					if len(out) >= quizgen.MaxQuestions {
						issues = append(issues, quizgen.Issue{Code: quizgen.IssueTooMany, N: quizgen.MaxQuestions})
						break
					}
					out = append(out, quizgenQuestion{Key: "csv:" + strconv.Itoa(i), Slide: sl, Origin: quizgen.Origin{Kind: quizgen.OriginText}})
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"questions": out, "available": len(out), "issues": issues})
}

// quizgenBuild is a request to turn previewed (and possibly edited)
// questions into slides.
type quizgenBuild struct {
	Title     string            `json:"title"`
	Language  string            `json:"language"`
	Questions []quizgenQuestion `json:"questions"`
	Options   quizgen.Options   `json:"options"`
}

// quizSlides validates the questions of a build request again and
// prepares them: quiz slides only, the common options applied, and the
// catalogue provenance kept only for questions the caller may use. It
// returns the slides and the catalogue uses (without presentation id)
// and counts the questions by origin.
func (s *Server) quizSlides(ctx context.Context, in *quizgenBuild, lang string) ([]model.Slide, []store.CatalogueUse, map[string]int, error) {
	if len(in.Questions) == 0 || len(in.Questions) > quizgen.MaxQuestions {
		return nil, nil, nil, &model.ValidationError{Field: "questions", Message: "choose 1 to 50 questions"}
	}
	if err := in.Options.Normalize(); err != nil {
		return nil, nil, nil, err
	}
	var c *catalogueCtx
	approvedOnly := s.approvedOnly(ctx)
	slides := make([]model.Slide, 0, len(in.Questions))
	var uses []store.CatalogueUse
	origins := map[string]int{}
	for i, q := range in.Questions {
		if q.Slide.Type != model.Quiz {
			return nil, nil, nil, &model.ValidationError{Field: "questions[" + strconv.Itoa(i) + "]", Message: "only quiz questions can be added"}
		}
		sl := quizgen.Question(q.Slide, in.Options)
		if err := model.NormalizeSlideIn(&sl, i, lang); err != nil {
			return nil, nil, nil, err
		}
		kind := q.Origin.Kind
		if !slices.Contains([]string{quizgen.OriginCatalogue, quizgen.OriginBank, quizgen.OriginText, quizgen.OriginAI}, kind) {
			kind = quizgen.OriginText
		}
		if kind == quizgen.OriginCatalogue {
			kind = quizgen.OriginText
			if model.ValidID(q.Origin.Item) {
				if c == nil {
					var err error
					if c, err = s.catalogueCtx(ctx, principalFrom(ctx).user); err != nil {
						return nil, nil, nil, err
					}
				}
				it, err := s.store.GetCatalogueItem(ctx, q.Origin.Item)
				if err != nil && !errors.Is(err, store.ErrNotFound) {
					return nil, nil, nil, err
				}
				v := 0
				if err == nil && auth.CanUseCatalogue(c.actor, c.ref(it), approvedOnly) {
					v = c.usableVersion(it, approvedOnly)
				}
				if v > 0 && q.Origin.Version >= 1 && q.Origin.Version <= v && q.Origin.Index >= 0 && q.Origin.Index < model.MaxQuizSetSlides {
					kind = quizgen.OriginCatalogue
					sl.Source = &model.SlideSource{Item: it.ID, Version: q.Origin.Version, Index: q.Origin.Index}
					uses = append(uses, store.CatalogueUse{SlideID: sl.ID, ItemID: it.ID, Version: q.Origin.Version})
				}
			}
		}
		origins[kind]++
		slides = append(slides, sl)
	}
	return slides, uses, origins, nil
}

// handleQuizgenCreate creates a presentation from a generated quiz.
func (s *Server) handleQuizgenCreate(w http.ResponseWriter, r *http.Request) {
	var in quizgenBuild
	if err := decode(w, r, MaxDocumentBytes, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !validLang(in.Language) {
		s.fail(w, r, &model.ValidationError{Field: "language", Message: "unknown language"})
		return
	}
	ctx := r.Context()
	qs, uses, origins, err := s.quizSlides(ctx, &in, in.Language)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	title := textutil.Line(in.Title, model.MaxPresTitle)
	if title == "" {
		title = quizgen.DefaultTitle(in.Language)
	}
	p := &model.Presentation{Title: title, Slides: quizgen.Assemble(title, qs, in.Options, in.Language)}
	p.Settings.Language = in.Language
	p.Settings.Teams = quizgen.TeamSettings(in.Options.Teams, in.Language)
	if !s.insertPresentation(w, r, p, "presentation.create", func(np *model.Presentation) error {
		for i := range uses {
			uses[i].PresentationID = np.ID
		}
		return s.store.RecordCatalogueUse(ctx, uses)
	}) {
		return
	}
	s.audit(ctx, r, "", "quizgen.create", "presentation", p.ID, "success", map[string]any{"questions": len(qs), "origins": origins})
	writeJSON(w, http.StatusCreated, p)
}

// handlePresQuizgen returns the slides of a generated quiz for the
// editor to insert after the current slide (it saves as usual, so the
// insertion is one undo step), and the team settings to turn on.
func (s *Server) handlePresQuizgen(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	var in quizgenBuild
	if err := decode(w, r, MaxDocumentBytes, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	lang := p.Settings.Language
	if lang == "" {
		lang = "en"
	}
	ctx := r.Context()
	qs, uses, origins, err := s.quizSlides(ctx, &in, lang)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	title := textutil.Line(in.Title, model.MaxPresTitle)
	if title == "" {
		title = p.Title
	}
	slides := quizgen.Assemble(title, qs, in.Options, lang)
	if len(p.Slides)+len(slides) > model.MaxSlides {
		s.fail(w, r, &model.ValidationError{Field: "questions", Message: fmt.Sprintf("a presentation has at most %d slides", model.MaxSlides)})
		return
	}
	for i := range slides {
		if err := model.NormalizeSlideIn(&slides[i], i, lang); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	for i := range uses {
		uses[i].PresentationID = p.ID
	}
	if err := s.store.RecordCatalogueUse(ctx, uses); err != nil {
		s.fail(w, r, err)
		return
	}
	var teams *model.TeamSettings
	if !p.Settings.TeamsOn() {
		teams = quizgen.TeamSettings(in.Options.Teams, lang)
	}
	s.audit(ctx, r, "", "quizgen.insert", "presentation", p.ID, "success", map[string]any{"questions": len(qs), "slides": len(slides), "origins": origins})
	writeJSON(w, http.StatusOK, map[string]any{"slides": slides, "teams": teams})
}
