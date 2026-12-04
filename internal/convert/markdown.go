package convert

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// Plenum Markdown is a human-friendly, round-trippable text form of a
// presentation (see docs/USAGE.md#markdown):
//
//	---
//	settings:
//	  theme: ocean
//	---
//
//	# Presentation title
//
//	## Which fruit do you like?
//	<!-- type: quiz -->
//	<!-- config: {"id":"s1","time_limit":20,"option_ids":["a","b"]} -->
//
//	![](/media/abc123)
//
//	Body text, one paragraph per line.
//
//	- Apple
//	- [x] Banana
//
//	| | Sales |
//	| --- | --- |
//	| Q1 | 10 |
//
//	> Notes: speaker notes, one line per quote line
//
// Every slide is a "## " heading. The type comment names the slide type
// (without it the type is inferred: options with a checked box make a quiz,
// options a poll, a title ending in "?" an open question, anything else a
// content slide). The config comment carries every other field as JSON, so
// all slide types and fields round-trip, including ones added later;
// unknown config fields are ignored on import. A document without any
// "## " heading is read as a plain outline (see ParseOutline).

// MaxMarkdownBytes bounds a Markdown document.
const MaxMarkdownBytes = 2 << 20

// visible slide fields that are written as Markdown rather than in config.
var mdVisible = []string{"type", "title", "body", "image", "notes", "options", "correct"}

