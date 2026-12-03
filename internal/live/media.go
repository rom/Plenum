package live

// Image choice and slider aggregation, and the presenter-controlled video
// playback of the big screen.

import (
	"math"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// tallySlider summarises slider answers like a number guess, but bins the
// histogram over the slider's whole range (so it lines up with the slider
// axis) and, once the target is shown, adds how close the audience was:
// the mean absolute error and the share of answers within the tolerance.
func tallySlider(s *model.Slide, resp []*store.Response, showTarget bool) *NumberResult {
	nr := tallyNumber(s, resp)
	nr.Bins = rangeBins(s, resp)
	if !showTarget || s.CorrectValue == nil {
		return nr
	}
	target := *s.CorrectValue
	tol := s.SliderTolerance()
	nr.Correct, nr.Tolerance = &target, &tol
	if nr.Count == 0 {
		return nr
	}
	var sumErr float64
	within := 0
	for _, r := range resp {
		if r.Answer.Number == nil || !finiteNum(*r.Answer.Number) {
			continue
		}
		d := math.Abs(*r.Answer.Number - target)
		sumErr += d
		if d <= tol+1e-9 {
			within++
		}
	}
	mae := roundDec(sumErr/float64(nr.Count), decimals(s.Step)+1)
	share := round1(100 * float64(within) / float64(nr.Count))
	nr.MAE, nr.Within = &mae, &share
	return nr
}

func finiteNum(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// rangeBins cuts [MinValue, MaxValue] into bins: one per step when there
// are at most MaxBins+1 positions, otherwise MaxBins equal bins (the last
// one includes MaxValue).
func rangeBins(s *model.Slide, resp []*store.Response) []Bin {
	lo, hi, step := s.MinValue, s.MaxValue, s.Step
	if !(hi > lo) || !(step > 0) {
		return []Bin{}
	}
	var bins []Bin
	var index func(v float64) int
	if positions := math.Round((hi-lo)/step) + 1; positions <= MaxBins+1 {
		bins = make([]Bin, int(positions))
		for i := range bins {
			v := roundDec(math.Min(hi, lo+float64(i)*step), decimals(step))
			bins[i] = Bin{From: v, To: v}
		}
		index = func(v float64) int { return int(math.Round((v - lo) / step)) }
	} else {
		width := (hi - lo) / MaxBins
		bins = make([]Bin, MaxBins)
		for i := range bins {
			bins[i] = Bin{From: cleanNum(lo + float64(i)*width), To: cleanNum(lo + float64(i+1)*width)}
		}
		bins[MaxBins-1].To = hi
		index = func(v float64) int { return int(math.Floor((v - lo) / width)) }
	}
	for _, r := range resp {
		if r.Answer.Number == nil || !finiteNum(*r.Answer.Number) {
			continue
		}
		i := index(*r.Answer.Number)
		bins[min(max(i, 0), len(bins)-1)].Count++
	}
	return bins
}

// optionLabel is the text shown for an option in results: its label, or
// the alt text of an image without a label.
func optionLabel(o model.Option) string {
	if o.Label == "" {
		return o.Alt
	}
	return o.Label
}

// VideoView is the playback state of the current slide's video as sent to
// presenters and big screens. Position is in seconds as of the frame's
// server_time; Seq changes on every jump so screens know when to seek.
type VideoView struct {
	Playing  bool    `json:"playing"`
	Position float64 `json:"position"`
	Seq      int     `json:"seq"`
}

// MaxVideoPosition bounds a seek (24 hours).
const MaxVideoPosition = 86400

// resetVideo stops playback when a slide is entered. Caller holds s.mu.
func (s *Session) resetVideo() {
	s.state.VideoSlide, s.state.VideoPlaying, s.state.VideoPos, s.state.VideoAt = "", false, 0, 0
	if cur := s.current(); cur != nil && cur.Video != nil {
		s.state.VideoSlide = cur.ID
	}
}

// videoPosition is the playback position now. Caller holds s.mu.
func (s *Session) videoPosition() float64 {
	p := s.state.VideoPos
	if s.state.VideoPlaying {
		p += float64(s.m.now().UnixMilli()-s.state.VideoAt) / 1000
	}
	return math.Min(MaxVideoPosition, math.Max(0, p))
}

// videoView describes playback of the current slide's video, or nil.
// Caller holds s.mu.
func (s *Session) videoView() *VideoView {
	cur := s.current()
	if cur == nil || cur.Video == nil || s.state.VideoSlide != cur.ID {
		return nil
	}
	return &VideoView{Playing: s.state.VideoPlaying, Position: math.Round(s.videoPosition()*1000) / 1000, Seq: s.state.VideoSeq}
}

// videoControl plays, pauses or seeks the current slide's video on the big
// screen. Caller holds s.mu.
func (s *Session) videoControl(c Control) error {
	cur := s.current()
	if cur == nil || cur.Video == nil || !s.state.Active {
		return ErrBadAction
	}
	if s.state.VideoSlide != cur.ID {
		s.resetVideo()
	}
	pos := s.videoPosition()
	switch c.Action {
	case "video_play":
		s.state.VideoPlaying = true
	case "video_pause":
		s.state.VideoPlaying = false
	case "video_restart":
		pos = 0
		s.state.VideoSeq++
	default: // video_seek
		if !finiteNum(c.Position) || c.Position < 0 || c.Position > MaxVideoPosition {
			return ErrBadAction
		}
		pos = c.Position
		s.state.VideoSeq++
	}
	s.state.VideoPos, s.state.VideoAt = pos, s.m.now().UnixMilli()
	return nil
}
