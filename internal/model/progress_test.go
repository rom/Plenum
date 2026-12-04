package model

import (
	"encoding/json"
	"errors"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestProgress_LogicDefaults(t *testing.T) {
	s := Settings{Progress: &ProgressSettings{Enabled: true}}
	if err := NormalizeSettings(&s); err != nil {
		t.Fatal(err)
	}
	p := s.Progress
	if p.Design != "bar" || p.Count != ProgressCountInteractive || p.Position != ProgressTop || p.OnScreen || p.HideCountdown {
		t.Fatalf("defaults: %+v", p)
	}
	if !s.ProgressOn() {
		t.Fatal("on")
	}
	if (&Settings{}).ProgressOn() || (&Settings{Progress: &ProgressSettings{}}).ProgressOn() {
		t.Fatal("off by default")
	}
	// Absent settings stay absent (no meter, nothing in old documents).
	var none Settings
	if err := NormalizeSettings(&none); err != nil || none.Progress != nil {
		t.Fatalf("absent: %v %+v", err, none.Progress)
	}
}

func TestProgress_LogicEveryDesign(t *testing.T) {
	for _, d := range ProgressDesigns {
		for _, c := range []string{ProgressCountInteractive, ProgressCountAll} {
			for _, pos := range []string{ProgressTop, ProgressBottom} {
				s := Settings{Progress: &ProgressSettings{Enabled: true, Design: d, Count: c, Position: pos, OnScreen: true, HideCountdown: true}}
				if err := NormalizeSettings(&s); err != nil {
					t.Errorf("%s/%s/%s: %v", d, c, pos, err)
				}
			}
		}
	}
	if len(ProgressDesigns) < 6 {
		t.Fatal("at least six designs")
	}
}

func TestProgress_SecurityRejectsUnknownValues(t *testing.T) {
	for _, c := range []struct {
		p     ProgressSettings
		field string
	}{
		{ProgressSettings{Design: "<script>"}, "settings.progress.design"},
		{ProgressSettings{Design: "BAR"}, "settings.progress.design"},
		{ProgressSettings{Count: "hidden"}, "settings.progress.count"},
		{ProgressSettings{Position: "left"}, "settings.progress.position"},
		// A switched-off meter is validated too, so nothing odd is stored.
		{ProgressSettings{Enabled: false, Design: "x"}, "settings.progress.design"},
	} {
		p := c.p
		s := Settings{Progress: &p}
		err := NormalizeSettings(&s)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != c.field {
			t.Errorf("%+v: %v", c.p, err)
		}
	}
}

func TestProgress_LogicCountsSlide(t *testing.T) {
	q := &ProgressSettings{Count: ProgressCountInteractive}
	all := &ProgressSettings{Count: ProgressCountAll}
	for _, st := range SlideTypes {
		if q.CountsSlide(st) != st.Interactive() {
			t.Errorf("%s: questions only", st)
		}
		if !all.CountsSlide(st) {
			t.Errorf("%s: all slides", st)
		}
	}
}

func TestProgress_LogicRoundTrip(t *testing.T) {
	in := Settings{Progress: &ProgressSettings{Enabled: true, Design: "ring", Count: "all", Position: "bottom", OnScreen: true, HideCountdown: true}}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out Settings
	if err := json.Unmarshal(b, &out); err != nil || *out.Progress != *in.Progress {
		t.Fatalf("json: %v %+v", err, out.Progress)
	}
	y, err := yaml.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var back Settings
	if err := yaml.Unmarshal(y, &back); err != nil || *back.Progress != *in.Progress {
		t.Fatalf("yaml: %v %+v", err, back.Progress)
	}
}
