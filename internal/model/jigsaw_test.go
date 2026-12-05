package model

import (
	"fmt"
	"strings"
	"testing"
)

func jigsawSlide(size int, rot bool) Slide {
	return Slide{ID: "fixed", Type: Jigsaw, Title: "Picture", Image: "/media/aaaaaaaaaaaaaaaa", ImageAlt: "A lighthouse", JigsawSize: size, Rotation: rot}
}

func TestJigsawStart(t *testing.T) {
	s := jigsawSlide(3, false)
	p, turns := JigsawStart(&s, "pid")
	// The web app mirrors this shuffle (web/tests/puzzles.test.ts).
	if got := fmt.Sprint(p); got != "[4 2 6 1 0 8 7 3 5]" || turns != nil {
		t.Fatalf("fixed start %s %v", got, turns)
	}
	r := jigsawSlide(3, true)
	p2, turns := JigsawStart(&r, "pid")
	if fmt.Sprint(p2) != fmt.Sprint(p) || len(turns) != 9 || fmt.Sprint(turns) != "[1 1 1 2 1 1 3 2 3]" {
		t.Fatalf("rotation %v %v", p2, turns)
	}
	for size := MinJigsawSize; size <= MaxJigsawSize; size++ {
		s := jigsawSlide(size, false)
		for i := 0; i < 50; i++ {
			pid := fmt.Sprintf("p%d", i)
			a, _ := JigsawStart(&s, pid)
			b, _ := JigsawStart(&s, pid)
			if fmt.Sprint(a) != fmt.Sprint(b) {
				t.Fatal("not deterministic")
			}
			seen := map[int]bool{}
			solved := true
			for slot, x := range a {
				seen[x] = true
				solved = solved && x == slot
			}
			if len(seen) != size*size || solved {
				t.Fatalf("start %v", a)
			}
		}
	}
	if p, _ := JigsawStart(&Slide{Type: Bingo, JigsawSize: 3}, "x"); p != nil {
		t.Fatal("other types")
	}
	// A shuffle that comes out solved is changed (two pieces swapped).
	tiny := Slide{ID: "t", Type: Jigsaw, JigsawSize: 2}
	for i := 0; i < 40; i++ {
		p, _ := JigsawStart(&tiny, fmt.Sprint(i))
		if fmt.Sprint(p) == "[0 1 2 3]" {
			t.Fatal("solved start")
		}
	}
}

func TestJigsawNormalize(t *testing.T) {
	s := jigsawSlide(0, true)
	s.Points, s.SolveShare = 500, 40
	if err := NormalizeSlide(&s, 0); err != nil || s.JigsawSize != DefaultJigsawSize || s.ImageAlt != "A lighthouse" || s.Points != 500 || s.SolveShare != 40 || !s.Rotation {
		t.Fatalf("%v %+v", err, s)
	}
	bad := map[string]func(*Slide){
		"no image":   func(s *Slide) { s.Image = "" },
		"no alt":     func(s *Slide) { s.ImageAlt = " " },
		"too small":  func(s *Slide) { s.JigsawSize = 2 },
		"too large":  func(s *Slide) { s.JigsawSize = 7 },
		"points":     func(s *Slide) { s.Points = MaxPuzzlePoints + 1 },
		"neg points": func(s *Slide) { s.Points = -1 },
	}
	for name, mod := range bad {
		s := jigsawSlide(4, false)
		mod(&s)
		if err := NormalizeSlide(&s, 0); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// Other types drop the jigsaw settings and puzzle points.
	o := Slide{Type: OpenText, Title: "x", JigsawSize: 4, Rotation: true, Points: 100, ImageAlt: "x"}
	if err := NormalizeSlide(&o, 0); err != nil || o.JigsawSize != 0 || o.Rotation || o.Points != 0 || o.ImageAlt != "" {
		t.Fatalf("%v %+v", err, o)
	}
}

func TestJigsawAnswer(t *testing.T) {
	s := jigsawSlide(3, false)
	a, err := NormalizeAnswer(&s, Answer{Pieces: []int{0, 1, 2, 3, 4, 5, 6, 8, 7}, Solved: []string{"0"}, DoneAt: 9})
	if err != nil || len(a.Pieces) != 9 || a.Solved != nil || a.DoneAt != 0 {
		t.Fatalf("%v %+v", err, a)
	}
	if got := strings.Join(JigsawPlaced(&s, a), ","); got != "0,1,2,3,4,5,6" {
		t.Fatalf("placed %s", got)
	}
	r := jigsawSlide(3, true)
	a, err = NormalizeAnswer(&r, Answer{Pieces: []int{0, 1, 2, 3, 4, 5, 6, 7, 8}, Turns: []int{0, 1, 0, 0, 0, 0, 0, 0, 3}})
	if err != nil || strings.Join(JigsawPlaced(&r, a), ",") != "0,2,3,4,5,6,7" {
		t.Fatalf("turns %v %+v", err, JigsawPlaced(&r, a))
	}
	bad := []struct {
		s *Slide
		a Answer
	}{
		{&s, Answer{Pieces: []int{0, 1, 2}}},
		{&s, Answer{Pieces: []int{0, 1, 2, 3, 4, 5, 6, 7, 7}}},
		{&s, Answer{Pieces: []int{0, 1, 2, 3, 4, 5, 6, 7, 9}}},
		{&s, Answer{Pieces: []int{0, 1, 2, 3, 4, 5, 6, 7, 8}, Turns: []int{0}}},
		{&r, Answer{Pieces: []int{0, 1, 2, 3, 4, 5, 6, 7, 8}}},
		{&r, Answer{Pieces: []int{0, 1, 2, 3, 4, 5, 6, 7, 8}, Turns: []int{0, 0, 0, 0, 0, 0, 0, 0, 4}}},
	}
	for _, b := range bad {
		if _, err := NormalizeAnswer(b.s, b.a); err == nil {
			t.Errorf("accepted %+v", b.a)
		}
	}
}
