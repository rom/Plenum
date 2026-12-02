package slides

import (
	"strings"
	"unicode"
)

// Filter masks blocked words in audience text. It is intentionally
// conservative: it masks whole words only (case-insensitive) so names like
// "Scunthorpe" are not mangled. Operators extend the list via config.
type Filter struct {
	words map[string]bool
}

// A short default list; extend with live.extra_blocked_words.
var defaultBlocked = []string{
	"fuck", "fucking", "fucker", "shit", "bullshit", "cunt", "bitch", "bastard", "asshole",
	"dick", "dickhead", "motherfucker", "wanker", "twat", "slut", "whore", "nigger", "faggot",
	"retard", "kys",
	// Swedish
	"fitta", "kuk", "hora", "jävla", "javla", "helvete", "knulla", "neger",
	// Norwegian / Danish
	"faen", "fitte", "pikk", "hore", "kuk", "dritt", "pik", "kusse", "luder", "lort", "fanden",
	// Finnish
	"vittu", "perkele", "saatana", "huora", "kyrpä", "paska", "neekeri",
}

// NewFilter builds a filter from the default list plus extras.
func NewFilter(enabled bool, extra []string) *Filter {
	if !enabled {
		return nil
	}
	f := &Filter{words: map[string]bool{}}
	for _, w := range append(defaultBlocked, extra...) {
		f.words[strings.ToLower(strings.TrimSpace(w))] = true
	}
	return f
}

// Mask replaces blocked words with asterisks of equal length.
func (f *Filter) Mask(s string) string {
	if f == nil {
		return s
	}
	runes := []rune(s)
	out := make([]rune, 0, len(runes))
	i := 0
	for i < len(runes) {
		if !unicode.IsLetter(runes[i]) && !unicode.IsDigit(runes[i]) {
			out = append(out, runes[i])
			i++
			continue
		}
		j := i
		for j < len(runes) && (unicode.IsLetter(runes[j]) || unicode.IsDigit(runes[j])) {
			j++
		}
		word := string(runes[i:j])
		if f.words[strings.ToLower(word)] {
			for k := i; k < j; k++ {
				if k == i {
					out = append(out, runes[k])
				} else {
					out = append(out, '*')
				}
			}
		} else {
			out = append(out, runes[i:j]...)
		}
		i = j
	}
	return string(out)
}
