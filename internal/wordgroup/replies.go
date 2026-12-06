package wordgroup

// Grouping of identical open text replies. Unlike Merge, which joins
// similar words (plurals, typos, diacritics), this only joins replies
// that are the same answer written slightly differently, so a group never
// hides a different opinion behind a count.

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/rom/plenum/internal/textutil"
)

// MaxReplyKeyRunes bounds the part of a reply that is normalised: longer
// replies are compared on their first MaxReplyKeyRunes runes and their
// length in runes.
const MaxReplyKeyRunes = 2000

// trailingPunct are the sentence marks ignored at the end of a reply.
const trailingPunct = ".!?…,;:。！？，；：、"

// ReplyKey is the grouping key of an open text reply. Two replies are the
// same answer when their keys are equal. The key is, in this order:
//
//  1. Unicode NFC (composed and decomposed accents are the same);
//  2. invisible and formatting characters removed, except the zero-width
//     joiner of emoji sequences;
//  3. full Unicode case folding ("Yes", "YES" and "yes" are the same;
//     "Straße" and "STRASSE" too);
//  4. every run of white space (also line breaks) made one space, and
//     leading and trailing space removed;
//  5. sentence marks at the end removed: . ! ? … , ; : and their
//     full-width forms, with any space between them ("Yes!" and "yes"
//     are the same). A reply made only of such marks keeps them.
//
// Accents, other punctuation, emoji and the order of words still count:
// "café" and "cafe" stay apart.
func ReplyKey(s string) string {
	var tail int
	if r := []rune(s); len(r) > MaxReplyKeyRunes {
		tail = len(r)
		s = string(r[:MaxReplyKeyRunes])
	}
	s = cases.Fold().String(norm.NFC.String(s))
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		switch {
		case r != 0x200D && textutil.IsInvisible(r) && !unicode.IsSpace(r):
			continue
		case unicode.IsSpace(r):
			space = b.Len() > 0
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	out := b.String()
	if trimmed := strings.TrimRight(out, trailingPunct+" "); trimmed != "" {
		out = trimmed
	}
	if tail > 0 {
		out += "\x00" + strconv.Itoa(tail)
	}
	return out
}

// TextGroup is a reply as it is shown once: Text is the first spelling
// given, Count how many different people gave it.
type TextGroup struct {
	Text  string
	Count int
}

// Reply is an open text reply and who gave it (any stable id; empty
// counts every reply as a different person).
type Reply struct {
	Text   string
	Author string
}

// GroupReplies groups identical replies (see ReplyKey), counting each
// author once per group, and sorts the groups by count, most first; ties
// keep the order in which the groups first appear. Empty replies are
// skipped.
func GroupReplies(replies []Reply) []TextGroup {
	idx := map[string]int{}
	var seen []map[string]bool
	var out []TextGroup
	for _, r := range replies {
		if strings.TrimSpace(r.Text) == "" {
			continue
		}
		k := ReplyKey(r.Text)
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, TextGroup{Text: r.Text})
			seen = append(seen, map[string]bool{})
		}
		if r.Author != "" {
			if seen[i][r.Author] {
				continue
			}
			seen[i][r.Author] = true
		}
		out[i].Count++
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}
