package analytics

// Analytics of the quiz variants and of the NPS, categorise and
// fill-in-the-blanks questions.

import (
	"fmt"
	"math"
	"sort"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// TopBlankWords bounds the answers listed per blank.
const TopBlankWords = 10

// aggregateQuiz counts correct and partly correct answers and the mean
// score of any quiz variant.
func aggregateQuiz(q *Question, sl *model.Slide, resp []store.Response) {
	qz := &Quiz{Kind: sl.QuizKind}
	score := 0
	var nums []float64
	for _, r := range resp {
		switch {
		case model.QuizCorrect(sl, r.Answer):
			qz.Correct++
		case r.Score > 0:
			qz.Partial++
		}
		score += r.Score
		if r.Answer.Number != nil && !math.IsNaN(*r.Answer.Number) {
			nums = append(nums, *r.Answer.Number)
		}
	}
	qz.CorrectShare = pct(qz.Correct, len(resp))
	if len(resp) > 0 {
		qz.MeanScore = round1(float64(score) / float64(len(resp)))
	}
	q.Quiz = qz
	if sl.QuizKind == model.QuizNumber && len(nums) > 0 {
		sum := 0.0
		for _, v := range nums {
			sum += v
		}
		q.Num = &NumberStat{Count: len(nums), Mean: math.Round(sum/float64(len(nums))*100) / 100}
	}
	if sl.QuizKind == model.QuizCategorize {
		q.Sorted = sortedItems(sl, resp)
	}
	if sl.QuizKind == model.QuizPin {
		q.Sorted = areaItems(sl, resp)
	}
}

// areaItems counts, for every correct area of a pin quiz, the pins inside
// it ("area:N", 1-based) and the share of respondents.
func areaItems(sl *model.Slide, resp []store.Response) []Item {
	out := make([]Item, len(sl.Areas))
	for i, a := range sl.Areas {
		n := 0
		for _, r := range resp {
			if len(r.Answer.Pins) == 1 && a.Contains(r.Answer.Pins[0]) {
				n++
			}
		}
		out[i] = Item{ID: fmt.Sprintf("area:%d", i+1), Label: fmt.Sprintf("%d: %s", i+1, model.AreaText(a)), Count: n, Value: pct(n, len(resp)), Correct: true}
	}
	return out
}

// aggregateQuestion handles NPS, categorise and fill-in-the-blanks.
func aggregateQuestion(q *Question, sl *model.Slide, resp []store.Response) {
	switch sl.Type {
	case model.NPS:
		n := &NPSStat{}
		sum, prom, pass, det := 0.0, 0, 0, 0
		for _, r := range resp {
			if r.Answer.Number == nil {
				continue
			}
			v := *r.Answer.Number
			if v < 0 || v > model.NPSMax || math.IsNaN(v) {
				continue
			}
			n.Count++
			sum += v
			switch {
			case v >= 9:
				prom++
			case v >= 7:
				pass++
			default:
				det++
			}
		}
		if n.Count > 0 {
			n.Mean = round1(sum / float64(n.Count))
			n.Promoters, n.Passives, n.Detractors = pct(prom, n.Count), pct(pass, n.Count), pct(det, n.Count)
			n.Score = math.Round(100 * float64(prom-det) / float64(n.Count))
		}
		q.NPS = n
	case model.Categorize:
		q.Sorted = sortedItems(sl, resp)
	case model.FillBlanks:
		n := model.CountBlanks(sl.Cloze)
		for i := 0; i < n; i++ {
			counts := map[string]int{}
			total := 0
			for _, r := range resp {
				if i < len(r.Answer.Blanks) {
					if k := model.BlankKey(r.Answer.Blanks[i]); k != "" {
						counts[k]++
						total++
					}
				}
			}
			var items []Item
			for w, c := range counts {
				items = append(items, Item{ID: fmt.Sprintf("%d:%s", i+1, w), Label: fmt.Sprintf("%d: %s", i+1, w), Count: c, Value: pct(c, total)})
			}
			sort.Slice(items, func(a, b int) bool {
				if items[a].Count != items[b].Count {
					return items[a].Count > items[b].Count
				}
				return items[a].Label < items[b].Label
			})
			if len(items) > TopBlankWords {
				items = items[:TopBlankWords]
			}
			q.Blanks = append(q.Blanks, items...)
		}
	}
}

// sortedItems lists, for every item and category, the share of
// respondents who put the item there. Correct marks the right category of
// a categorisation quiz.
func sortedItems(sl *model.Slide, resp []store.Response) []Item {
	var out []Item
	for _, o := range sl.Options {
		for _, c := range sl.Categories {
			n := 0
			for _, r := range resp {
				if r.Answer.Buckets[o.ID] == c.ID {
					n++
				}
			}
			out = append(out, Item{ID: o.ID + ":" + c.ID, Label: o.Label + " → " + c.Label, Count: n, Value: pct(n, len(resp)), Correct: o.Match == c.ID})
		}
	}
	return out
}

// questionValues flattens the new question types for comparisons.
func questionValues(sl *model.Slide, q *Question, open bool) []Value {
	var out []Value
	switch sl.Type {
	case model.NPS:
		keys := []struct{ key, metric string }{{"nps", MetricScore}, {"nps_mean", MetricMean}, {"promoters", MetricShare}, {"passives", MetricShare}, {"detractors", MetricShare}}
		for _, k := range keys {
			v := Value{Key: k.key, Metric: k.metric}
			if open && q.NPS != nil && q.NPS.Count > 0 {
				x := map[string]float64{"nps": q.NPS.Score, "nps_mean": q.NPS.Mean, "promoters": q.NPS.Promoters, "passives": q.NPS.Passives, "detractors": q.NPS.Detractors}[k.key]
				v.Value = fp(x)
			}
			out = append(out, v)
		}
	case model.Categorize:
		out = append(out, sortedValues(sl, q, open)...)
	case model.FillBlanks:
		if open {
			for _, it := range q.Blanks {
				out = append(out, Value{Key: "blank:" + it.ID, Item: it.Label, Metric: MetricCount, Value: fp(float64(it.Count))})
			}
		}
	case model.Quiz:
		if sl.QuizKind == model.QuizCategorize {
			out = append(out, sortedValues(sl, q, open)...)
		}
		if sl.QuizKind == model.QuizPin {
			for i, a := range sl.Areas {
				id := fmt.Sprintf("area:%d", i+1)
				v := Value{Key: "pin_" + id, Item: fmt.Sprintf("%d: %s", i+1, model.AreaText(a)), Metric: MetricShare}
				if open {
					for _, it := range q.Sorted {
						if it.ID == id {
							v.Value = fp(it.Value)
						}
					}
				}
				out = append(out, v)
			}
		}
		if sl.QuizKind == model.QuizNumber {
			v := Value{Key: "number", Metric: MetricMean}
			if open && q.Num != nil {
				v.Value = fp(q.Num.Mean)
			}
			out = append(out, v)
		}
	}
	return out
}

func sortedValues(sl *model.Slide, q *Question, open bool) []Value {
	var out []Value
	for _, o := range sl.Options {
		for _, c := range sl.Categories {
			v := Value{Key: "sorted:" + o.ID + ":" + c.ID, Item: o.Label + " → " + c.Label, Metric: MetricShare}
			if open {
				for _, it := range q.Sorted {
					if it.ID == o.ID+":"+c.ID {
						v.Value = fp(it.Value)
					}
				}
			}
			out = append(out, v)
		}
	}
	return out
}
