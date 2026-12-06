package live

import (
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// Detached builds a read-only session over stored results, for example
// one earlier run of a presentation: st (its Rounds name the round shown
// of each slide) and res are restored like a loaded session, but the
// session is not registered with the manager, has no subscribers and is
// never persisted, so its snapshots, results and team data can be
// exported exactly like the live ones without touching the live session.
func (m *Manager) Detached(p *model.Presentation, st State, res *store.Results) *Session {
	s := newSession(m, p)
	st.Active = false
	s.state = st
	s.state.normalize(len(p.Slides))
	s.restore(res)
	s.discarded = true
	return s
}
