package analytics

// Analytics of the exercise types (prediction, before/after, best–worst,
// pairwise, quadrant notes), of two-axis positioning and of the optional
// confidence rating on choice and quiz questions.

import (
	"math"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// Metrics of the exercise figures.
const (
	MetricBeforeMean  = "before_mean"  // before/after: mean before
	MetricAfterMean   = "after_mean"   // before/after: mean after
	MetricBeforeShare = "before_share" // before/after: % choosing an option before
	MetricAfterShare  = "after_share"  // before/after: % choosing an option after
	MetricWinRate     = "win_rate"     // pairwise: % of comparisons won
	MetricXMean       = "x_mean"       // positioning: mean horizontal position (0–100)
	MetricYMean       = "y_mean"       // positioning: mean vertical position (0–100)
	MetricConfident   = "confident"    // % of rated answers given with confidence
)

// exerciseValue describes one figure of an exercise slide; key doubles as
// the Item.ID in Question.Exercise.
type exerciseValue struct{ key, item, metric string }

// exerciseKeys lists the figures of an exercise slide, derived from the
// slide definition only.
func exerciseKeys(sl *model.Slide) []exerciseValue {
	var out []exerciseValue
	switch sl.Type {
	case model.Prediction:
		if sl.Format == model.FormatNumber {
			out = append(out, exerciseValue{"number", "", MetricMean})
			break
		}
		for _, o := range sl.Options {
			out = append(out, exerciseValue{"share:" + o.ID, o.Text(), MetricShare})
		}
		if len(sl.Correct) > 0 {
			out = append(out, exerciseValue{MetricCorrect, "", MetricCorrect})
		}
	case model.BeforeAfter:
		if sl.Format == model.FormatChoice {
			for _, o := range sl.Options {
				out = append(out, exerciseValue{"before:" + o.ID, o.Text(), MetricBeforeShare}, exerciseValue{"after:" + o.ID, o.Text(), MetricAfterShare})
			}
			break
		}
		out = append(out, exerciseValue{"before", "", MetricBeforeMean}, exerciseValue{"after", "", MetricAfterMean})
	case model.BestWorst:
		for _, o := range sl.Options {
			out = append(out, exerciseValue{"bw:" + o.ID, o.Text(), MetricScore})
		}
	case model.Pairwise:
		for _, o := range sl.Options {
			out = append(out, exerciseValue{"win:" + o.ID, o.Text(), MetricWinRate})
		}
	case model.Matrix:
		for _, o := range sl.Options {
			out = append(out, exerciseValue{"x:" + o.ID, o.Text(), MetricXMean}, exerciseValue{"y:" + o.ID, o.Text(), MetricYMean})
		}
	case model.QuadrantNotes:
		for _, c := range sl.Categories {
			out = append(out, exerciseValue{"area:" + c.ID, c.Label, MetricCount})
		}
	}
	if sl.Confidence {
		out = append(out, exerciseValue{MetricConfident, "", MetricConfident})
	}
	return out
}

// aggregateExercise fills q.Exercise (and q.Options / q.Num where the
// figure is an ordinary one) for the exercise types and the confidence
// rating. It reports whether the slide type was handled.
func aggregateExercise(q *Question, sl *model.Slide, resp []store.Response, ent []store.Entry) bool {
	add := func(id, label string, count int, v float64) {
		q.Exercise = append(q.Exercise, Item{ID: id, Label: label, Count: count, Value: v})
	}
	handled := true
	switch sl.Type {
	case model.Prediction:
		if sl.Format == model.FormatNumber {
			q.Num = numberStat(resp, func(a model.Answer) *float64 { return a.Number })
			break
		}
		counts, right, n := map[string]int{}, 0, 0
		for _, r := range resp {
			if len(r.Answer.Choices) == 0 {
				continue
			}
			n++
			for _, c := range r.Answer.Choices {
				counts[c]++
			}
			if len(sl.Correct) > 0 && r.Answer.Choices[0] == sl.Correct[0] {
				right++
			}
		}
		for _, o := range sl.Options {
			q.Options = append(q.Options, Item{ID: o.ID, Label: o.Text(), Count: counts[o.ID], Value: pct(counts[o.ID], n), Correct: containsID(sl.Correct, o.ID)})
		}
		if len(sl.Correct) > 0 {
			add(MetricCorrect, "", right, pct(right, n))
		}
	case model.BeforeAfter:
		for _, ph := range []string{"before", "after"} {
			get := func(a model.Answer) *model.BeforeAfterValue {
				if ph == "before" {
					return a.Before
				}
				return a.After
			}
			if sl.Format == model.FormatChoice {
				counts, n := map[string]int{}, 0
				for _, r := range resp {
					if v := get(r.Answer); v != nil && v.Choice != "" {
						counts[v.Choice]++
						n++
					}
				}
				for _, o := range sl.Options {
					add(ph+":"+o.ID, o.Text(), counts[o.ID], pct(counts[o.ID], n))
				}
				continue
			}
			ns := numberStat(resp, func(a model.Answer) *float64 {
				if v := get(a); v != nil {
					return v.Number
				}
				return nil
			})
			if ns.Count > 0 {
				add(ph, "", ns.Count, ns.Mean)
			}
		}
	case model.BestWorst:
		best, worst, shown := map[string]int{}, map[string]int{}, map[string]int{}
		for _, r := range resp {
			if len(r.Answer.Picks) == 0 {
				continue
			}
			sets := model.BestWorstSets(sl, r.ParticipantID)
			for i, p := range r.Answer.Picks {
				if i < len(sets) {
					for _, id := range sets[i] {
						shown[id]++
					}
				}
				best[p.Best]++
				worst[p.Worst]++
			}
		}
		for _, o := range sl.Options {
			if shown[o.ID] > 0 {
				add("bw:"+o.ID, o.Text(), shown[o.ID], round1(100*float64(best[o.ID]-worst[o.ID])/float64(shown[o.ID])))
			}
		}
	case model.Pairwise:
		wins, games := map[string]int{}, map[string]int{}
		for _, r := range resp {
			for _, p := range r.Answer.Pairs {
				games[p.A]++
				games[p.B]++
				wins[p.Winner]++
			}
		}
		for _, o := range sl.Options {
			if games[o.ID] > 0 {
				add("win:"+o.ID, o.Text(), games[o.ID], pct(wins[o.ID], games[o.ID]))
			}
		}
	case model.Matrix:
		for _, o := range sl.Options {
			var sx, sy float64
			n := 0
			for _, r := range resp {
				if p, ok := r.Answer.Positions[o.ID]; ok {
					sx += p.X
					sy += p.Y
					n++
				}
			}
			if n > 0 {
				add("x:"+o.ID, o.Text(), n, round1(10*sx/float64(n)))
				add("y:"+o.ID, o.Text(), n, round1(10*sy/float64(n)))
			}
		}
	case model.QuadrantNotes:
		counts := map[string]int{}
		for _, e := range ent {
			if e.Status == store.StatusVisible {
				counts[e.Tag]++
			}
		}
		for _, c := range sl.Categories {
			add("area:"+c.ID, c.Label, counts[c.ID], float64(counts[c.ID]))
		}
	default:
		handled = false
	}
	if sl.Confidence {
		rated, sure := 0, 0
		for _, r := range resp {
			if r.Answer.Confidence > 0 {
				rated++
				if r.Answer.Confidence >= model.ConfidentFrom {
					sure++
				}
			}
		}
		if rated > 0 {
			add(MetricConfident, "", rated, pct(sure, rated))
		}
	}
	return handled
}

func numberStat(resp []store.Response, get func(model.Answer) *float64) *NumberStat {
	ns := &NumberStat{}
	sum := 0.0
	for _, r := range resp {
		if v := get(r.Answer); v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) {
			ns.Count++
			sum += *v
		}
	}
	if ns.Count > 0 {
		ns.Mean = math.Round(sum/float64(ns.Count)*100) / 100
	}
	return ns
}

