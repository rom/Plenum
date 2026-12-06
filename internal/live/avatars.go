package live

// Participant avatars ("Ask for an avatar", model.Settings.Avatars):
// participants pick an avatar of the picture library; those who skip get
// a default one derived from their id, so every row of a leaderboard has
// one.

import (
	"hash/fnv"

	"github.com/rom/plenum/internal/art"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// DefaultAvatar is the avatar of a participant who did not pick one:
// stable for an id, from the library's avatars.
func DefaultAvatar(pid string) string {
	all := art.Avatars()
	if len(all) == 0 {
		return ""
	}
	h := fnv.New32a()
	h.Write([]byte(pid))
	return all[h.Sum32()%uint32(len(all))].ID
}

// fnvShare maps an id to [0, 1) (simulated choices without the random
// generator).
func fnvShare(id string) float64 {
	h := fnv.New32a()
	h.Write([]byte(id))
	return float64(h.Sum32()%1000) / 1000
}

// avatarFor returns the avatar of each participant when the presentation
// asks for avatars, else nil. Caller holds s.mu.
func (s *Session) avatarFor() func(string) string {
	if !s.pres.Settings.Avatars {
		return nil
	}
	return func(pid string) string {
		if p, ok := s.participants[pid]; ok && p.avatar != "" {
			return p.avatar
		}
		return DefaultAvatar(pid)
	}
}

// SetAvatar sets the participant's avatar: an avatar id of the library (or
// an "avatar:" reference); empty goes back to the default. It returns the
// avatar now shown.
func (s *Session) SetAvatar(pid, avatar string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.participants[pid]
	if !ok {
		return "", ErrNotParticipant
	}
	if !s.pres.Settings.Avatars {
		return "", ErrClosed
	}
	id := ""
	if avatar != "" {
		if id = model.AvatarID(avatar); id == "" {
			return "", ErrBadAction
		}
	}
	if !s.m.w.enqueue(store.PutParticipant{P: store.Participant{PresentationID: s.pres.ID, ID: pid, Nickname: p.nickname, CreatedAt: p.joined, Avatar: id}}) {
		return "", ErrBusy
	}
	p.avatar = id
	s.touch(false)
	if id == "" {
		return DefaultAvatar(pid), nil
	}
	return id, nil
}
