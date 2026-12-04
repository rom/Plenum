package model

// Validation of jigsaw slides. The slide's image is cut into an n×n grid
// of pieces (3×3 to 6×6); every participant starts from their own
// shuffle (JigsawStart), a seeded order the web app mirrors, optionally
// with pieces turned by quarter turns. An answer is the arrangement:
// Pieces[slot] is the piece in each slot (row by row) and Turns its
// quarter turns clockwise. The puzzle is solved when every piece is in
// its own slot, upright.

import (
	"strconv"

	"github.com/rom/plenum/internal/textutil"
)

// Jigsaw is the jigsaw slide type.
const Jigsaw SlideType = "jigsaw"

// Limits of jigsaw slides.
const (
	MinJigsawSize     = 3
	MaxJigsawSize     = 6
	DefaultJigsawSize = 4
	// JigsawMinMsPerPiece is the least time per piece a completion must
	// take from the participant's first answer to count (a solved
	// arrangement sent at once is not a solve).
	JigsawMinMsPerPiece = 200
)

func normalizeJigsaw(s *Slide, f func(string) string) error {
	s.Options, s.PoolFrom = nil, ""
	if s.Image == "" {
		return verr(f("image"), "add the picture to cut into pieces")
	}
	s.ImageAlt = textutil.Line(s.ImageAlt, MaxImageAltRunes)
	if s.ImageAlt == "" {
		return verr(f("image_alt"), "describe the picture (alt text) for screen readers")
	}
	if s.JigsawSize == 0 {
		s.JigsawSize = DefaultJigsawSize
	}
	if s.JigsawSize < MinJigsawSize || s.JigsawSize > MaxJigsawSize {
		return verr(f("jigsaw_size"), "pieces are %d×%d to %d×%d", MinJigsawSize, MinJigsawSize, MaxJigsawSize, MaxJigsawSize)
	}
	return nil
}

// JigsawStart returns participant pid's starting arrangement: a seeded
// Fisher–Yates shuffle of the pieces (never already solved) and, with
// rotation, a quarter-turn count per slot.
func JigsawStart(s *Slide, pid string) (pieces, turns []int) {
	n := s.JigsawSize * s.JigsawSize
	if s.Type != Jigsaw || n < 4 {
		return nil, nil
	}
	g := newRNG(scheduleKey(s, pid, "jigsaw"))
	pieces = make([]int, n)
	for i := range pieces {
		pieces[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := int(g.next() % uint32(i+1))
		pieces[i], pieces[j] = pieces[j], pieces[i]
	}
	solved := true
	for i, p := range pieces {
		solved = solved && p == i
	}
	if solved {
		pieces[0], pieces[1] = pieces[1], pieces[0]
	}
	if s.Rotation {
		turns = make([]int, n)
		for i := range turns {
			turns[i] = int(g.next() % 4)
		}
	}
	return pieces, turns
}

// JigsawPlaced returns the slots (as strings, row by row) whose piece is
// in place and upright.
func JigsawPlaced(s *Slide, a Answer) []string {
	var out []string
	for slot, p := range a.Pieces {
		if p == slot && (len(a.Turns) == 0 || a.Turns[slot] == 0) {
			out = append(out, strconv.Itoa(slot))
		}
	}
	return out
}

func normalizeJigsawAnswer(s *Slide, a Answer) (Answer, error) {
	n := s.JigsawSize * s.JigsawSize
	if len(a.Pieces) != n {
		return Answer{}, verr("pieces", "place all %d pieces", n)
	}
	seen := make([]bool, n)
	for _, p := range a.Pieces {
		if p < 0 || p >= n || seen[p] {
			return Answer{}, verr("pieces", "every piece exactly once")
		}
		seen[p] = true
	}
	out := Answer{Pieces: a.Pieces}
	if s.Rotation {
		if len(a.Turns) != n {
			return Answer{}, verr("turns", "a turn for every piece")
		}
		for _, t := range a.Turns {
			if t < 0 || t > 3 {
				return Answer{}, verr("turns", "0 to 3 quarter turns")
			}
		}
		out.Turns = a.Turns
	} else if len(a.Turns) > 0 {
		return Answer{}, verr("turns", "this jigsaw has no rotation")
	}
	return out, nil
}
