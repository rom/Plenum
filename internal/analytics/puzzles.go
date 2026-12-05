package analytics

// Analytics of the puzzle types: how many players solved each crossword
// clue or marked each bingo term (Options, Value in percent of the
// players), and how many completed the crossword or won the bingo
// (Sorted, "completed").

import (
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"strconv"
)

func aggregatePuzzle(q *Question, sl *model.Slide, resp []store.Response) {
	counts := map[string]int{}
	labels := map[string]string{}
	var order []string
	for _, o := range sl.Options {
		labels[o.ID] = o.Label
		order = append(order, o.ID)
	}
	for k := 0; k < sl.JigsawSize*sl.JigsawSize && sl.Type == model.Jigsaw; k++ {
		// A jigsaw's parts are its slots, "row,column" from 1.
		id := strconv.Itoa(k)
		labels[id] = strconv.Itoa(k/sl.JigsawSize+1) + "," + strconv.Itoa(k%sl.JigsawSize+1)
		order = append(order, id)
	}
	if g := sl.Sudoku; g != nil && sl.Type == model.Sudoku {
		// A sudoku's parts are its empty cells, "row,column" from 1.
		for k := 0; k < len(g.Puzzle); k++ {
			if g.Puzzle[k] == '0' {
				id := strconv.Itoa(k)
				labels[id] = strconv.Itoa(k/g.Size+1) + "," + strconv.Itoa(k%g.Size+1)
				order = append(order, id)
			}
		}
	}
	if sl.Type == model.Nonogram {
		// A nonogram's parts are its filled cells, "row,column" from 1.
		for k := 0; k < len(sl.NonoCells) && sl.NonoCols > 0; k++ {
			if sl.NonoCells[k] == '1' {
				id := strconv.Itoa(k)
				labels[id] = strconv.Itoa(k/sl.NonoCols+1) + "," + strconv.Itoa(k%sl.NonoCols+1)
				order = append(order, id)
			}
		}
	}
	done := 0
	for _, r := range resp {
		ids := r.Answer.Solved
		if sl.Type == model.Bingo {
			ids = r.Answer.Marks
			if r.Answer.Bingo {
				done++
			}
		} else if r.Answer.DoneAt > 0 {
			done++
		}
		for _, id := range ids {
			if _, ok := labels[id]; !ok {
				// A term from an answer pool: listed after the slide's own.
				labels[id] = id
				order = append(order, id)
			}
			counts[id]++
		}
	}
	for _, id := range order {
		q.Options = append(q.Options, Item{ID: id, Label: labels[id], Count: counts[id], Value: pct(counts[id], len(resp)), Correct: sl.Type != model.Bingo})
	}
	q.Sorted = append(q.Sorted, Item{ID: "completed", Label: "completed", Count: done, Value: pct(done, len(resp))})
}
