package textutil

// Matching of typed quiz answers: case, diacritics, punctuation and spacing
// do not matter, and an optional typo tolerance accepts near misses.

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// letterFold spells out letters that have no decomposition into a base
// letter and a combining mark.
var letterFold = map[rune]string{
	'ø': "o", 'æ': "ae", 'œ': "oe", 'ß': "ss", 'đ': "d", 'ð': "d", 'ł': "l", 'þ': "th", 'ı': "i",
}

// AnswerKey returns the comparison key of a typed answer: lower case,
// diacritics removed ("Ångström" and "angstrom" are equal), punctuation
// and symbols dropped, whitespace collapsed.
func AnswerKey(s string) string {
	s = norm.NFD.String(Line(s, 0))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		r = unicode.ToLower(r)
		if m, ok := letterFold[r]; ok {
			b.WriteString(m)
			continue
		}
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case unicode.IsSpace(r) || r == '-' || r == '_' || r == '/':
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// Distance is the optimal string alignment distance between a and b
// (insertions, deletions, substitutions and swaps of neighbours), counted
// in runes. Inputs longer than maxRunes count as maximally distant so the
// quadratic table stays small.
func Distance(a, b string, maxRunes int) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) > maxRunes || len(rb) > maxRunes {
		return max(len(ra), len(rb))
	}
	prev2 := make([]int, len(rb)+1)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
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
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(rb)]
}

// TypoBudget is how many edits a typo-tolerant match allows for an
// accepted answer key: none for short answers (up to 3 letters), one up
// to 7 letters and two beyond.
func TypoBudget(key string) int {
	n := len([]rune(key))
	switch {
	case n <= 3:
		return 0
	case n <= 7:
		return 1
	}
	return 2
}
