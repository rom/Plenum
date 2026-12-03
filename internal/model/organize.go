package model

import (
	"sort"
	"strings"
	"unicode"

	"github.com/rom/plenum/internal/textutil"
)

// Limits on dashboard organisation. Folders are flat (no nesting) and
// belong to one user; tags belong to a presentation.
const (
	MaxFolders          = 100 // per user
	MaxFolderNameRunes  = 60
	MaxTags             = 10 // per presentation
	MaxTagRunes         = 32
	maxRawOrganizeBytes = 1024
)

// NormalizeFolderName cleans a folder name (invisible characters removed,
// whitespace collapsed) and checks its length.
func NormalizeFolderName(name string) (string, error) {
	if len(name) > maxRawOrganizeBytes {
		return "", verr("name", "at most %d characters", MaxFolderNameRunes)
	}
	n := textutil.Line(name, 0)
	if n == "" {
		return "", verr("name", "a folder name is required")
	}
	if textutil.RuneLen(n) > MaxFolderNameRunes {
		return "", verr("name", "at most %d characters", MaxFolderNameRunes)
	}
	return n, nil
}

// FolderKey is the case-insensitive identity of a folder name, used to keep
// names unique per user.
func FolderKey(name string) string { return strings.ToLower(name) }

func tagRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Mn, r) || r == ' ' || r == '-' || r == '_' || r == '.'
}

// NormalizeTag returns the canonical form of a tag: cleaned, lower case,
// trimmed of surrounding punctuation and whitespace. Tags may contain
// letters, digits, spaces, "-", "_" and ".".
func NormalizeTag(tag string) (string, error) {
	if len(tag) > maxRawOrganizeBytes {
		return "", verr("tags", "a tag is longer than %d characters", MaxTagRunes)
	}
	t := strings.ToLower(textutil.Line(tag, 0))
	t = strings.TrimFunc(t, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) || unicode.IsSpace(r) })
	if t == "" {
		return "", verr("tags", "a tag cannot be empty")
	}
	if textutil.RuneLen(t) > MaxTagRunes {
		return "", verr("tags", "a tag is longer than %d characters", MaxTagRunes)
	}
	for _, r := range t {
		if !tagRune(r) {
			return "", verr("tags", "tags may only contain letters, digits, spaces, - _ and .")
		}
	}
	return t, nil
}

// NormalizeTags normalises, de-duplicates and sorts tags and enforces the
// per-presentation limit.
func NormalizeTags(tags []string) ([]string, error) {
	if len(tags) > MaxTags*4 {
		return nil, verr("tags", "at most %d tags", MaxTags)
	}
	seen := map[string]bool{}
	out := []string{}
	for _, raw := range tags {
		t, err := NormalizeTag(raw)
		if err != nil {
			return nil, err
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	if len(out) > MaxTags {
		return nil, verr("tags", "at most %d tags", MaxTags)
	}
	sort.Strings(out)
	return out, nil
}
