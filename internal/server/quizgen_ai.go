package server

import (
	"net/http"
	"slices"

	"github.com/rom/plenum/internal/ai"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/quizgen"
	"github.com/rom/plenum/internal/textutil"
)

// The quiz generator's AI source: questions drafted by the configured
// provider about a topic or a pasted text. It goes through the same gate
// as every AI feature (AI enabled, the presentation's ai_opt_out, the
// per-user rate limit), is audited as ai.quiz (sizes only), and the
// drafts pass ai.ParseQuiz's strict sanitiser. There is no deterministic
// fallback: on any failure the preview is empty and "ai" says why.

// defaultAIQuizCount is the number of questions asked for when the
// request does not say.
const defaultAIQuizCount = 10

func (s *Server) quizgenAI(w http.ResponseWriter, r *http.Request, p *model.Presentation, in *quizgenRequest) {
	if p != nil {
		in.Language = p.Settings.Language
		if in.Language == "" {
			in.Language = "en"
		}
	}
	topic := textutil.Line(in.Topic, 0)
	switch {
	case !validLang(in.Language):
		s.fail(w, r, &model.ValidationError{Field: "language", Message: "unknown language"})
		return
	case textutil.RuneLen(topic) > ai.MaxQuizTopicRunes:
		s.fail(w, r, &model.ValidationError{Field: "topic", Message: "the topic is too long"})
		return
	case len(in.Text) > quizgen.MaxTextBytes:
		s.fail(w, r, &model.ValidationError{Field: "text", Message: "the text is too long"})
		return
	case topic == "" && textutil.Block(in.Text, 0) == "":
		s.fail(w, r, &model.ValidationError{Field: "topic", Message: "a topic or a text is required"})
		return
	case in.Count < 0 || in.Count > quizgen.MaxQuestions:
		s.fail(w, r, &model.ValidationError{Field: "count", Message: "must be between 1 and 50"})
		return
	case in.Difficulty < 0 || in.Difficulty > model.MaxDifficulty:
		s.fail(w, r, &model.ValidationError{Field: "difficulty", Message: "must be between 0 and 5"})
		return
	}
	for _, k := range in.Kinds {
		if !slices.Contains(ai.QuizKinds, k) {
			s.fail(w, r, &model.ValidationError{Field: "kinds", Message: "the AI drafts choice, true_false, type_answer and order questions"})
			return
		}
	}
	if in.Count == 0 {
		in.Count = defaultAIQuizCount
	}
	var res ai.QuizResult
	var m ai.Meta
	err := s.aiGate(r, p)
	if err == nil {
		res, m, err = s.d().ai.Quiz(r.Context(), ai.QuizInput{Topic: topic, Text: in.Text, Count: in.Count, Language: in.Language, Kinds: in.Kinds, Difficulty: in.Difficulty})
	}
	targetType, targetID := "quizgen", ""
	if p != nil {
		targetType, targetID = "presentation", p.ID
	}
	meta := s.aiDone(r, "quiz", targetType, targetID, m, len(res.Slides), err)
	out := []quizgenQuestion{}
	if err == nil {
		for _, sl := range res.Slides {
			out = append(out, quizgenQuestion{Key: "ai:" + sl.ID, Slide: sl, Origin: quizgen.Origin{Kind: quizgen.OriginAI}})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"questions": out, "available": len(out), "issues": []quizgen.Issue{}, "dropped": res.Dropped, "ai": meta})
}
