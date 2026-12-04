package model

import "testing"

func TestNormalizeSettings_ProjectorScale(t *testing.T) {
	for in, want := range map[int]int{0: 100, 50: 50, 67: 67, 80: 80, 100: 100, 125: 125, 160: 160, 300: 300} {
		s := Settings{ProjectorScale: in}
		if err := NormalizeSettings(&s); err != nil || s.ProjectorScale != want {
			t.Errorf("%d: got %d, %v", in, s.ProjectorScale, err)
		}
	}
	for _, in := range []int{-1, 49, 301, 1 << 30} {
		s := Settings{ProjectorScale: in}
		err := NormalizeSettings(&s)
		if !IsValidation(err) || err.(*ValidationError).Field != "settings.projector_scale" {
			t.Errorf("%d: %v", in, err)
		}
	}
	s := Settings{ProjectorMode: true}
	if err := NormalizeSettings(&s); err != nil || !s.ProjectorMode {
		t.Fatal("projector mode lost")
	}
}
