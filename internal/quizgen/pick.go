package quizgen

import (
	"slices"
	"sort"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// Spec chooses questions from the catalogue and the question bank.
type Spec struct {
	// Topics limits the questions to these topics (any of them; none:
	// every topic). Topics are compared without case and accents.
	Topics []string `json:"topics"`
	// Tags: every one of them must be on a question.
	Tags     []string `json:"tags"`
	Language string   `json:"language"`
	// MinDifficulty and MaxDifficulty (1–5) bound the difficulty; with
	// the full range (or none) unrated questions are included too.
	MinDifficulty int `json:"min_difficulty"`
	MaxDifficulty int `json:"max_difficulty"`
	Count         int `json:"count"`
	// Kinds are quiz kinds ("choice" for the classic quiz; none: all).
	Kinds []string `json:"kinds"`
	// Shuffle mixes the questions of all topics; otherwise they are
	// grouped by topic, in the order of Topics.
	Shuffle bool `json:"shuffle"`
	// Exclude lists keys or titles of questions not to pick (the ones
	// already in the preview, when one question is swapped).
	Exclude []string `json:"exclude"`
}

// Normalize checks and cleans the spec.
func (sp *Spec) Normalize() error {
	if !slices.Contains(model.Langs, sp.Language) {
		return verr("language", "unknown language")
	}
	if sp.Count < 1 || sp.Count > MaxQuestions {
		return verr("count", "choose 1 to %d questions", MaxQuestions)
	}
	if len(sp.Topics) > MaxTopics {
		return verr("topics", "choose at most %d topics", MaxTopics)
	}
	var topics []string
	seen := map[string]bool{}
	for _, t := range sp.Topics {
		t = textutil.Line(t, model.MaxCatalogueTopic)
		if k := TopicKey(t); k != "" && !seen[k] {
			seen[k] = true
			topics = append(topics, t)
		}
	}
	sp.Topics = topics
	tags, err := model.NormalizeTags(sp.Tags)
	if err != nil {
		return err
	}
	if len(tags) > model.MaxDrawTags {
		return verr("tags", "choose at most %d tags", model.MaxDrawTags)
	}
	sp.Tags = tags
	if sp.MinDifficulty == 0 {
		sp.MinDifficulty = 1
	}
	if sp.MaxDifficulty == 0 {
		sp.MaxDifficulty = model.MaxDifficulty
	}
	if sp.MinDifficulty < 1 || sp.MaxDifficulty > model.MaxDifficulty || sp.MinDifficulty > sp.MaxDifficulty {
		return verr("difficulty", "choose a range from 1 to %d", model.MaxDifficulty)
	}
	var kinds []string
	for _, k := range sp.Kinds {
		if k == "" {
			k = "choice"
		}
		if !slices.Contains(model.QuizKinds, k) {
			return verr("kinds", "unknown quiz kind %q", textutil.Line(k, 40))
		}
		if !slices.Contains(kinds, k) {
			kinds = append(kinds, k)
		}
	}
	sp.Kinds = kinds
	if len(sp.Exclude) > MaxExclude {
		return verr("exclude", "too many questions to exclude")
	}
	for i := range sp.Exclude {
		sp.Exclude[i] = textutil.Line(sp.Exclude[i], model.MaxTitleRunes)
	}
	return nil
}

// TopicKey is the comparison key of a topic.
func TopicKey(t string) string {
	return strings.Join(strings.Fields(textutil.Fold(t)), " ")
}

// KindName is the quiz kind of s as listed in model.QuizKinds.
func KindName(s *model.Slide) string {
	if s.QuizKind == "" {
		return "choice"
	}
	return s.QuizKind
}

// Candidate is a question that may be picked. Slide is nil for catalogue
// items whose content has not been read yet (the server reads only the
// picked ones).
type Candidate struct {
	// Key identifies the question ("item id" or "bank:<id>"); Group is
	// its translation group (questions of the bank installed in the
	// catalogue share it with the bank's own copy).
	Key        string
	Group      string
	Title      string
	Kind       string
	Topic      string
	Difficulty int
	Tags       []string
	Slide      *model.Slide
	Origin     Origin
}

// Matches reports whether c meets the topic, tag, difficulty and kind
// conditions of sp (sp normalised).
func (sp *Spec) Matches(c *Candidate) bool {
	if len(sp.Topics) > 0 && sp.topicIndex(c.Topic) < 0 {
		return false
	}
	for _, t := range sp.Tags {
		if !slices.Contains(c.Tags, t) {
			return false
		}
	}
	if sp.MinDifficulty > 1 || sp.MaxDifficulty < model.MaxDifficulty {
		if c.Difficulty < sp.MinDifficulty || c.Difficulty > sp.MaxDifficulty {
			return false
		}
	}
	return len(sp.Kinds) == 0 || slices.Contains(sp.Kinds, c.Kind)
}

func (sp *Spec) topicIndex(topic string) int {
	k := TopicKey(topic)
	for i, t := range sp.Topics {
		if TopicKey(t) == k {
			return i
		}
	}
	return -1
}

// Unique drops candidates that repeat an earlier one: the same key, the
// same translation group or the same title. Earlier candidates win, so
// the server lists catalogue items (with their provenance) before the
// bank.
func Unique(cands []Candidate) []Candidate {
	seen := map[string]bool{}
	var out []Candidate
	for _, c := range cands {
		keys := []string{"k:" + c.Key, "t:" + textutil.AnswerKey(c.Title)}
		if c.Group != "" {
			keys = append(keys, "g:"+c.Group)
		}
		dup := false
		for _, k := range keys {
			dup = dup || seen[k]
		}
		if dup {
			continue
		}
		for _, k := range keys {
			seen[k] = true
		}
		out = append(out, c)
	}
	return out
}

// Pick chooses sp.Count questions from cands: only matching ones, none
// excluded, no duplicates, and balanced across topics (one question of
// every topic in turn, at random within a topic). intn returns a uniform
// integer in [0, n). It also returns how many questions matched.
func Pick(cands []Candidate, sp Spec, intn func(int) int) ([]Candidate, int) {
	excluded := map[string]bool{}
	for _, x := range sp.Exclude {
		excluded[x] = true
		excluded["t:"+textutil.AnswerKey(x)] = true
	}
	var pool []Candidate
	for _, c := range Unique(cands) {
		if !sp.Matches(&c) || excluded[c.Key] || excluded["t:"+textutil.AnswerKey(c.Title)] {
			continue
		}
		pool = append(pool, c)
	}
	// Group by topic: the chosen topics in their order, otherwise every
	// topic in alphabetical order.
	groups := map[string][]Candidate{}
	var order []string
	for _, c := range pool {
		k := TopicKey(c.Topic)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], c)
	}
	if len(sp.Topics) > 0 {
		sort.SliceStable(order, func(i, j int) bool { return topicRank(sp, order[i]) < topicRank(sp, order[j]) })
	} else {
		sort.Strings(order)
	}
	for _, k := range order {
		shuffle(groups[k], intn)
	}
	picked := map[string][]Candidate{}
	n := 0
	for round := 0; n < sp.Count; round++ {
		took := false
		for _, k := range order {
			if n < sp.Count && round < len(groups[k]) {
				picked[k] = append(picked[k], groups[k][round])
				n++
				took = true
			}
		}
		if !took {
			break
		}
	}
	var out []Candidate
	for _, k := range order {
		out = append(out, picked[k]...)
	}
	if sp.Shuffle {
		shuffle(out, intn)
	}
	return out, len(pool)
}

func topicRank(sp Spec, key string) int {
	for i, t := range sp.Topics {
		if TopicKey(t) == key {
			return i
		}
	}
	return len(sp.Topics)
}

func shuffle(c []Candidate, intn func(int) int) {
	for i := len(c) - 1; i > 0; i-- {
		j := intn(i + 1)
		c[i], c[j] = c[j], c[i]
	}
}

// Topic is a topic with the number of questions in it.
type Topic struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Topics counts the distinct questions of every topic of cands, by name.
func Topics(cands []Candidate) []Topic {
	idx := map[string]int{}
	out := []Topic{}
	for _, c := range Unique(cands) {
		k := TopicKey(c.Topic)
		if k == "" {
			continue
		}
		if i, ok := idx[k]; ok {
			out[i].Count++
			continue
		}
		idx[k] = len(out)
		out = append(out, Topic{Name: c.Topic, Count: 1})
	}
	sort.Slice(out, func(i, j int) bool { return TopicKey(out[i].Name) < TopicKey(out[j].Name) })
	return out
}
