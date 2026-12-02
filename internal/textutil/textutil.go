// Package textutil normalises untrusted user supplied text.
//
// Everything typed by an anonymous participant passes through Clean before it
// is stored or broadcast. The goal is to make text safe to display on a big
// screen: valid UTF-8, no control or invisible formatting characters that
// could be used to spoof or reorder text, collapsed whitespace and a bounded
// length measured in user-perceived characters (runes).
package textutil

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// IsInvisible reports whether r is a control, bidi override, zero-width or
// other formatting character that should never reach a display.
func IsInvisible(r rune) bool {
	switch {
	case r == 0x00AD, // soft hyphen
		r >= 0x200B && r <= 0x200F,   // zero width & LRM/RLM
		r >= 0x202A && r <= 0x202E,   // bidi embeddings/overrides
		r >= 0x2060 && r <= 0x206F,   // word joiner, invisible operators, bidi isolates
		r == 0xFEFF,                  // BOM / ZWNBSP
		r == 0x180E,                  // Mongolian vowel separator
		r >= 0xFFF9 && r <= 0xFFFB,   // interlinear annotations
		r >= 0xE0000 && r <= 0xE007F: // tag characters
		return true
	}
	if unicode.Is(unicode.Cc, r) && r != '\n' && r != '\t' && r != '\r' {
		return true
	}
	if unicode.Is(unicode.Co, r) || unicode.Is(unicode.Cs, r) {
		return true
	}
	return false
}

// Options controls Clean.
type Options struct {
	// MaxRunes truncates the result to at most this many runes (0 = no limit).
	MaxRunes int
	// Multiline keeps single newlines (collapsing runs of blank lines);
	// otherwise all whitespace collapses to a single space.
	Multiline bool
}

// Clean sanitises s according to opts. Invalid UTF-8 sequences are dropped.
func Clean(s string, opts Options) string {
	var b strings.Builder
	b.Grow(len(s))
	pendingSpace := false
	newlines := 0
	written := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == utf8.RuneError && size <= 1 {
			continue
		}
		if r == '\r' {
			continue
		}
		if IsInvisible(r) {
			continue
		}
		if r == '\n' && opts.Multiline {
			if written > 0 {
				newlines++
			}
			pendingSpace = false
			continue
		}
		if unicode.IsSpace(r) {
			if written > 0 {
				pendingSpace = true
			}
			continue
		}
		if opts.MaxRunes > 0 && written >= opts.MaxRunes {
			break
		}
		if newlines > 0 {
			if newlines > 2 {
				newlines = 2
			}
			if opts.MaxRunes > 0 && written+newlines >= opts.MaxRunes {
				break
			}
			b.WriteString(strings.Repeat("\n", newlines))
			written += newlines
			newlines = 0
			pendingSpace = false
		} else if pendingSpace {
			if opts.MaxRunes > 0 && written+1 >= opts.MaxRunes {
				break
			}
			b.WriteByte(' ')
			written++
			pendingSpace = false
		}
		b.WriteRune(r)
		written++
	}
	return b.String()
}

// Line cleans a single line value with a rune limit.
func Line(s string, max int) string { return Clean(s, Options{MaxRunes: max}) }

// Block cleans a multi-line value with a rune limit.
func Block(s string, max int) string { return Clean(s, Options{MaxRunes: max, Multiline: true}) }

// RuneLen returns the number of runes in s.
func RuneLen(s string) int { return utf8.RuneCountInString(s) }

// foldMap maps common look-alike characters and leetspeak to plain letters so
// that a filter cannot be bypassed with "sh1t" or full-width forms.
var foldMap = map[rune]rune{
	'0': 'o', '1': 'i', '3': 'e', '4': 'a', '5': 's', '7': 't', '8': 'b',
	'@': 'a', '$': 's', '!': 'i', '|': 'l', '€': 'e',
	// Cyrillic homoglyphs
	'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'у': 'y', 'х': 'x', 'і': 'i', 'к': 'k', 'м': 'm', 'т': 't', 'н': 'h',
	// Greek homoglyphs
	'α': 'a', 'ο': 'o', 'ε': 'e', 'ι': 'i', 'κ': 'k', 'ν': 'v', 'τ': 't',
}

// accentFold strips diacritics that are not significant for matching in the
// supported languages. Nordic letters (å ä ö æ ø) are deliberately kept.
var accentFold = map[rune]rune{
	'à': 'a', 'á': 'a', 'â': 'a', 'ã': 'a', 'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e',
	'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i', 'ò': 'o', 'ó': 'o', 'ô': 'o', 'õ': 'o',
	'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u', 'ý': 'y', 'ÿ': 'y', 'ñ': 'n', 'ç': 'c',
	'š': 's', 'ž': 'z',
}

// Fold produces a matching key: lower case, homoglyph/leet folded, accents
// removed (except Nordic letters), full-width forms narrowed and repeated
// letters collapsed to at most two. Non letters become spaces.
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	var prev rune
	repeat := 0
	for _, r := range s {
		if r >= 0xFF01 && r <= 0xFF5E { // full-width ASCII
			r -= 0xFEE0
		}
		r = unicode.ToLower(r)
		if m, ok := foldMap[r]; ok {
			r = m
		}
		if m, ok := accentFold[r]; ok {
			r = m
		}
		if !unicode.IsLetter(r) {
			if IsInvisible(r) || r == '*' || r == '.' || r == '_' || r == '-' {
				// Separators commonly inserted to dodge filters ("f.u.c.k").
				continue
			}
			r = ' '
		}
		if r == prev {
			repeat++
			if repeat >= 2 {
				continue
			}
		} else {
			repeat = 0
		}
		prev = r
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// NormalizeWord produces the canonical form of a word cloud entry: cleaned,
// lower-cased, trimmed of surrounding punctuation, whitespace collapsed.
func NormalizeWord(s string, max int) string {
	s = Line(s, max)
	s = strings.ToLower(s)
	s = strings.TrimFunc(s, func(r rune) bool {
		return unicode.IsPunct(r) || unicode.IsSymbol(r) || unicode.IsSpace(r)
	})
	return s
}

// IsBlank reports whether s has no visible content.
func IsBlank(s string) bool { return strings.TrimSpace(Line(s, 0)) == "" }
