package model

// Participant avatars: with Settings.Avatars ("Ask for an avatar") quiz
// participants pick an avatar of the picture library besides their
// nickname, shown on the leaderboard, the podium and lists of finishers.

import (
	"strings"

	"github.com/rom/plenum/internal/art"
)

// AvatarID returns the library id of a participant avatar given as an id
// or an "avatar:" reference (without parameters); "" when it is not an
// avatar of the library.
func AvatarID(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 64 {
		return ""
	}
	s = strings.TrimPrefix(s, art.KindAvatar+":")
	if art.Lookup(art.KindAvatar, s) == nil {
		return ""
	}
	return s
}
