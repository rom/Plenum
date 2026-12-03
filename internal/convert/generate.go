package convert

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

type phrases struct {
	which, rank, oneWord, confidence, thoughts, questions, rate, rateLow, rateHigh               string
	recap, heard, priority, missed, topQuestions, deck, notConfident, veryConfident, contentNote string
}

var lang = map[string]phrases{
	"en": {which: "Which matters most: %s?", rank: "Rank: %s", oneWord: "One word that comes to mind about “%s”",
		confidence: "How confident do you feel about “%s”?", thoughts: "What are your thoughts on “%s”?",
		questions: "Questions for the speaker", rate: "How useful was this session?", rateLow: "Not useful", rateHigh: "Very useful",
		recap: "Recap: %s", heard: "What we heard", priority: "Which theme should we prioritise?", missed: "What did we miss?",
		topQuestions: "Top questions", deck: "Interactive: %s", notConfident: "Not confident", veryConfident: "Very confident",
		contentNote: "Generated from your slides — review before presenting."},
	"sv": {which: "Vad är viktigast: %s?", rank: "Rangordna: %s", oneWord: "Ett ord du tänker på om ”%s”",
		confidence: "Hur säker känner du dig på ”%s”?", thoughts: "Vad tänker du om ”%s”?",
		questions: "Frågor till talaren", rate: "Hur användbart var detta pass?", rateLow: "Inte användbart", rateHigh: "Mycket användbart",
		recap: "Sammanfattning: %s", heard: "Det här hörde vi", priority: "Vilket tema ska vi prioritera?", missed: "Vad missade vi?",
		topQuestions: "Populäraste frågorna", deck: "Interaktiv: %s", notConfident: "Inte säker", veryConfident: "Mycket säker",
		contentNote: "Skapad från dina bilder — granska innan du presenterar."},
	"nb": {which: "Hva er viktigst: %s?", rank: "Ranger: %s", oneWord: "Ett ord du tenker på om «%s»",
		confidence: "Hvor trygg føler du deg på «%s»?", thoughts: "Hva tenker du om «%s»?",
		questions: "Spørsmål til foredragsholderen", rate: "Hvor nyttig var denne økten?", rateLow: "Ikke nyttig", rateHigh: "Svært nyttig",
		recap: "Oppsummering: %s", heard: "Dette hørte vi", priority: "Hvilket tema bør vi prioritere?", missed: "Hva gikk vi glipp av?",
		topQuestions: "Mest populære spørsmål", deck: "Interaktiv: %s", notConfident: "Ikke trygg", veryConfident: "Svært trygg",
		contentNote: "Laget fra lysbildene dine — gå gjennom før du presenterer."},
	"da": {which: "Hvad er vigtigst: %s?", rank: "Rangér: %s", oneWord: "Ét ord du tænker på om »%s«",
		confidence: "Hvor sikker føler du dig på »%s«?", thoughts: "Hvad tænker du om »%s«?",
		questions: "Spørgsmål til oplægsholderen", rate: "Hvor nyttig var denne session?", rateLow: "Ikke nyttig", rateHigh: "Meget nyttig",
		recap: "Opsummering: %s", heard: "Det hørte vi", priority: "Hvilket tema skal vi prioritere?", missed: "Hvad overså vi?",
		topQuestions: "Mest populære spørgsmål", deck: "Interaktiv: %s", notConfident: "Ikke sikker", veryConfident: "Meget sikker",
		contentNote: "Lavet ud fra dine slides — gennemgå før du præsenterer."},
	"fi": {which: "Mikä on tärkeintä: %s?", rank: "Järjestä: %s", oneWord: "Yksi sana aiheesta ”%s”",
		confidence: "Kuinka varma olet aiheesta ”%s”?", thoughts: "Mitä ajattelet aiheesta ”%s”?",
		questions: "Kysymyksiä puhujalle", rate: "Kuinka hyödyllinen tämä sessio oli?", rateLow: "Ei hyödyllinen", rateHigh: "Erittäin hyödyllinen",
		recap: "Yhteenveto: %s", heard: "Tätä kuulimme", priority: "Mikä teema pitäisi priorisoida?", missed: "Mitä jäi huomaamatta?",
		topQuestions: "Suosituimmat kysymykset", deck: "Interaktiivinen: %s", notConfident: "En ole varma", veryConfident: "Erittäin varma",
		contentNote: "Luotu dioistasi — tarkista ennen esittämistä."},
}

// supportedLang returns l if supported, else English.
func supportedLang(l string) string {
	if _, ok := lang[l]; ok {
		return l
	}
	return "en"
}

func phr(l string) phrases {
	if p, ok := lang[l]; ok {
		return p
	}
	return lang["en"]
}

func trimQ(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "?:.!")
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120]) + "…"
	}
	return s
}

func options(bullets []string) []model.Option {
	out := make([]model.Option, 0, len(bullets))
	for _, b := range bullets {
		out = append(out, model.Option{Label: textutil.Line(b, model.MaxLabelRunes)})
	}
	return out
}

