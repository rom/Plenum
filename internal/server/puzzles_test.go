package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func TestParticipant_PuzzleFlow(t *testing.T) {
	e := newEnv(t)
	o := func(id, l, m string) model.Option { return model.Option{ID: id, Label: l, Match: m} }
	p := e.admin.createPres(&model.Presentation{Title: "Puzzles", Slides: []model.Slide{
		{ID: "cw", Type: model.Crossword, Title: "Capitals", Options: []model.Option{o("no", "Norway", "Oslo"), o("se", "Sweden", "Stockholm")}},
		{ID: "bg", Type: model.Bingo, Title: "Bingo", CardSize: 3, Options: []model.Option{o("a", "A", ""), o("b", "B", ""), o("c", "C", ""),
			o("d", "D", ""), o("e", "E", ""), o("f", "F", ""), o("g", "G", ""), o("h", "H", ""), o("i", "I", "")}},
		{ID: "ws", Type: model.WordSearch, Title: "Find", GridSize: 7, Options: []model.Option{o("w1", "fika", ""), o("w2", "bulle", "")}},
		{ID: "jg", Type: model.Jigsaw, Title: "Boat", Image: "/media/aaaaaaaaaaaaaaaa", ImageAlt: "A boat", JigsawSize: 3, Points: 900},
		{ID: "sd", Type: model.Sudoku, Title: "Sudoku", SudokuSize: 9, Difficulty: model.SudokuHard, SudokuSeed: 7},
		{ID: "ng", Type: model.Nonogram, Title: "Guess", NonoPicture: "cat", NonoCheck: true},
	}})
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	send := func(slide, answer string) resp {
		return a.do("POST", "/api/v1/live/"+p.Code+"/respond", `{"slide_id":"`+slide+`","answer":`+answer+`}`)
	}

	// The crossword's answers stay on the server until the reveal.
	st := a.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	if strings.Contains(string(st.body), "STOCKHOLM") || strings.Contains(strings.ToLower(string(st.body)), "stockholm") {
		t.Fatalf("answers leaked: %s", st.body)
	}
	var rc live.Receipt
	r := send("cw", `{"clues":{"no":" o-s l o ","se":"stokholm"}}`)
	r.json(t, &rc)
	if r.code != 200 || rc.Answer == nil || len(rc.Answer.Solved) != 1 || rc.Answer.Solved[0] != "no" {
		t.Fatalf("receipt %d %s", r.code, r.body)
	}
	if strings.Contains(strings.ToLower(string(r.body)), "stockholm") {
		t.Fatalf("receipt leaked the answer: %s", r.body)
	}
	if r := send("cw", `{"clues":{"xx":"oslo"}}`); r.code != 400 {
		t.Fatalf("unknown clue: %d", r.code)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "puzzle_reveal", Status: "on"}); r.code != 200 {
		t.Fatalf("reveal: %d %s", r.code, r.body)
	}
	st = a.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	if !strings.Contains(string(st.body), "STOCKHOLM") {
		t.Fatalf("revealed grid missing: %s", st.body)
	}
	if r := send("cw", `{"clues":{"se":"stockholm"}}`); r.code != 409 {
		t.Fatalf("answer after the reveal: %d", r.code)
	}

	// Bingo: marks must be on the participant's own card; claims are checked.
	e.admin.control(p.ID, live.Control{Action: "next"})
	card := model.BingoCard(&p.Slides[1], a.id)
	row, _ := json.Marshal(card[:3])
	if r := send("bg", `{"marks":["zz"]}`); r.code != 400 {
		t.Fatalf("mark off the card: %d", r.code)
	}
	r = send("bg", `{"marks":`+string(row)+`,"bingo":true}`)
	rc = live.Receipt{}
	r.json(t, &rc)
	if r.code != 200 || rc.Answer == nil || rc.Answer.Bingo {
		t.Fatalf("claim before calls must be refused: %d %s", r.code, r.body)
	}
	for _, id := range card[:3] {
		if r := e.admin.control(p.ID, live.Control{Action: "bingo_call", Target: id}); r.code != 200 {
			t.Fatalf("call: %d %s", r.code, r.body)
		}
	}
	if r := e.admin.control(p.ID, live.Control{Action: "bingo_call", Target: card[0]}); r.code != 400 {
		t.Fatalf("calling twice: %d", r.code)
	}
	r = send("bg", `{"marks":`+string(row)+`,"bingo":true}`)
	rc = live.Receipt{}
	r.json(t, &rc)
	if !rc.Answer.Bingo {
		t.Fatalf("claim after calls: %s", r.body)
	}
	var res struct {
		Slides []struct {
			Results *live.Results `json:"results"`
		} `json:"slides"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &res)
	if pr := res.Slides[1].Results.Puzzle; pr == nil || pr.Completed != 1 || len(pr.Finishers) != 1 || len(pr.Called) != 3 {
		t.Fatalf("bingo results %+v", res.Slides[1].Results.Puzzle)
	}
	if pr := res.Slides[0].Results.Puzzle; pr == nil || pr.Parts[0].Count != 1 {
		t.Fatalf("crossword results %+v", pr)
	}

	// Word search: the positions stay on the server; finds are checked.
	e.admin.control(p.ID, live.Control{Action: "next"})
	if st := a.do("GET", "/api/v1/live/"+p.Code+"/state", nil); !strings.Contains(string(st.body), `"rows"`) || strings.Contains(string(st.body), `"row2"`) {
		t.Fatalf("word grid: %s", st.body)
	}
	w := p.Slides[2].WordGrid.Words[1]
	r = send("ws", fmt.Sprintf(`{"finds":[{"r":%d,"c":%d,"r2":%d,"c2":%d},{"r":0,"c":0,"r2":0,"c2":1}]}`, w.Row2, w.Col2, w.Row, w.Col))
	rc = live.Receipt{}
	r.json(t, &rc)
	if r.code != 200 || len(rc.Answer.Solved) != 1 || rc.Answer.Solved[0] != "w2" {
		t.Fatalf("find: %d %s", r.code, r.body)
	}
	if r := send("ws", `{"finds":[{"r":9,"c":0,"r2":0,"c2":0}]}`); r.code != 400 {
		t.Fatalf("outside the grid: %d", r.code)
	}

	// Jigsaw: the arrangement must be a permutation; the server decides
	// which pieces are in place and gives points only for a real solve.
	e.admin.control(p.ID, live.Control{Action: "next"})
	if st := a.do("GET", "/api/v1/live/"+p.Code+"/state", nil); !strings.Contains(string(st.body), `"jigsaw_size":3`) || !strings.Contains(string(st.body), `"puzzle_points":900`) {
		t.Fatalf("jigsaw state: %s", st.body)
	}
	if r := send("jg", `{"pieces":[0,0,1,2,3,4,5,6,7]}`); r.code != 400 {
		t.Fatalf("not a permutation: %d", r.code)
	}
	if r := send("jg", `{"pieces":[0,1,2,3,4,5,6,7,8],"turns":[0,0,0,0,0,0,0,0,0]}`); r.code != 400 {
		t.Fatalf("turns without rotation: %d", r.code)
	}
	r = send("jg", `{"pieces":[0,1,2,3,4,5,6,7,8]}`)
	rc = live.Receipt{}
	r.json(t, &rc)
	if r.code != 200 || len(rc.Answer.Solved) != 9 || rc.Answer.DoneAt != 0 {
		t.Fatalf("an instant solve must not count: %d %s", r.code, r.body)
	}

	// Sudoku: the solution stays on the server, and receipts do not say
	// which digits are right.
	e.admin.control(p.ID, live.Control{Action: "next"})
	g := model.GenerateSudoku(9, model.SudokuHard, 7)
	st = a.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	if !strings.Contains(string(st.body), g.Puzzle) || strings.Contains(string(st.body), g.Solution) || strings.Contains(string(st.body), `"solution"`) {
		t.Fatalf("sudoku state: %s", st.body)
	}
	cells := make([]string, 81)
	for i := range cells {
		cells[i] = string(g.Solution[i])
	}
	r = send("sd", `{"cells":[`+strings.Join(cells, ",")+`]}`)
	if r.code != 200 || strings.Contains(string(r.body), `"solved"`) || strings.Contains(string(r.body), `"done_at"`) {
		t.Fatalf("sudoku receipt: %d %s", r.code, r.body)
	}
	if r := send("sd", `{"cells":[1,2,3]}`); r.code != 400 {
		t.Fatalf("short grid: %d", r.code)
	}
	var mine live.MyAnswers
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if sd := mine.Answers["sd"]; len(sd.Cells) != 81 || sd.Solved != nil || mine.Answers["cw"].Solved == nil {
		t.Fatalf("mine: %+v", mine.Answers)
	}

	// Nonogram: phones get the clues only, never the picture or its name.
	e.admin.control(p.ID, live.Control{Action: "next"})
	st = a.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	if !strings.Contains(string(st.body), `"row_clues"`) || strings.Contains(string(st.body), model.NonogramPictures["cat"].Cells) || strings.Contains(string(st.body), `"cat"`) || strings.Contains(string(st.body), "nono_cells") {
		t.Fatalf("nonogram state: %s", st.body)
	}
	r = send("ng", `{"cells":[`+strings.TrimSuffix(strings.Repeat("1,", 100), ",")+`],"check":true}`)
	rc = live.Receipt{}
	r.json(t, &rc)
	if r.code != 200 || rc.Answer.Checks != 1 || len(rc.Answer.WrongRows) == 0 || strings.Contains(string(r.body), `"wrong"`) || rc.Answer.Solved != nil {
		t.Fatalf("nonogram check: %d %s", r.code, r.body)
	}
}
