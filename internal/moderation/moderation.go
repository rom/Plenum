// Package moderation implements the profanity filter used for word clouds,
// open answers and Q&A.
//
// The filter is intentionally conservative about prefixes: the supported
// languages (English, Swedish, Norwegian, Danish, Finnish) share many short
// letter sequences, so most entries match whole words only. Entries ending in
// "*" match as a prefix. Matching runs on a folded form of each token
// (lower case, leetspeak and homoglyphs mapped, accents stripped, repeated
// letters collapsed) and also on runs of single letters ("f u c k").
package moderation

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/rom/plenum/internal/textutil"
)

// Mode selects what happens to offensive text.
type Mode string

// Supported modes.
const (
	ModeOff   Mode = "off"
	ModeMask  Mode = "mask"
	ModeBlock Mode = "block"
)

// builtin lists per language. "*" suffix = prefix match.
var builtin = map[string][]string{
	"en": {
		"fuck*", "motherfuck*", "fck", "fuk", "fuq", "shit", "shits", "shitty", "shithead*", "bullshit*",
		"bitch*", "cunt*", "asshole*", "arsehole*", "bastard", "bastards", "dick", "dickhead*", "cock",
		"cocksuck*", "pussy", "pussies", "slut*", "whore*", "wank*", "twat", "twats", "nigger*", "nigga*",
		"faggot*", "fag", "fags", "retard", "retards", "retarded", "prick", "pricks", "bollocks", "piss",
		"pissed", "dumbass*", "jackass*", "douche*", "kys", "rape", "rapist*", "porn*",
	},
	"sv": {
		"jävla*", "jävlar", "jävel", "helvete", "helvetes", "fitta", "fittan", "fittor", "fittjävel",
		"kuk", "kuken", "kukar", "kukhuvud*", "hora", "horan", "horor", "horunge*", "skitstövel*",
		"knulla*", "knull", "knullar", "rövhål*", "neger*", "bögjävel*", "fittkärring*",
		"subba", "slyna", "idiotjävel*",
	},
	"no": {
		"faen", "faens", "jævla*", "jævel", "helvete", "fitte", "fitta", "kuk", "kuken", "hore", "horen",
		"horunge*", "dritsekk*", "pikk", "pikken", "kødd", "knulle*", "neger*", "rasshøl*", "fittetryne*",
	},
	"da": {
		"fanden", "fandme", "kraftedeme", "kraftedme", "lort", "lortet", "kusse", "fisse", "fissen",
		"pik", "pikken", "luder", "ludder", "røvhul*", "neger*", "bøsserøv*", "kneppe*", "pisseirriterende",
		"idiotsvin*",
	},
	"fi": {
		"vittu*", "perkele*", "saatana*", "paska*", "kusipää*", "mulkku*", "huora*", "kyrpä*",
		"helvetti*", "jumalauta", "nussi*", "neekeri*", "runkkari*", "vitun", "perseeseen",
		"persreikä*", "lutka*",
	},
}

// Filter detects and masks offensive words. A Filter is immutable after
// construction and safe for concurrent use.
type Filter struct {
	words    map[string]struct{}
	prefixes []string
	allow    map[string]struct{}
}