func containsID(list []string, id string) bool {
	for _, x := range list {
		if x == id {
			return true
		}
	}
	return false
}

// exerciseMetricText names the exercise figures in report pages.
var exerciseMetricText = map[string]map[string]string{
	"en": {MetricCorrect: "Predicted correctly %", MetricBeforeMean: "Mean before", MetricAfterMean: "Mean after", MetricBeforeShare: "Before %", MetricAfterShare: "After %",
		MetricScore: "Best − worst (% of times shown)", MetricWinRate: "Win rate %", MetricXMean: "Mean x (0–100)", MetricYMean: "Mean y (0–100)", MetricCount: "Notes", MetricConfident: "Confident %"},
	"sv": {MetricCorrect: "Rätt förutsägelse %", MetricBeforeMean: "Medelvärde före", MetricAfterMean: "Medelvärde efter", MetricBeforeShare: "Före %", MetricAfterShare: "Efter %",
		MetricScore: "Bäst − sämst (% av gånger visad)", MetricWinRate: "Vinstandel %", MetricXMean: "Medel x (0–100)", MetricYMean: "Medel y (0–100)", MetricCount: "Lappar", MetricConfident: "Säkra %"},
	"nb": {MetricCorrect: "Riktig spådd %", MetricBeforeMean: "Gjennomsnitt før", MetricAfterMean: "Gjennomsnitt etter", MetricBeforeShare: "Før %", MetricAfterShare: "Etter %",
		MetricScore: "Best − dårligst (% av gangene vist)", MetricWinRate: "Vinnerandel %", MetricXMean: "Snitt x (0–100)", MetricYMean: "Snitt y (0–100)", MetricCount: "Lapper", MetricConfident: "Sikre %"},
	"da": {MetricCorrect: "Forudsagt rigtigt %", MetricBeforeMean: "Gennemsnit før", MetricAfterMean: "Gennemsnit efter", MetricBeforeShare: "Før %", MetricAfterShare: "Efter %",
		MetricScore: "Bedst − værst (% af gange vist)", MetricWinRate: "Vinderandel %", MetricXMean: "Gns. x (0–100)", MetricYMean: "Gns. y (0–100)", MetricCount: "Sedler", MetricConfident: "Sikre %"},
	"fi": {MetricCorrect: "Ennusti oikein %", MetricBeforeMean: "Keskiarvo ennen", MetricAfterMean: "Keskiarvo jälkeen", MetricBeforeShare: "Ennen %", MetricAfterShare: "Jälkeen %",
		MetricScore: "Paras − huonoin (% näytetyistä)", MetricWinRate: "Voitto-osuus %", MetricXMean: "Keskim. x (0–100)", MetricYMean: "Keskim. y (0–100)", MetricCount: "Laput", MetricConfident: "Varmoja %"},
}

