package slides

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Generators are deterministic heuristics: the same input always produces
// the same deck (tested). A pluggable LLM backend is on the roadmap; these
// remain the offline, privacy-preserving default.

// OutlineSlide is one parsed slide from an outline or PowerPoint file.
type OutlineSlide struct {
	Title   string
	Bullets []string
	Notes   string
}

// GenerateMode selects what kind of questions to create.
type GenerateMode string

// Modes for FromOutline.
const (
	ModeMixed GenerateMode = "mixed" // polls, rankings, open questions, scales
	ModeQuiz  GenerateMode = "quiz"  // quiz questions from definitions
	ModePoll  GenerateMode = "poll"  // only polls and word clouds
)

var (
	bulletRe  = regexp.MustCompile(`^\s*(?:[-*•+]|\d+[.)])\s+(.*)$`)
	headingRe = regexp.MustCompile(`^\s*#{1,6}\s+(.*)$`)
	defRe     = regexp.MustCompile(`^(.{2,60}?)\s*(?::|—|–| - | = )\s*(.{3,200})$`)
)

// ParseOutline splits Markdown or plain text into slides. Slides are
// separated by headings, '---' lines or blank-line-separated blocks whose
// first line is not a bullet.
func ParseOutline(text string) []OutlineSlide {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var out []OutlineSlide
	var cur *OutlineSlide
	flush := func() {
		if cur != nil && (cur.Title != "" || len(cur.Bullets) > 0) {
			if cur.Title == "" {
				cur.Title = cur.Bullets[0]
				cur.Bullets = cur.Bullets[1:]
			}
			out = append(out, *cur)
		}
		cur = nil
	}
	blank := false
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case t == "---" || t == "***" || t == "___":
			flush()
		case t == "":
			blank = true
			continue
		case headingRe.MatchString(t):
			flush()
			cur = &OutlineSlide{Title: CleanText(headingRe.FindStringSubmatch(t)[1], 200)}
		case bulletRe.MatchString(line):
			if cur == nil {
				cur = &OutlineSlide{}
			}
			if b := CleanText(bulletRe.FindStringSubmatch(line)[1], 200); b != "" {
				cur.Bullets = append(cur.Bullets, b)
			}
		default:
			if cur == nil || (blank && len(cur.Bullets) > 0) {
				flush()
				cur = &OutlineSlide{Title: CleanText(t, 200)}
			} else if cur.Title == "" {
				cur.Title = CleanText(t, 200)
			} else {
				cur.Bullets = append(cur.Bullets, CleanText(t, 200))
			}
		}
		blank = false
		if len(out) >= MaxDeckSlides {
			break
		}
	}
	flush()
	return out
}

// PPTX limits (zip-bomb protection).
const (
	maxPPTXFiles      = 2000
	maxPPTXSlideBytes = 4 << 20
	maxPPTXTotalBytes = 64 << 20
)

var slideNameRe = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)
var notesNameRe = regexp.MustCompile(`^ppt/notesSlides/notesSlide(\d+)\.xml$`)