// New builds a filter from the built-in lists plus extra entries. Words in
// allow are never flagged (exact folded match).
func New(extra, allow []string) *Filter {
	f := &Filter{words: map[string]struct{}{}, allow: map[string]struct{}{}}
	addAll := func(list []string) {
		for _, w := range list {
			prefix := strings.HasSuffix(w, "*")
			key := textutil.Fold(strings.TrimSuffix(w, "*"))
			key = strings.ReplaceAll(key, " ", "")
			if key == "" {
				continue
			}
			if prefix {
				f.prefixes = append(f.prefixes, key)
			} else {
				f.words[key] = struct{}{}
			}
		}
	}
	langs := make([]string, 0, len(builtin))
	for l := range builtin {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	for _, l := range langs {
		addAll(builtin[l])
	}
	addAll(extra)
	for _, w := range allow {
		key := strings.ReplaceAll(textutil.Fold(w), " ", "")
		if key != "" {
			f.allow[key] = struct{}{}
		}
	}
	sort.Strings(f.prefixes)
	return f
}

func (f *Filter) bad(key string) bool {
	if key == "" {
		return false
	}
	if _, ok := f.allow[key]; ok {
		return false
	}
	if f.match(key) {
		return true
	}
	// Fold keeps doubled letters ("fuuck"); also try with every run of
	// repeated letters collapsed to one so stretched words are caught.
	if c := collapseRepeats(key); c != key {
		if _, ok := f.allow[c]; ok {
			return false
		}
		return f.match(c)
	}
	return false
}

func (f *Filter) match(key string) bool {
	if _, ok := f.words[key]; ok {
		return true
	}
	for _, p := range f.prefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

func collapseRepeats(s string) string {
	var b strings.Builder
	var prev rune = -1
	for _, r := range s {
		if r != prev {
			b.WriteRune(r)
		}
		prev = r
	}
	return b.String()
}

type token struct {
	text string
	key  string
}

func tokenize(s string) []token {
	fields := strings.Fields(s)
	out := make([]token, 0, len(fields))
	for _, fld := range fields {
		out = append(out, token{text: fld, key: strings.ReplaceAll(textutil.Fold(fld), " ", "")})
	}
	return out
}

// flags returns, per token, whether it is offensive. Runs of single-letter
// tokens are joined and checked together ("f u c k").
func (f *Filter) flags(toks []token) []bool {
	flagged := make([]bool, len(toks))
	for i, t := range toks {
		if f.bad(t.key) {
			flagged[i] = true
		}
	}
	for i := 0; i < len(toks); {
		if utf8.RuneCountInString(toks[i].key) != 1 {
			i++
			continue
		}
		j := i
		var joined strings.Builder
		for j < len(toks) && utf8.RuneCountInString(toks[j].key) == 1 {
			joined.WriteString(toks[j].key)
			j++
		}
		if j-i >= 2 && f.bad(joined.String()) {
			for k := i; k < j; k++ {
				flagged[k] = true
			}
		}
		i = j
	}
	return flagged
}

// Contains reports whether s contains an offensive word.
func (f *Filter) Contains(s string) bool {
	toks := tokenize(s)
	for _, b := range f.flags(toks) {
		if b {
			return true
		}
	}
	// Catch words glued together without spaces, e.g. "you_shit".
	return f.bad(strings.ReplaceAll(textutil.Fold(s), " ", ""))
}

// Mask replaces each offensive token with its first letter followed by
// asterisks. Whitespace is normalised to single spaces. The second return
// value reports whether anything was masked.
func (f *Filter) Mask(s string) (string, bool) {
	toks := tokenize(s)
	if len(toks) == 0 {
		return "", false
	}
	flagged := f.flags(toks)
	changed := false
	parts := make([]string, len(toks))
	for i, t := range toks {
		if !flagged[i] {
			parts[i] = t.text
			continue
		}
		changed = true
		r, size := utf8.DecodeRuneInString(t.text)
		n := utf8.RuneCountInString(t.text[size:])
		if n == 0 && i > 0 && flagged[i-1] {
			// Continuation of a spelled-out word ("f u c k"): hide the
			// letter entirely, keeping only the first one.
			parts[i] = "*"
			continue
		}
		parts[i] = string(r) + strings.Repeat("*", n)
	}
	out := strings.Join(parts, " ")
	if !changed && f.bad(strings.ReplaceAll(textutil.Fold(s), " ", "")) {
		return strings.Repeat("*", utf8.RuneCountInString(out)), true
	}
	return out, changed
}

// Apply runs the filter according to mode. It returns the text to store, and
// whether the input must be rejected (block mode) or was modified.
func (f *Filter) Apply(mode Mode, s string) (out string, rejected, modified bool) {
	switch mode {
	case ModeBlock:
		if f.Contains(s) {
			return "", true, false
		}
		return s, false, false
	case ModeMask:
		m, ch := f.Mask(s)
		if !ch {
			return s, false, false
		}
		return m, false, true
	default:
		return s, false, false
	}
}