// exerciseRows lists the exercise figures of q as report statistics.
func exerciseRows(sl *model.Slide, q *Question, lang string) [][]string {
	names, ok := exerciseMetricText[lang]
	if !ok {
		names = exerciseMetricText["en"]
	}
	var out [][]string
	for _, k := range exerciseKeys(sl) {
		for _, it := range q.Exercise {
			if it.ID != k.key {
				continue
			}
			label := names[k.metric]
			if k.item != "" {
				label = k.item + " · " + label
			}
			out = append(out, []string{label, f1(it.Value)})
		}
	}
	return out
}

// exerciseValues flattens Question.Exercise (and the prediction figures
// held in Options / Num) into comparison values.
func exerciseValues(sl *model.Slide, q *Question, open bool) []Value {
	var out []Value
	for _, k := range exerciseKeys(sl) {
		v := Value{Key: k.key, Item: k.item, Metric: k.metric}
		if open {
			switch {
			case sl.Type == model.Prediction && k.key == "number":
				if q.Num != nil && q.Num.Count > 0 {
					v.Value = fp(q.Num.Mean)
				}
			case sl.Type == model.Prediction && k.metric == MetricShare:
				for _, it := range q.Options {
					if "share:"+it.ID == k.key {
						v.Value = fp(it.Value)
					}
				}
			default:
				for _, it := range q.Exercise {
					if it.ID == k.key {
						v.Value = fp(it.Value)
					}
				}
			}
		}
		out = append(out, v)
	}
	return out
}
