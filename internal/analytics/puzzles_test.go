package analytics

import (
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func TestAggregate_Puzzles(t *testing.T) {
	cw := model.Slide{ID: "cw", Type: model.Crossword, Options: []model.Option{{ID: "a", Label: "Clue A"}, {ID: "b", Label: "Clue B"}}}
	q := aggregate(&cw, 1, []store.Response{
		resp("p1", model.Answer{Solved: []string{"a", "b"}, DoneAt: 5}, 0),
		resp("p2", model.Answer{Solved: []string{"a"}}, 0),
	}, nil, 2, 1)
	if len(q.Options) != 2 || q.Options[0].Count != 2 || q.Options[1].Value != 50 || q.Sorted[0].Count != 1 {
		t.Fatalf("crossword %+v %+v", q.Options, q.Sorted)
	}
	bg := model.Slide{ID: "bg", Type: model.Bingo, Options: []model.Option{{ID: "t", Label: "Term"}}}
	q = aggregate(&bg, 2, []store.Response{
		resp("p1", model.Answer{Marks: []string{"t", "pool-1"}, Bingo: true}, 0),
		resp("p2", model.Answer{Marks: []string{"pool-1"}}, 0),
	}, nil, 2, 1)
	if len(q.Options) != 2 || q.Options[1].Label != "pool-1" || q.Options[1].Count != 2 || q.Sorted[0].Count != 1 || q.Sorted[0].Value != 50 {
		t.Fatalf("bingo %+v %+v", q.Options, q.Sorted)
	}
	jg := model.Slide{ID: "jg", Type: model.Jigsaw, JigsawSize: 3}
	q = aggregate(&jg, 3, []store.Response{
		resp("p1", model.Answer{Solved: []string{"0", "4"}, DoneAt: 9}, 0),
		resp("p2", model.Answer{Solved: []string{"4"}}, 0),
	}, nil, 2, 1)
	if len(q.Options) != 9 || q.Options[4].Label != "2,2" || q.Options[4].Count != 2 || q.Options[0].Value != 50 || q.Sorted[0].Count != 1 {
		t.Fatalf("jigsaw %+v %+v", q.Options, q.Sorted)
	}
	sd := model.Slide{ID: "sd", Type: model.Sudoku, Sudoku: &model.SudokuGrid{Size: 4, Puzzle: "1234341221434000", Solution: "1234341221434321"}}
	q = aggregate(&sd, 4, []store.Response{
		resp("p1", model.Answer{Solved: []string{"13", "15"}, DoneAt: 9}, 0),
		resp("p2", model.Answer{Solved: []string{"13"}}, 0),
	}, nil, 2, 1)
	if len(q.Options) != 3 || q.Options[0].Label != "4,2" || q.Options[0].Count != 2 || q.Options[2].Value != 50 || q.Sorted[0].Count != 1 {
		t.Fatalf("sudoku %+v %+v", q.Options, q.Sorted)
	}
	ng := model.Slide{ID: "ng", Type: model.Nonogram, NonoRows: 2, NonoCols: 3, NonoCells: "010110"}
	q = aggregate(&ng, 5, []store.Response{
		resp("p1", model.Answer{Solved: []string{"1", "3"}, DoneAt: 9}, 0),
		resp("p2", model.Answer{Solved: []string{"4"}}, 0),
	}, nil, 2, 1)
	if len(q.Options) != 3 || q.Options[1].Label != "2,1" || q.Options[2].Count != 1 || q.Sorted[0].Count != 1 {
		t.Fatalf("nonogram %+v %+v", q.Options, q.Sorted)
	}
}
