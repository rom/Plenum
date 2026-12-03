package model

import "testing"

func TestNormalizeSettings_BoundaryBreakdownMinGroup(t *testing.T) {
	for v, ok := range map[int]bool{-1: false, 0: true, 7: true, MaxBreakdownMinGroup: true, MaxBreakdownMinGroup + 1: false} {
		s := Settings{BreakdownMinGroup: v}
		if err := NormalizeSettings(&s); (err == nil) != ok {
			t.Errorf("%d: %v", v, err)
		}
	}
}