// MarshalMarkdown writes p as Plenum Markdown.
func MarshalMarkdown(p *model.Presentation) []byte {
	var b bytes.Buffer
	if fm, err := yaml.Marshal(struct {
		Settings model.Settings `yaml:"settings"`
	}{p.Settings}); err == nil {
		b.WriteString("---\n")
		b.Write(fm)
		b.WriteString("---\n\n")
	}
	b.WriteString("# " + p.Title + "\n")
	for _, s := range p.Slides {
		b.WriteString(strings.TrimRight("\n## "+s.Title, " ") + "\n")
		b.WriteString("<!-- type: " + string(s.Type) + " -->\n")
		if cfg := slideConfig(s); cfg != "" {
			b.WriteString("<!-- config: " + cfg + " -->\n")
		}
		if s.Image != "" {
			b.WriteString("\n![](" + s.Image + ")\n")
		}
		if s.Body != "" {
			b.WriteByte('\n')
			for _, line := range strings.Split(s.Body, "\n") {
				b.WriteString(escapeBodyLine(line) + "\n")
			}
		}
		if len(s.Options) > 0 {
			b.WriteByte('\n')
			correct := map[string]bool{}
			for _, c := range s.Correct {
				correct[c] = true
			}
			for _, o := range s.Options {
				b.WriteString("- ")
				if hasCorrect(s.Type) {
					if correct[o.ID] {
						b.WriteString("[x] ")
					} else {
						b.WriteString("[ ] ")
					}
				}
				if o.Image != "" {
					b.WriteString("![" + strings.NewReplacer(`\`, `\\`, "]", `\]`).Replace(o.Label) + "](" + o.Image + ")\n")
				} else {
					b.WriteString(escapeItem(o.Label) + "\n")
				}
			}
		}
		if c := s.DataChart; c != nil && len(c.Labels) > 0 {
			b.WriteString("\n| |")
			for _, ser := range c.Series {
				b.WriteString(" " + escapeCell(ser.Name) + " |")
			}
			b.WriteString("\n|---|")
			for range c.Series {
				b.WriteString("---|")
			}
			b.WriteByte('\n')
			for i, l := range c.Labels {
				b.WriteString("| " + escapeCell(l) + " |")
				for _, ser := range c.Series {
					v := ""
					if i < len(ser.Values) {
						v = strconv.FormatFloat(ser.Values[i], 'f', -1, 64)
					}
					b.WriteString(" " + v + " |")
				}
				b.WriteByte('\n')
			}
		}
		if s.Notes != "" {
			b.WriteByte('\n')
			for i, line := range strings.Split(s.Notes, "\n") {
				if i == 0 {
					line = "Notes: " + line
				}
				b.WriteString(strings.TrimRight("> "+line, " ") + "\n")
			}
		}
	}
	return b.Bytes()
}

// slideConfig returns the JSON of every field not written as Markdown.
func slideConfig(s model.Slide) string {
	raw, err := json.Marshal(s)
	if err != nil {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range mdVisible {
		delete(m, k)
	}
	delete(m, "crossword") // rebuilt from the clues
	delete(m, "word_grid") // rebuilt from the words
	if dc, ok := m["data_chart"].(map[string]any); ok {
		delete(dc, "labels")
		delete(dc, "series") // written as the table
	}
	if len(s.Options) > 0 {
		ids := make([]string, len(s.Options))
		alts := make([]string, len(s.Options))
		matches := make([]string, len(s.Options))
		mImages := make([]string, len(s.Options))
		mAlts := make([]string, len(s.Options))
		hasAlt, hasMatch, hasMatchImage := false, false, false
		for i, o := range s.Options {
			ids[i] = o.ID
			alts[i] = o.Alt
			matches[i] = o.Match
			mImages[i], mAlts[i] = o.MatchImage, o.MatchAlt
			hasAlt = hasAlt || o.Alt != ""
			hasMatch = hasMatch || o.Match != ""
			hasMatchImage = hasMatchImage || o.MatchImage != ""
		}
		if hasMatchImage {
			m["option_match_images"] = mImages // matching quiz: right-hand images
			m["option_match_alts"] = mAlts
		}
		m["option_ids"] = ids
		if hasAlt {
			m["option_alts"] = alts // image descriptions (image choice)
		}
		if hasMatch {
			m["option_matches"] = matches // pairs and categories (quizzes)
		}
	}
	if len(m) == 0 {
		return ""
	}
	out, err := json.Marshal(m) // map keys are sorted by encoding/json
	if err != nil {
		return ""
	}
	// "--" must not appear inside an HTML comment.
	return strings.ReplaceAll(string(out), "--", `--`)
}

var mdSpecialStart = regexp.MustCompile(`^(?:[#>|*+\-\\\[]|!\[|<!--|\d+[.)]\s|` + "```" + `|\s)`)

func escapeBodyLine(l string) string {
	if mdSpecialStart.MatchString(l) {
		return `\` + l
	}
	return l
}

func escapeItem(l string) string {
	if strings.HasPrefix(l, "[") || strings.HasPrefix(l, "![") || strings.HasPrefix(l, `\`) || strings.HasPrefix(l, "<!--") {
		return `\` + l
	}
	return l
}

func escapeCell(s string) string {
	return strings.NewReplacer(`\`, `\\`, "|", `\|`).Replace(s)
}

var (
	mdTypeRe       = regexp.MustCompile(`^<!--\s*type:\s*([A-Za-z0-9_&\- ]+?)\s*-->$`)
	mdConfigRe     = regexp.MustCompile(`^<!--\s*config:\s*(\{.*\})\s*-->$`)
	mdImageRe      = regexp.MustCompile(`^!\[((?:[^\]\\]|\\.)*)\]\(([^()\s]*)\)$`)
	mdItemRe       = regexp.MustCompile(`^(?:[-*+]|\d{1,3}[.)])\s+(.*)$`)
	mdCheckRe      = regexp.MustCompile(`^\[([ xX])\]\s+(.*)$`)
	frontMatterKey = regexp.MustCompile(`(?m)^(?:settings|title)\s*:`)
	mdTableSep     = regexp.MustCompile(`^\|?\s*:?-{1,}:?\s*(\|\s*:?-{1,}:?\s*)*\|?$`)
)

type mdSlide struct {
	line    int
	title   string
	typ     string
	config  string
	image   string
	body    []string
	items   []mdItem
	table   [][]string
	notes   []string
	checked bool
}

type mdItem struct {
	label, image string
	box          byte // 0 none, ' ' unchecked, 'x' checked
}

// ParseMarkdown reads Plenum Markdown or a plain Markdown outline.
func ParseMarkdown(text string) (*model.Presentation, error) {
	if len(text) > MaxMarkdownBytes {
		return nil, fmt.Errorf("%w: document too large", ErrInvalid)
	}
	text = strings.TrimPrefix(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\uFEFF")
	lines := strings.Split(text, "\n")
	p := &model.Presentation{}
	start := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		end := -1
		for i := 1; i < len(lines); i++ {
			if t := strings.TrimSpace(lines[i]); t == "---" || t == "..." {
				end = i
				break
			}
		}
		if end > 0 && frontMatterKey.MatchString(strings.Join(lines[1:end], "\n")) {
			var fm struct {
				Title    string         `yaml:"title"`
				Settings model.Settings `yaml:"settings"`
			}
			if err := yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &fm); err != nil {
				return nil, fmt.Errorf("%w: front matter: %s", ErrInvalid, firstLine(err.Error()))
			}
			p.Title, p.Settings = fm.Title, fm.Settings
			start = end + 1
		}
	}
	lines = lines[start:]
	structured := false
	inFence := false
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		if !inFence && (strings.HasPrefix(l, "## ") || strings.TrimSpace(l) == "##") {
			structured = true
			break
		}
	}
	if !structured {
		return outlineToPresentation(p, strings.Join(lines, "\n"))
	}
	var slides []*mdSlide
	var cur *mdSlide
	inFence, inComment, inNotes := false, false, false
	for n, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		trim := strings.TrimSpace(line)
		if inComment {
			if strings.Contains(trim, "-->") {
				inComment = false
			}
			continue
		}
		if !inFence && (strings.HasPrefix(line, "## ") || trim == "##") {
			cur = &mdSlide{line: n + start + 1, title: strings.TrimSpace(strings.TrimPrefix(trim, "##"))}
			slides = append(slides, cur)
			inNotes = false
			if len(slides) > model.MaxSlides {
				return nil, fmt.Errorf("%w: at most %d slides", ErrInvalid, model.MaxSlides)
			}
			continue
		}
		if cur == nil {
			if !inFence && strings.HasPrefix(line, "# ") && p.Title == "" {
				p.Title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
			}
			continue
		}
		if strings.HasPrefix(trim, "```") {
			inFence = !inFence
			cur.body = append(cur.body, line)
			continue
		}
		if inFence {
			cur.body = append(cur.body, line)
			continue
		}
		switch {
		case trim == "":
			inNotes = false
			if len(cur.body) > 0 {
				cur.body = append(cur.body, "")
			}
		case strings.HasPrefix(trim, "<!--"):
			if m := mdTypeRe.FindStringSubmatch(trim); m != nil {
				cur.typ = m[1]
			} else if m := mdConfigRe.FindStringSubmatch(trim); m != nil {
				cur.config = m[1]
			} else if !strings.Contains(trim, "-->") {
				inComment = true
			}
		case strings.HasPrefix(trim, ">"):
			l := strings.TrimPrefix(strings.TrimPrefix(trim, ">"), " ")
			if len(cur.notes) == 0 || !inNotes && len(cur.notes) > 0 {
				if len(cur.notes) > 0 {
					cur.notes = append(cur.notes, "")
				}
				for _, pre := range []string{"Notes:", "**Notes:**", "notes:", "**Notes**:"} {
					if strings.HasPrefix(l, pre) {
						l = strings.TrimPrefix(strings.TrimPrefix(l, pre), " ")
						break
					}
				}
			}
			cur.notes = append(cur.notes, l)
			inNotes = true
		case strings.HasPrefix(trim, "|"):
			if !mdTableSep.MatchString(trim) {
				cur.table = append(cur.table, splitRow(trim))
			}
		case strings.HasPrefix(line, `\`):
			cur.body = append(cur.body, line[1:])
		default:
			if m := mdItemRe.FindStringSubmatch(trim); m != nil {
				cur.items = append(cur.items, parseItem(m[1]))
				continue
			}
			if m := mdImageRe.FindStringSubmatch(trim); m != nil && cur.image == "" && len(cur.body) == 0 {
				cur.image = m[2]
				continue
			}
			cur.body = append(cur.body, line)
		}
	}
	for i, ms := range slides {
		s, err := ms.toSlide()
		if err != nil {
			return nil, fmt.Errorf("%w: slide %d (line %d): %v", ErrInvalid, i+1, ms.line, err)
		}
		p.Slides = append(p.Slides, s)
	}
	if p.Title == "" && len(p.Slides) > 0 {
		p.Title = p.Slides[0].Title
	}
	return p, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return textutil.Line(s, 160)
}

func parseItem(s string) mdItem {
	var it mdItem
	if m := mdCheckRe.FindStringSubmatch(s); m != nil {
		it.box = ' '
		if m[1] != " " {
			it.box = 'x'
		}
		s = m[2]
	}
	if m := mdImageRe.FindStringSubmatch(s); m != nil {
		it.label = strings.NewReplacer(`\]`, "]", `\\`, `\`).Replace(m[1])
		it.image = m[2]
		return it
	}
	it.label = strings.TrimPrefix(s, `\`)
	return it
}

// splitRow splits a Markdown table row on unescaped pipes.
func splitRow(row string) []string {
	row = strings.TrimSpace(row)
	row = strings.TrimPrefix(row, "|")
	if strings.HasSuffix(row, "|") && !strings.HasSuffix(row, `\|`) {
		row = row[:len(row)-1]
	}
	var out []string
	var cur strings.Builder
	for i := 0; i < len(row); i++ {
		switch {
		case row[i] == '\\' && i+1 < len(row) && (row[i+1] == '|' || row[i+1] == '\\'):
			cur.WriteByte(row[i+1])
			i++
		case row[i] == '|':
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(row[i])
		}
	}
	return append(out, strings.TrimSpace(cur.String()))
}

// usesOptions reports whether options are meaningful for the type.
func usesOptions(t model.SlideType) bool {
	switch t {
	case model.MultipleChoice, model.Quiz, model.Ranking, model.Scale, model.Points, model.Matrix, model.ImageChoice,
		model.YesNo, model.Categorize, model.Prediction, model.BeforeAfter, model.BestWorst, model.Pairwise,
		model.Crossword, model.Bingo, model.WordSearch:
		return true
	}
	return false
}

// hasCorrect reports whether options of the type are written with check
// boxes marking the correct answers.
func hasCorrect(t model.SlideType) bool {
	return t == model.Quiz || t == model.Prediction || t == model.BeforeAfter
}

func (ms *mdSlide) toSlide() (model.Slide, error) {
	var s model.Slide
	var extra struct {
		OptionIDs     []string `json:"option_ids"`
		OptionAlts    []string `json:"option_alts"`
		OptionMatches []string `json:"option_matches"`
		MatchImages   []string `json:"option_match_images"`
		MatchAlts     []string `json:"option_match_alts"`
	}
	if ms.config != "" {
		if err := json.Unmarshal([]byte(ms.config), &s); err != nil {
			return s, fmt.Errorf("config: %s", firstLine(err.Error()))
		}
		_ = json.Unmarshal([]byte(ms.config), &extra)
	}
	checked := false
	for _, it := range ms.items {
		checked = checked || it.box == 'x'
	}
	switch {
	case ms.typ != "":
		key := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(ms.typ), " ", "_"), "-", "_"))
		t, ok := typeAliases[key]
		if !ok {
			t = model.SlideType(key)
		}
		if !t.Valid() {
			return s, fmt.Errorf("unknown slide type %q", textutil.Line(ms.typ, 40))
		}
		s.Type = t
	case len(ms.items) > 0 && checked:
		s.Type = model.Quiz
	case len(ms.items) > 0 && strings.HasSuffix(ms.title, "?"):
		s.Type = model.MultipleChoice
	case len(ms.table) > 0 || len(ms.items) > 0:
		s.Type = model.Content
	case strings.HasSuffix(ms.title, "?"):
		s.Type = model.OpenText
	default:
		s.Type = model.Content
	}
	s.Title = ms.title
	s.Image = ms.image
	body := ms.body
	if usesOptions(s.Type) {
		s.Options = make([]model.Option, len(ms.items))
		s.Correct = nil
		for i, it := range ms.items {
			s.Options[i] = model.Option{Label: it.label, Image: it.image}
			if len(extra.OptionIDs) == len(ms.items) {
				s.Options[i].ID = extra.OptionIDs[i]
			} else {
				s.Options[i].ID = model.NewID()
			}
			if len(extra.OptionAlts) == len(ms.items) {
				s.Options[i].Alt = extra.OptionAlts[i]
			}
			if len(extra.OptionMatches) == len(ms.items) {
				s.Options[i].Match = extra.OptionMatches[i]
			}
			if len(extra.MatchImages) == len(ms.items) {
				s.Options[i].MatchImage = extra.MatchImages[i]
			}
			if len(extra.MatchAlts) == len(ms.items) {
				s.Options[i].MatchAlt = extra.MatchAlts[i]
			}
			if it.box == 'x' {
				s.Correct = append(s.Correct, s.Options[i].ID)
			}
		}
	} else {
		s.Options, s.Correct = nil, nil
		// List items on other slide types are body text.
		for len(body) > 0 && body[len(body)-1] == "" {
			body = body[:len(body)-1]
		}
		for _, it := range ms.items {
			body = append(body, "• "+it.label)
		}
	}
	for len(body) > 0 && body[len(body)-1] == "" {
		body = body[:len(body)-1]
	}
	s.Body = strings.Join(body, "\n")
	s.Notes = strings.Join(ms.notes, "\n")
	if len(ms.table) > 0 && s.Type == model.Content {
		if s.DataChart == nil {
			s.DataChart = &model.DataChart{Type: "bar"}
		}
		c := s.DataChart
		c.Labels, c.Series = nil, nil
		head := ms.table[0]
		for j := 1; j < len(head); j++ {
			c.Series = append(c.Series, model.ChartSeries{Name: head[j]})
		}
		for r, row := range ms.table[1:] {
			if len(row) == 0 {
				continue
			}
			c.Labels = append(c.Labels, row[0])
			for j := range c.Series {
				v := 0.0
				if j+1 < len(row) && row[j+1] != "" {
					f, ok := parseNumber(row[j+1])
					if !ok {
						return s, fmt.Errorf("table row %d: %q is not a number", r+1, textutil.Line(row[j+1], 30))
					}
					v = f
				}
				c.Series[j].Values = append(c.Series[j].Values, v)
			}
		}
	}
	return s, nil
}

// outlineToPresentation reads a document without slide headings as an
// outline: headings (or "---") start slides, a question with 2–30 bullets
// becomes a poll, a question alone an open question, the rest content.
func outlineToPresentation(p *model.Presentation, text string) (*model.Presentation, error) {
	src, err := ParseOutline(text)
	if err != nil {
		return nil, err
	}
	for _, s := range src {
		q := strings.HasSuffix(strings.TrimSpace(s.Title), "?")
		switch {
		case q && len(s.Bullets) >= 2 && len(s.Bullets) <= model.MaxOptions:
			p.Slides = append(p.Slides, model.Slide{Type: model.MultipleChoice, Title: s.Title, Options: options(s.Bullets)})
		case q && len(s.Bullets) == 0:
			p.Slides = append(p.Slides, model.Slide{Type: model.OpenText, Title: s.Title})
		default:
			body := ""
			if len(s.Bullets) > 0 {
				body = "• " + strings.Join(s.Bullets, "\n• ")
			}
			p.Slides = append(p.Slides, model.Slide{Type: model.Content, Title: s.Title, Body: body})
		}
	}
	if p.Title == "" {
		p.Title = src[0].Title
	}
	return p, nil
}
