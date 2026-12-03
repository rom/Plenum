// Package wordgroup merges similar word cloud entries and groups open text
// answers into themes. Everything here is local, deterministic and free of
// any AI or network service: the same input always gives the same output.
//
// Merging similar words works in three conservative steps:
//
//  1. Folding: lower case, diacritics removed (é→e, å→a, ö→o, æ→ae, ø→o,
//     ß→ss), hyphens and apostrophes dropped, whitespace collapsed and emoji
//     variation selectors removed. Emoji themselves are kept as they are.
//  2. Stemming: a few plural (and Scandinavian definite plural) endings are
//     stripped from Latin-script words of at least four letters, per
//     language. See Stem for the exact rules.
//  3. Typos: a word of seven or more letters joins a more frequent group
//     whose key starts with the same letter and is one edit away (two edits
//     from eleven letters). Only letters take part: numbers, emoji and
//     non-Latin scripts merge on the folded form alone.
//
// Presenters can keep individual variants apart (see Merge's keepApart).
package wordgroup

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/rom/plenum/internal/textutil"
)

// Variant is one spelling that was merged into a group.
type Variant struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
}

// Group is a merged word: Text is its most frequent spelling, Count the sum
// of all variants. Variants lists every spelling (most frequent first) and
// is empty when nothing was merged.
type Group struct {
	Text     string
	Count    int
	Variants []Variant
}

// Limits keeping the work bounded for very large inputs.
const (
	// MaxTypoGroups bounds the number of groups (most frequent first)
	// compared pairwise for typos.
	MaxTypoGroups = 400
	// MaxWordRunes bounds the length of a word that is folded and stemmed;
	// longer input is truncated first.
	MaxWordRunes = 200
)

var special = map[rune]string{
	'æ': "ae", 'ø': "o", 'ß': "ss", 'ð': "d", 'đ': "d", 'þ': "th", 'ł': "l", 'œ': "oe", 'ı': "i",
}

// Fold returns the case-, diacritic- and punctuation-insensitive form of s.
func Fold(s string) string {
	if utf8.RuneCountInString(s) > MaxWordRunes {
		s = string([]rune(s)[:MaxWordRunes])
	}
	s = norm.NFD.String(strings.ToLower(s))
	var b strings.Builder
	space := false
	for _, r := range s {
		switch {
		case r == utf8.RuneError, unicode.Is(unicode.Mn, r), r == 0xFE0E, r == 0xFE0F,
			r == '-', r == '\'', r == '’', r == '‐', r == '‑',
			r != 0x200D && textutil.IsInvisible(r):
			continue
		case unicode.IsSpace(r):
			space = b.Len() > 0
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		if x, ok := special[r]; ok {
			b.WriteString(x)
		} else {
			b.WriteRune(r)
		}
	}
	return norm.NFC.String(b.String())
}

// latin reports whether s consists only of Latin letters.
func latin(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.Is(unicode.Latin, r) {
			return false
		}
	}
	return true
}

type rule struct{ suffix, repl string }

// Plural endings per language, longest first. A rule applies when at least
// minStem runes remain.
var rules = map[string][]rule{
	"en": {{"sses", "ss"}, {"ches", "ch"}, {"shes", "sh"}, {"xes", "x"}, {"ies", "y"}, {"s", ""}},
	"sv": {{"arna", ""}, {"erna", ""}, {"orna", ""}, {"ar", ""}, {"er", ""}, {"or", ""}},
	"nb": {{"ene", ""}, {"er", ""}, {"e", ""}},
	"da": {{"erne", ""}, {"ene", ""}, {"er", ""}, {"e", ""}},
	"fi": {{"t", ""}},
}

const minStem = 3

// Stem strips one plural ending from a folded word in lang ("en", "sv",
// "nb", "da", "fi"; anything else is treated as "en"). It is deliberately
// conservative: only Latin-script words of four or more letters are
// touched, at least three letters always remain, and only one rule applies.
//
//   - en: -sses→-ss, -ches→-ch, -shes→-sh, -xes→-x, -ies→-y, -s (not after
//     s, u or i: "glass", "virus", "analysis" stay).
//   - sv: -arna, -erna, -orna, -ar, -er, -or ("bilarna"→"bil",
//     "datorer"→"dator").
//   - nb: -ene, -er, -e ("bilene"→"bil", "jenter"→"jent").
//   - da: -erne, -ene, -er, -e ("bilerne"→"bil").
//   - fi: nominative plural -t after a vowel ("talot"→"talo").
func Stem(word, lang string) string {
	if !latin(word) || utf8.RuneCountInString(word) < 4 {
		return word
	}
	rs, ok := rules[lang]
	if !ok {
		rs = rules["en"]
		lang = "en"
	}
	for _, r := range rs {
		if !strings.HasSuffix(word, r.suffix) {
			continue
		}
		stem := strings.TrimSuffix(word, r.suffix)
		if utf8.RuneCountInString(stem+r.repl) < minStem {
			return word
		}
		switch {
		case lang == "en" && r.suffix == "s":
			if last, _ := utf8.DecodeLastRuneInString(stem); last == 's' || last == 'u' || last == 'i' {
				return word
			}
		case lang == "fi":
			if last, _ := utf8.DecodeLastRuneInString(stem); !strings.ContainsRune("aeiouy", last) {
				return word
			}
		}
		return stem + r.repl
	}
	return word
}