// SuggestOptions controls question generation.
type SuggestOptions struct {
	Language       string
	IncludeContent bool
	AddQA          bool
	AddRating      bool
}

// Suggest turns source slides into an interactive presentation draft. The
// question type is chosen from the shape of each slide so that the result
// varies and feels natural.
func Suggest(title string, src []SourceSlide, o SuggestOptions) *model.Presentation {
	p := phr(o.Language)
	pr := &model.Presentation{Title: textutil.Line(fmt.Sprintf(p.deck, trimQ(title)), model.MaxPresTitle)}
	pr.Settings.Language = supportedLang(o.Language)
	pr.Settings.QAEnabled = o.AddQA
	add := func(s model.Slide) {
		if len(pr.Slides) < model.MaxSlides {
			pr.Slides = append(pr.Slides, s)
		}
	}
	for i, s := range src {
		t := trimQ(s.Title)
		if t == "" {
			continue
		}
		// Speaker notes travel with the source slide: onto its content
		// slide when one is generated, else onto the question.
		notes := s.Notes
		if o.IncludeContent {
			body := ""
			if len(s.Bullets) > 0 {
				body = "• " + strings.Join(s.Bullets, "\n• ")
			}
			cn := p.contentNote
			if notes != "" {
				cn = notes + "\n\n" + p.contentNote
			}
			add(model.Slide{Type: model.Content, Title: s.Title, Body: body, Image: s.Image, Notes: cn})
			notes = ""
		}
		before := len(pr.Slides)
		n := len(s.Bullets)
		switch {
		case strings.HasSuffix(strings.TrimSpace(s.Title), "?") && n >= 2 && n <= 8:
			add(model.Slide{Type: model.MultipleChoice, Title: s.Title, Options: options(s.Bullets)})
		case strings.HasSuffix(strings.TrimSpace(s.Title), "?"):
			add(model.Slide{Type: model.OpenText, Title: s.Title})
		case n >= 3 && n <= 8 && i%2 == 0:
			add(model.Slide{Type: model.Ranking, Title: fmt.Sprintf(p.rank, t), Options: options(s.Bullets)})
		case n >= 2 && n <= 8:
			add(model.Slide{Type: model.MultipleChoice, Title: fmt.Sprintf(p.which, t), Options: options(s.Bullets)})
		case n > 8:
			add(model.Slide{Type: model.OpenText, Title: fmt.Sprintf(p.thoughts, t)})
		case i%2 == 0:
			add(model.Slide{Type: model.WordCloud, Title: fmt.Sprintf(p.oneWord, t)})
		default:
			add(model.Slide{Type: model.Scale, Title: fmt.Sprintf(p.confidence, t),
				Options: []model.Option{{Label: t}}, ScaleMin: 1, ScaleMax: 5, MinLabel: p.notConfident, MaxLabel: p.veryConfident})
		}
		if notes != "" && len(pr.Slides) > before {
			pr.Slides[len(pr.Slides)-1].Notes = notes
		}
	}
	if o.AddQA {
		add(model.Slide{Type: model.QA, Title: p.questions})
	}
	if o.AddRating {
		add(model.Slide{Type: model.Scale, Title: p.rate, Options: []model.Option{{Label: p.rate}}, ScaleMin: 1, ScaleMax: 5, MinLabel: p.rateLow, MaxLabel: p.rateHigh})
	}
	return pr
}

var speakerRe = regexp.MustCompile(`^\s*(?:\[?\d{1,2}:\d{2}(?::\d{2})?\]?\s*)?(?:[^:\n]{1,30}:\s+)?`)

// SplitTranscript splits a pasted conversation into utterances, removing
// timestamps and "Speaker:" prefixes.
func SplitTranscript(text string) []string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = speakerRe.ReplaceAllString(line, "")
		line = textutil.Line(line, 2000)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// Theme is a recurring topic in a conversation.
type Theme struct {
	Term    string `json:"term"`
	Count   int    `json:"count"`
	Example string `json:"example"`
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-'
	})
}

// Themes extracts up to n recurring terms (words and two-word phrases) from
// texts, counting each term once per text (document frequency).
func Themes(texts []string, n int) []Theme {
	df := map[string]int{}
	example := map[string]string{}
	for _, t := range texts {
		ws := words(t)
		seen := map[string]bool{}
		var prev string
		for _, w := range ws {
			w = strings.Trim(w, "-")
			if len([]rune(w)) < 3 || stop[w] || isNumber(w) {
				prev = ""
				continue
			}
			terms := []string{w}
			if prev != "" {
				terms = append(terms, prev+" "+w)
			}
			for _, term := range terms {
				if !seen[term] {
					seen[term] = true
					df[term]++
					if ex, ok := example[term]; !ok || len(t) < len(ex) {
						example[term] = t
					}
				}
			}
			prev = w
		}
	}
	var out []Theme
	for term, c := range df {
		if c < 2 && len(texts) > 3 {
			continue
		}
		out = append(out, Theme{Term: term, Count: c, Example: textutil.Line(example[term], 160)})
	}
	sort.Slice(out, func(i, j int) bool {
		// Prefer phrases over their constituent words at equal frequency.
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		pi, pj := strings.Contains(out[i].Term, " "), strings.Contains(out[j].Term, " ")
		if pi != pj {
			return pi
		}
		return out[i].Term < out[j].Term
	})
	// Drop single words already covered by a chosen phrase.
	var final []Theme
	for _, t := range out {
		covered := false
		for _, f := range final {
			if strings.Contains(" "+f.Term+" ", " "+t.Term+" ") || strings.Contains(" "+t.Term+" ", " "+f.Term+" ") {
				covered = true
				break
			}
		}
		if !covered {
			final = append(final, t)
		}
		if len(final) >= n {
			break
		}
	}
	return final
}

