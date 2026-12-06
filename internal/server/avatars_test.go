package server

import (
	"testing"

	"github.com/rom/plenum/internal/live"
)

func TestAvatars_Participant(t *testing.T) {
	e := newEnv(t)
	d := quizDeck()
	p := e.admin.createPres(d)
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	set := func(av string) resp {
		return a.do("POST", "/api/v1/live/"+p.Code+"/avatar", map[string]string{"avatar": av})
	}
	if r := set("person-hijab"); r.code != 409 {
		t.Fatalf("avatars off: %d", r.code)
	}
	p.Settings.Avatars = true
	if r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, p); r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	var st live.ParticipantFrame
	a.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &st)
	if !st.Settings.Avatars {
		t.Fatal("public settings")
	}
	var out map[string]string
	r := set("avatar:person-hijab")
	r.json(t, &out)
	if r.code != 200 || out["avatar"] != "person-hijab" {
		t.Fatalf("%d %v", r.code, out)
	}
	if r := set("nope"); r.code != 400 {
		t.Fatal(r.code)
	}
	var mine live.MyAnswers
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if mine.Avatar != "person-hijab" || !mine.AvatarPicked {
		t.Fatalf("%+v", mine)
	}
	if r := e.client().do("POST", "/api/v1/live/"+p.Code+"/avatar", map[string]string{"avatar": "person-hijab"}); r.code != 401 && r.code != 403 {
		t.Fatalf("without a participant token: %d", r.code)
	}
}
