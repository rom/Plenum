package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func (p *participant) respondKeyed(slide, key string, a model.Answer) resp {
	b, _ := json.Marshal(map[string]any{"slide_id": slide, "answer": a})
	return p.raw("POST", "/api/v1/live/"+p.code+"/respond", bytes.NewReader(b),
		map[string]string{"Content-Type": "application/json", idempotencyHeader: key})
}

func (p *participant) askKeyed(text, key string) resp {
	b, _ := json.Marshal(map[string]any{"text": text, "anonymous": true})
	return p.raw("POST", "/api/v1/live/"+p.code+"/questions", bytes.NewReader(b),
		map[string]string{"Content-Type": "application/json", idempotencyHeader: key})
}

func results(t *testing.T, e *env, p *model.Presentation, slide string) *live.Results {
	t.Helper()
	sess, err := e.lm.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	res, err := sess.ResultsFor(slide)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func wordCount(t *testing.T, e *env, p *model.Presentation, slide string) int {
	t.Helper()
	res := results(t, e, p, slide)
	n := 0
	for _, w := range res.Words {
		n += w.Count
	}
	return n
}

func TestIdempotencyKey_LogicReplay(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 1}) // word cloud
	a := e.join(p.Code)

	r := a.respondKeyed("wc", "Abc_def-0123456789", model.Answer{Words: []string{"hello"}})
	if r.code != 200 || r.header.Get(replayedHeader) != "" {
		t.Fatalf("first: %d %s", r.code, r.body)
	}
	var first live.Receipt
	r.json(t, &first)
	// Retry after a lost response: replayed, not counted again.
	r = a.respondKeyed("wc", "Abc_def-0123456789", model.Answer{Words: []string{"hello"}})
	var again live.Receipt
	r.json(t, &again)
	if r.code != 200 || r.header.Get(replayedHeader) != "true" || again != first {
		t.Fatalf("replay: %d %v %s", r.code, r.header, r.body)
	}
	// A different key is a second entry.
	if r := a.respondKeyed("wc", "another-key-000000", model.Answer{Words: []string{"hello"}}); r.code != 200 || r.header.Get(replayedHeader) != "" {
		t.Fatalf("second key: %d %s", r.code, r.body)
	}
	if n := wordCount(t, e, p, "wc"); n != 2 {
		t.Fatalf("want 2 words, got %d", n)
	}
	// No key keeps the old behaviour.
	if r := a.respond("wc", model.Answer{Words: []string{"x"}}); r.code != 200 {
		t.Fatal(r.code)
	}
}

func TestIdempotencyKey_BoundaryFormat(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	ok := []string{strings.Repeat("a", 16), strings.Repeat("Z", 64), "0123456789-_ABCDEFxyz"}
	bad := []string{strings.Repeat("a", 15), strings.Repeat("a", 65), "has space 0123456", "dot.not.allowed.12", "åäöåäöåäöåäöåäöåäö",
		"semi;colon;key;1234", strings.Repeat("a", 16) + "\x00", "' OR 1=1 -- aaaaaaa"}
	for _, k := range ok {
		if r := a.respondKeyed("mc", k, model.Answer{Choices: []string{"a"}}); r.code != 200 {
			t.Errorf("key %q rejected: %d %s", k, r.code, r.body)
		}
	}
	for _, k := range bad {
		req, _ := http.NewRequest("POST", e.ts.URL+"/api/v1/live/"+p.Code+"/respond", strings.NewReader(`{"slide_id":"mc","answer":{"choices":["a"]}}`))
		req.Header.Set(participantHeader, a.token)
		req.Header.Set("Content-Type", "application/json")
		req.Header[idempotencyHeader] = []string{k}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			continue // the client refused to send an invalid header value: fine
		}
		res.Body.Close()
		if res.StatusCode != 400 {
			t.Errorf("key %q accepted: %d", k, res.StatusCode)
		}
	}
	// Two keys in one request are ambiguous.
	req, _ := http.NewRequest("POST", e.ts.URL+"/api/v1/live/"+p.Code+"/respond", strings.NewReader(`{"slide_id":"mc","answer":{"choices":["a"]}}`))
	req.Header.Set(participantHeader, a.token)
	req.Header.Add(idempotencyHeader, strings.Repeat("a", 16))
	req.Header.Add(idempotencyHeader, strings.Repeat("b", 16))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 400 {
		t.Fatalf("two keys: %d", res.StatusCode)
	}
	if r := a.askKeyed("hi", "short"); r.code != 400 || r.errCode() != "invalid" {
		t.Fatalf("ask with bad key: %d %s", r.code, r.body)
	}
}

func TestIdempotencyKey_LogicQuestions(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	r1 := a.askKeyed("Will slides be shared?", "question-key-00001")
	r2 := a.askKeyed("Will slides be shared?", "question-key-00001")
	if r1.code != 201 || r2.code != 201 || r2.header.Get(replayedHeader) != "true" {
		t.Fatalf("%d %d %v", r1.code, r2.code, r2.header)
	}
	var q1, q2 live.QuestionView
	r1.json(t, &q1)
	r2.json(t, &q2)
	if q1.ID != q2.ID {
		t.Fatal("replay returned a different question")
	}
	if r := a.askKeyed("Another?", "question-key-00002"); r.code != 201 {
		t.Fatal(r.code)
	}
	var f live.ParticipantFrame
	a.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &f)
	if len(f.Questions) != 2 {
		t.Fatalf("want 2 questions, got %d", len(f.Questions))
	}
}

func TestIdempotencyKey_ConcurrencyRetries(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 2}) // open text
	a := e.join(p.Code)
	var wg sync.WaitGroup
	codes := make([]int, 16)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = a.respondKeyed("ot", "parallel-retry-key", model.Answer{Text: "once"}).code
		}(i)
	}
	wg.Wait()
	for _, c := range codes {
		if c != 200 {
			t.Fatalf("codes %v", codes)
		}
	}
	res := results(t, e, p, "ot")
	if len(res.Entries) != 1 {
		t.Fatalf("want 1 entry, got %d", len(res.Entries))
	}
}