// ParsePPTX extracts titles, bullet text and speaker notes from a .pptx file.
func ParsePPTX(data []byte) ([]OutlineSlide, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("not a PowerPoint file: %w", err)
	}
	if len(zr.File) > maxPPTXFiles {
		return nil, errors.New("pptx contains too many parts")
	}
	type item struct {
		n     int
		paras []string
	}
	var slidesX []item
	notes := map[int]string{}
	var total uint64
	for _, f := range zr.File {
		var n int
		isSlide := slideNameRe.MatchString(f.Name)
		isNotes := notesNameRe.MatchString(f.Name)
		if !isSlide && !isNotes {
			continue
		}
		if isSlide {
			n, _ = strconv.Atoi(slideNameRe.FindStringSubmatch(f.Name)[1])
		} else {
			n, _ = strconv.Atoi(notesNameRe.FindStringSubmatch(f.Name)[1])
		}
		if f.UncompressedSize64 > maxPPTXSlideBytes {
			return nil, errors.New("pptx slide part too large")
		}
		total += f.UncompressedSize64
		if total > maxPPTXTotalBytes {
			return nil, errors.New("pptx too large when decompressed")
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		paras, err := drawingParagraphs(io.LimitReader(rc, maxPPTXSlideBytes))
		_ = rc.Close()
		if err != nil {
			return nil, fmt.Errorf("pptx %s: %w", f.Name, err)
		}
		if isSlide {
			slidesX = append(slidesX, item{n, paras})
		} else {
			// Notes slides include the slide number placeholder; drop pure digits.
			var keep []string
			for _, p := range paras {
				if _, err := strconv.Atoi(p); err != nil {
					keep = append(keep, p)
				}
			}
			notes[n] = strings.Join(keep, "\n")
		}
	}
	sort.Slice(slidesX, func(i, j int) bool { return slidesX[i].n < slidesX[j].n })
	var out []OutlineSlide
	for _, s := range slidesX {
		if len(s.paras) == 0 {
			continue
		}
		os := OutlineSlide{Title: CleanText(s.paras[0], 200), Notes: CleanText(notes[s.n], 5000)}
		for _, p := range s.paras[1:] {
			if c := CleanText(p, 200); c != "" && len(os.Bullets) < 20 {
				os.Bullets = append(os.Bullets, c)
			}
		}
		out = append(out, os)
		if len(out) >= MaxDeckSlides {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no text found in presentation")
	}
	return out, nil
}

// drawingParagraphs returns the text of each <a:p> paragraph in DrawingML.
func drawingParagraphs(r io.Reader) ([]string, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = true
	var paras []string
	var cur strings.Builder
	inT, depth := false, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > 256 {
				return nil, errors.New("xml nesting too deep")
			}
			if t.Name.Local == "t" {
				inT = true
			}
		case xml.EndElement:
			depth--
			if t.Name.Local == "t" {
				inT = false
			}
			if t.Name.Local == "p" && strings.HasSuffix(t.Name.Space, "drawingml/2006/main") {
				if s := strings.TrimSpace(cur.String()); s != "" {
					paras = append(paras, s)
				}
				cur.Reset()
			}
		case xml.CharData:
			if inT && cur.Len() < 4000 {
				cur.Write(t)
			}
		}
	}
	return paras, nil
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func opts(labels []string) []Option {
	o := make([]Option, 0, len(labels))
	for _, l := range labels {
		o = append(o, Option{Label: truncRunes(l, 200)})
	}
	return o
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// FromOutline turns slides into an interactive deck ("slides → questions").
func FromOutline(title string, src []OutlineSlide, mode GenerateMode) (*Deck, error) {
	if len(src) == 0 {
		return nil, errors.New("nothing to convert: no slides found")
	}
	d := &Deck{Title: CleanText(title, 200), Theme: "aurora"}
	if d.Title == "" {
		d.Title = src[0].Title
	}
	add := func(typ string, c Config) {
		norm, err := Normalize(typ, mustJSON(c))
		if err == nil && len(d.Slides) < MaxDeckSlides {
			d.Slides = append(d.Slides, DeckSlide{Type: typ, Config: norm})
		}
	}
	// Collect definitions across the deck for quiz distractors.
	type def struct{ term, meaning string }
	var defs []def
	for _, s := range src {
		for _, b := range s.Bullets {
			if m := defRe.FindStringSubmatch(b); m != nil && len([]rune(m[1])) <= 40 {
				defs = append(defs, def{strings.TrimSpace(m[1]), strings.TrimSpace(m[2])})
			}
		}
	}
	var headings []string
	for i, s := range src {
		headings = append(headings, s.Title)
		add(TypeContent, Config{Title: s.Title, Bullets: firstN(s.Bullets, 8), Notes: s.Notes})
		question := strings.HasSuffix(s.Title, "?")
		switch {
		case mode == ModeQuiz:
			for _, b := range s.Bullets {
				m := defRe.FindStringSubmatch(b)
				if m == nil {
					continue
				}
				term, meaning := strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
				options := []Option{{Label: truncRunes(meaning, 200), Correct: true}}
				// Deterministic distractors: the next definitions in deck order.
				for k := 1; k < len(defs) && len(options) < 4; k++ {
					var idx int
					for j := range defs {
						if defs[j].term == term {
							idx = j
						}
					}
					cand := defs[(idx+k)%len(defs)]
					if cand.meaning != meaning {
						options = append(options, Option{Label: truncRunes(cand.meaning, 200)})
					}
				}
				if len(options) < 2 {
					continue
				}
				// Rotate so the correct answer is not always first.
				rot := len(term) % len(options)
				options = append(options[rot:], options[:rot]...)
				add(TypeQuiz, Config{Title: truncRunes("What is "+term+"?", 300), Options: options, TimeLimit: 30, SpeedBonus: true})
			}
		case question && len(s.Bullets) >= 2:
			add(TypeMultipleChoice, Config{Title: s.Title, Options: opts(firstN(s.Bullets, 10)), Chart: "bars"})
		case question:
			add(TypeOpenEnded, Config{Title: s.Title})
		case mode == ModePoll && len(s.Bullets) >= 2:
			add(TypeMultipleChoice, Config{Title: truncRunes("Which matters most to you: "+s.Title+"?", 300), Options: opts(firstN(s.Bullets, 10)), Chart: "bars"})
		case mode == ModePoll:
			add(TypeWordCloud, Config{Title: truncRunes("One word that comes to mind about "+s.Title, 300)})
		case len(s.Bullets) >= 3 && i%2 == 0:
			add(TypeRanking, Config{Title: truncRunes("Rank by priority: "+s.Title, 300), Items: opts(firstN(s.Bullets, 10))})
		case len(s.Bullets) >= 2:
			add(TypeMultipleChoice, Config{Title: truncRunes("Which is most relevant for you? — "+s.Title, 300), Options: opts(firstN(s.Bullets, 10)), Chart: "bars"})
		default:
			add(TypeWordCloud, Config{Title: truncRunes("What comes to mind about "+s.Title+"?", 300)})
		}
	}
	if mode == ModeQuiz {
		add(TypeLeaderboard, Config{Title: "Leaderboard"})
		d.Settings = mustJSON(Settings{CollectNicknames: true})
	} else {
		var st []Option
		for _, h := range firstN(headings, 8) {
			st = append(st, Option{Label: truncRunes(h, 200)})
		}
		add(TypeScales, Config{Title: "How confident do you feel about each topic?", Statements: st, Min: 1, Max: 5, MinLabel: "Not at all", MaxLabel: "Very"})
	}
	add(TypeQA, Config{Title: "Questions?", AllowUpvotes: true})
	add(TypeWordCloud, Config{Title: "Describe this session in one word", MaxEntries: 1})
	return d, nil
}

func firstN(xs []string, n int) []string {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}

// Utterance is one turn in a conversation.
type Utterance struct {
	Speaker string
	Text    string
}

var speakerRe = regexp.MustCompile(`^\s*(?:\[[^\]]{1,20}\]\s*)?([\p{L}][\p{L}\p{N} ._'-]{0,40}?)\s*:\s+(.+)$`)
var timestampRe = regexp.MustCompile(`^\s*\[?\d{1,2}:\d{2}(?::\d{2})?\]?\s*`)

// ParseConversation reads a transcript ("Speaker: text" lines, chat logs,
// or plain paragraphs).
func ParseConversation(text string) []Utterance {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var out []Utterance
	for _, line := range strings.Split(text, "\n") {
		line = timestampRe.ReplaceAllString(line, "")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if m := speakerRe.FindStringSubmatch(line); m != nil {
			out = append(out, Utterance{Speaker: CleanText(m[1], 40), Text: CleanText(m[2], 2000)})
		} else if len(out) > 0 && out[len(out)-1].Speaker == "" {
			out[len(out)-1].Text = CleanText(out[len(out)-1].Text+" "+line, 2000)
		} else {
			out = append(out, Utterance{Text: CleanText(line, 2000)})
		}
		if len(out) >= 20000 {
			break
		}
	}
	return out
}

// Stopwords for keyword extraction in all supported UI languages.
var stopwords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a about above after again against all am an and any are as at be because been before being
	below between both but by can could did do does doing down during each few for from further had has have having he her
	here hers herself him himself his how i if in into is it its itself just let me more most my myself no nor not now of
	off on once only or other our ours ourselves out over own same she should so some such than that the their theirs them
	themselves then there these they this those through to too under until up very was we were what when where which while
	who whom why will with would you your yours yourself yourselves yes yeah ok okay think know like really also get got
	going go want need make one two well thing things lot maybe actually something kind sort mean right guess pretty
	och att det som en på är av för med till den har de inte om ett men var jag så vi kan man ska skulle eller nu där
	från hade när vad bara också mycket alla sig dem ja nej hur här detta denna dessa vara blir blev mer någon något
	og i det som en på er av for med til den har de ikke om et men var jeg så vi kan skal skulle eller nå der fra
	hadde når hva bare også mye alle seg dem ja nei hvordan her dette være blir ble mer noen noe jo
	af at det der hvad hvor meget nogen noget være blev
	ja ei on oli ovat että se ne tämä tuo mitä kun kuin mutta tai myös niin vain jo nyt minä sinä hän me te he
	olla ollut voi pitää kanssa mukaan sitten`) {
		m[w] = true
	}
	return m
}()

func tokenize(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-'
	}) {
		w = strings.Trim(w, "-")
		if len([]rune(w)) < 3 || stopwords[w] {
			continue
		}
		if _, err := strconv.Atoi(w); err == nil {
			continue
		}
		out = append(out, w)
	}
	return out
}

// Keywords returns the top-n terms by frequency with deterministic ties.
func Keywords(texts []string, n int) []WordCount {
	counts := map[string]int{}
	for _, t := range texts {
		for _, w := range tokenize(t) {
			counts[w]++
		}
	}
	list := make([]WordCount, 0, len(counts))
	for w, c := range counts {
		list = append(list, WordCount{Text: w, Count: c})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return list[i].Text < list[j].Text
	})
	if len(list) > n {
		list = list[:n]
	}
	return list
}

var sentenceSplit = regexp.MustCompile(`([.!?])\s+`)

func sentences(text string) []string {
	parts := sentenceSplit.ReplaceAllString(text, "$1\n")
	var out []string
	for _, p := range strings.Split(parts, "\n") {
		if p = strings.TrimSpace(p); len([]rune(p)) >= 12 {
			out = append(out, p)
		}
	}
	return out
}

var actionRe = regexp.MustCompile(`(?i)\b(action item|todo|to-do|we will|we'll|i will|i'll|next step|follow up|follow-up|decided|agreed|deadline|by (monday|tuesday|wednesday|thursday|friday|next week)|vi ska|vi kommer|beslut|åtgärd|vi skal|besluttet|sovittiin|päätettiin)\b`)

// Summary is the analysed form of a conversation.
type Summary struct {
	Keywords  []WordCount
	Topics    []Topic
	Questions []string
	Actions   []string
	Speakers  []WordCount
}

// Topic is a segment of the conversation with key points.
type Topic struct {
	Title  string
	Points []string
}

// Summarize extracts keywords, topics, questions and action items.
func Summarize(utts []Utterance, maxTopics int) *Summary {
	s := &Summary{}
	var all []string
	spk := map[string]int{}
	seenQ := map[string]bool{}
	seenA := map[string]bool{}
	for _, u := range utts {
		all = append(all, u.Text)
		if u.Speaker != "" {
			spk[u.Speaker]++
		}
		for _, sen := range sentences(u.Text + " ") {
			key := strings.ToLower(sen)
			if strings.HasSuffix(sen, "?") && !seenQ[key] && len(s.Questions) < 12 {
				seenQ[key] = true
				s.Questions = append(s.Questions, truncRunes(sen, 200))
			}
			if actionRe.MatchString(sen) && !seenA[key] && len(s.Actions) < 12 {
				seenA[key] = true
				s.Actions = append(s.Actions, truncRunes(sen, 200))
			}
		}
	}
	s.Keywords = Keywords(all, 40)
	for name, c := range spk {
		s.Speakers = append(s.Speakers, WordCount{Text: name, Count: c})
	}
	sort.Slice(s.Speakers, func(i, j int) bool {
		if s.Speakers[i].Count != s.Speakers[j].Count {
			return s.Speakers[i].Count > s.Speakers[j].Count
		}
		return s.Speakers[i].Text < s.Speakers[j].Text
	})
	if maxTopics <= 0 {
		maxTopics = 4
	}
	// Segment the conversation into contiguous chunks of similar size and
	// summarise each with its own keywords and most representative sentences.
	nTopics := maxTopics
	if len(utts) < nTopics*3 {
		nTopics = max(1, len(utts)/3)
	}
	if len(utts) == 0 {
		return s
	}
	chunk := (len(utts) + nTopics - 1) / nTopics
	usedTitle := map[string]bool{}
	for start := 0; start < len(utts); start += chunk {
		end := min(start+chunk, len(utts))
		var texts []string
		for _, u := range utts[start:end] {
			texts = append(texts, u.Text)
		}
		kw := Keywords(texts, 6)
		weight := map[string]int{}
		var title []string
		for _, k := range kw {
			weight[k.Text] = k.Count
			if len(title) < 3 && !usedTitle[k.Text] {
				title = append(title, k.Text)
			}
		}
		for _, t := range title {
			usedTitle[t] = true
		}
		type scored struct {
			s     string
			score float64
			idx   int
		}
		var cands []scored
		idx := 0
		for _, t := range texts {
			for _, sen := range sentences(t + " ") {
				if strings.HasSuffix(sen, "?") {
					continue
				}
				toks := tokenize(sen)
				if len(toks) == 0 {
					continue
				}
				sc := 0.0
				for _, w := range toks {
					sc += float64(weight[w])
				}
				cands = append(cands, scored{sen, sc / float64(len(toks)+2), idx})
				idx++
			}
		}
		sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
		cands = cands[:min(4, len(cands))]
		sort.Slice(cands, func(i, j int) bool { return cands[i].idx < cands[j].idx })
		tp := Topic{Title: titleCase(strings.Join(title, ", "))}
		if tp.Title == "" {
			tp.Title = fmt.Sprintf("Part %d", len(s.Topics)+1)
		}
		for _, c := range cands {
			tp.Points = append(tp.Points, truncRunes(c.s, 200))
		}
		s.Topics = append(s.Topics, tp)
	}
	return s
}

func titleCase(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// FromConversation turns a conversation into a deck ("conversation → slides").
func FromConversation(title string, utts []Utterance) (*Deck, error) {
	if len(utts) == 0 {
		return nil, errors.New("nothing to convert: the conversation is empty")
	}
	sum := Summarize(utts, 4)
	d := &Deck{Title: CleanText(title, 200), Theme: "light"}
	if d.Title == "" {
		d.Title = "Conversation summary"
	}
	add := func(typ string, c Config) {
		if norm, err := Normalize(typ, mustJSON(c)); err == nil {
			d.Slides = append(d.Slides, DeckSlide{Type: typ, Config: norm})
		}
	}
	var topicTitles []string
	for _, t := range sum.Topics {
		topicTitles = append(topicTitles, t.Title)
	}
	desc := fmt.Sprintf("%d contributions", len(utts))
	if len(sum.Speakers) > 0 {
		desc += fmt.Sprintf(" from %d participants", len(sum.Speakers))
	}
	add(TypeContent, Config{Title: d.Title, Description: desc, Size: "large"})
	if len(sum.Keywords) > 0 {
		var words []WeightedWord
		for _, k := range sum.Keywords {
			words = append(words, WeightedWord{Text: k.Text, Weight: k.Count})
		}
		add(TypeContent, Config{Title: "What we talked about", Words: words})
	}
	add(TypeContent, Config{Title: "Themes", Bullets: firstN(topicTitles, 8)})
	for _, t := range sum.Topics {
		add(TypeContent, Config{Title: t.Title, Bullets: t.Points, Align: "left"})
	}
	if len(sum.Actions) > 0 {
		add(TypeContent, Config{Title: "Decisions & action items", Bullets: firstN(sum.Actions, 10), Align: "left"})
	}
	if len(sum.Questions) > 0 {
		add(TypeContent, Config{Title: "Open questions", Bullets: firstN(sum.Questions, 10), Align: "left"})
	}
	if len(topicTitles) >= 2 {
		add(TypeRanking, Config{Title: "Which theme should we prioritise?", Items: opts(firstN(topicTitles, 10))})
	}
	if len(sum.Questions) >= 2 {
		add(TypeMultipleChoice, Config{Title: "Which open question should we answer first?", Options: opts(firstN(sum.Questions, 10)), Chart: "bars"})
	}
	add(TypeOpenEnded, Config{Title: "What did we miss?"})
	add(TypeQA, Config{Title: "Questions about the summary?", AllowUpvotes: true})
	return d, nil
}