// Key is the merge key of a word: folded, and each word of it stemmed.
func Key(word, lang string) string {
	f := Fold(word)
	if !strings.Contains(f, " ") {
		return Stem(f, lang)
	}
	parts := strings.Split(f, " ")
	for i, p := range parts {
		parts[i] = Stem(p, lang)
	}
	return strings.Join(parts, " ")
}

// Distance is the optimal string alignment distance (Levenshtein plus
// adjacent transpositions) between a and b, capped: any distance above max
// is reported as max+1.
func Distance(a, b string, max int) int {
	ra, rb := []rune(a), []rune(b)
	if d := len(ra) - len(rb); d > max || -d > max {
		return max + 1
	}
	prev2 := make([]int, len(rb)+1)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		best := cur[0]
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			v := min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				v = min(v, prev2[j-2]+1)
			}
			cur[j] = v
			best = min(best, v)
		}
		if best > max {
			return max + 1
		}
		prev2, prev, cur = prev, cur, prev2
	}
	if prev[len(rb)] > max {
		return max + 1
	}
	return prev[len(rb)]
}

// typoBudget returns how many edits a key of n letters tolerates.
func typoBudget(n int) int {
	switch {
	case n >= 11:
		return 2
	case n >= 7:
		return 1
	}
	return 0
}

type group struct {
	key      string
	count    int
	variants map[string]int
	text     string // display spelling, fixed before typo merging
}

func sortedVariants(m map[string]int) []Variant {
	vs := make([]Variant, 0, len(m))
	for v, c := range m {
		vs = append(vs, Variant{Text: v, Count: c})
	}
	sort.Slice(vs, func(a, b int) bool {
		if vs[a].Count != vs[b].Count {
			return vs[a].Count > vs[b].Count
		}
		return vs[a].Text < vs[b].Text
	})
	return vs
}

// display picks the spelling shown for a group: most frequent, then
// lower case, then shortest, then alphabetical.
func display(vs []Variant) string {
	best := vs[0]
	for _, v := range vs[1:] {
		if v.Count != best.Count {
			if v.Count > best.Count {
				best = v
			}
			continue
		}
		vu, bu := v.Text != strings.ToLower(v.Text), best.Text != strings.ToLower(best.Text)
		if vu != bu {
			if !vu {
				best = v
			}
			continue
		}
		lv, lb := utf8.RuneCountInString(v.Text), utf8.RuneCountInString(best.Text)
		if lv != lb {
			if lv < lb {
				best = v
			}
			continue
		}
		if v.Text < best.Text {
			best = v
		}
	}
	return best.Text
}

// Merge groups similar words. counts maps each distinct spelling to its
// count; entries with an empty text or a count below one are ignored.
// Spellings in keepApart are never merged with anything (the presenter
// undid that merge). The result is sorted by count (descending), then text.
func Merge(counts map[string]int, lang string, keepApart map[string]bool) []Group {
	words := make([]string, 0, len(counts))
	for w, c := range counts {
		if c > 0 && strings.TrimSpace(w) != "" {
			words = append(words, w)
		}
	}
	sort.Strings(words)
	byKey := map[string]*group{}
	var groups []*group
	for _, w := range words {
		k := Key(w, lang)
		if k == "" || keepApart[w] {
			k = "\x00" + w // its own group, never matched
		}
		g := byKey[k]
		if g == nil {
			g = &group{key: k, variants: map[string]int{}}
			byKey[k] = g
			groups = append(groups, g)
		}
		g.variants[w] += counts[w]
		g.count += counts[w]
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].count != groups[j].count {
			return groups[i].count > groups[j].count
		}
		return groups[i].key < groups[j].key
	})
	// A group keeps the spelling chosen from its own variants: a typo that
	// joins it later never becomes the displayed word.
	for _, g := range groups {
		g.text = display(sortedVariants(g.variants))
	}
	// Typo pass: each group may join an earlier (more frequent) root.
	n := min(len(groups), MaxTypoGroups)
	merged := make([]bool, len(groups))
	for i := 1; i < n; i++ {
		gi := groups[i]
		budget := typoBudget(utf8.RuneCountInString(gi.key))
		if budget == 0 || !latin(gi.key) {
			continue
		}
		first, _ := utf8.DecodeRuneInString(gi.key)
		for j := 0; j < i; j++ {
			gj := groups[j]
			if merged[j] || !latin(gj.key) || !strings.HasPrefix(gj.key, string(first)) {
				continue
			}
			b := min(budget, typoBudget(utf8.RuneCountInString(gj.key)))
			if b == 0 || Distance(gi.key, gj.key, b) > b {
				continue
			}
			for v, c := range gi.variants {
				gj.variants[v] += c
			}
			gj.count += gi.count
			merged[i] = true
			break
		}
	}
	out := make([]Group, 0, len(groups))
	for i, g := range groups {
		if merged[i] {
			continue
		}
		vs := sortedVariants(g.variants)
		gr := Group{Text: g.text, Count: g.count}
		if len(vs) > 1 {
			gr.Variants = vs
		}
		out = append(out, gr)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Text < out[j].Text
	})
	return out
}