func isNumber(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// Summarize turns a conversation (open answers, Q&A, transcript lines)
// into a recap presentation: themes, representative quotes, top questions
// and follow-up questions.
func Summarize(title string, texts []string, topQuestions []string, language string) *model.Presentation {
	p := phr(language)
	pr := &model.Presentation{Title: textutil.Line(fmt.Sprintf(p.recap, trimQ(title)), model.MaxPresTitle)}
	pr.Settings.Language = supportedLang(language)
	themes := Themes(texts, 6)
	if len(themes) > 0 {
		var body []string
		for _, t := range themes {
			body = append(body, fmt.Sprintf("• %s — “%s”", capitalize(t.Term), t.Example))
		}
		pr.Slides = append(pr.Slides, model.Slide{Type: model.Content, Title: p.heard, Body: strings.Join(body, "\n")})
	}
	if len(topQuestions) > 0 {
		if len(topQuestions) > 6 {
			topQuestions = topQuestions[:6]
		}
		pr.Slides = append(pr.Slides, model.Slide{Type: model.Content, Title: p.topQuestions, Body: "• " + strings.Join(topQuestions, "\n• ")})
	}
	if len(themes) >= 2 {
		var opts []model.Option
		for _, t := range themes {
			opts = append(opts, model.Option{Label: capitalize(t.Term)})
		}
		pr.Slides = append(pr.Slides, model.Slide{Type: model.MultipleChoice, Title: p.priority, Options: opts})
	}
	pr.Slides = append(pr.Slides, model.Slide{Type: model.OpenText, Title: p.missed})
	return pr
}

func capitalize(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

var stop = func() map[string]bool {
	m := map[string]bool{}
	add := func(s string) {
		for _, w := range strings.Fields(s) {
			m[w] = true
		}
	}
	add(`the and for are but not you all any can had her was one our out has him his how its may new now old see two who did get let put say she too use that with have this will your from they know want been good much some time very when come here just like long make many more only over such take than them well were what into also about would there their which could other these then those because should where while being does done each most both after again even still through before every might ever really yes yeah okay think thing things going people need lot way able don didn isn aren wasn weren won wouldn doesn haven hasn can't don't it's i'm we're they're let's maybe kind sort quite something anything nothing everything someone why our ours us we me my mine i am is be it of to in on at by an or as if so do no up`)
	// Swedish
	add(`och att det som är för med den till inte på har ett var jag han hon kan vi ni de dem men om så sig av från vara vad skulle eller när man också bara mycket hade blir blev där här finns sina sin sitt sitt mitt min mina din dina deras hans hennes efter under över mellan utan genom vill ska måste kanske alla allt något några andra annat samma sedan nu då ju väl nog lite mer mest ingen inget inga hur varför vilken vilket vilka denna detta dessa vår våra oss mig dig honom henne dom jo nej känns tycker tror`)
	// Norwegian / Danish
	add(`og det som er for med den til ikke på har ett var jeg han hun kan vi dere de dem men om så seg av fra være hva skulle eller når også bare mye hadde blir ble der her finnes sine sin sitt mitt min mine din dine deres hans hennes etter under over mellom uten gjennom vil skal må kanskje alle alt noe noen andre annet samme siden nå da jo vel nok litt mer mest ingen ikkje hvordan hvorfor hvilken hvilket hvilke denne dette disse vår våre oss meg deg ham henne synes tror føles og at er en et af fra jeg ikke med har til som men vi hvad hvis kun meget mange nogle andre hvor hvem hvorfor også bliver blev være været dette disse hans hendes deres vores jeres mig dig sig os jer`)
	// Finnish
	add(`ja on ei se että oli ovat olla kun niin mutta tai jos kuin myös vain hän me te he minä sinä mitä mikä miten miksi tämä tuo nämä nuo sen siitä siinä sitä ne niitä niiden joka jotka kanssa sitten vielä jo nyt kaikki koska ole olen olet olemme ollut ehkä aina paljon vähän enemmän pitää voi voisi täytyy minun sinun meidän teidän heidän oma omat jotain mitään kuten noin`)
	return m
}()
