package export

// The extension point for slide types: a slide type's results become
// report Blocks, and every export format (PDF, PowerPoint, Word, RTF,
// Markdown, SVG, JPEG) renders those blocks. A new slide type registers a
// BlockFunc; a type without one (and without a built-in rendering) falls
// back to genericBlocks, a table of the numbers in its aggregated results.

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// BlockFunc builds the report blocks of one slide from its presenter
// results. Labels are the report's fixed texts and lang its language.
// Texts in blocks must be bounded (use clip-like limits); they are
// escaped by every writer.
type BlockFunc func(sl *model.Slide, r *live.Results, l Labels, lang string) []Block

var (
	blockMu    sync.RWMutex
	blockFuncs = map[model.SlideType]BlockFunc{}
)

// RegisterBlocks sets the report rendering of a slide type; it takes
// precedence over the built-in rendering. Call it from an init function.
func RegisterBlocks(t model.SlideType, f BlockFunc) {
	blockMu.Lock()
	defer blockMu.Unlock()
	if f == nil {
		delete(blockFuncs, t)
		return
	}
	blockFuncs[t] = f
}

func registeredBlocks(t model.SlideType) (BlockFunc, bool) {
	blockMu.RLock()
	defer blockMu.RUnlock()
	f, ok := blockFuncs[t]
	return f, ok
}

// genericSkip are result fields that are never shown by the fallback:
// identifiers, participant texts (they may need moderation) and flags.
var genericSkip = map[string]bool{"slide_id": true, "type": true, "round": true, "entries": true, "moderated": true, "merged": true, "respondents": true}

// genericBlocks renders results of a slide type without a specific
// rendering: numbers become label/value rows, lists of records become
// tables of their text and number fields.
func genericBlocks(r *live.Results) []Block {
	raw, err := json.Marshal(r)
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		if !genericSkip[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	stats := Block{Kind: KindStats}
	var out []Block
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64, string, bool:
			stats.Rows = append(stats.Rows, []string{humanKey(k), scalarText(v)})
		case map[string]any:
			for _, sk := range sortedKeys(v) {
				if s, ok := scalar(v[sk]); ok {
					stats.Rows = append(stats.Rows, []string{humanKey(k) + " · " + humanKey(sk), s})
				}
			}
		case []any:
			if b, ok := recordTable(humanKey(k), v); ok {
				out = append(out, b)
			}
		}
	}
	if len(stats.Rows) > MaxReportRows {
		stats.Rows = stats.Rows[:MaxReportRows]
	}
	if len(stats.Rows) > 0 {
		out = append([]Block{stats}, out...)
	}
	return out
}

// recordTable turns a list of records (or of scalars) into a table.
func recordTable(title string, list []any) (Block, bool) {
	b := Block{Kind: KindTable, Title: title}
	var cols []string
	seen := map[string]bool{}
	for _, it := range list {
		if rec, ok := it.(map[string]any); ok {
			for _, k := range sortedKeys(rec) {
				if _, ok := scalar(rec[k]); ok && !seen[k] && !genericSkip[k] && k != "id" && !strings.HasSuffix(k, "_id") {
					seen[k] = true
					cols = append(cols, k)
				}
			}
		}
	}
	// Put a label-like column first.
	sort.SliceStable(cols, func(i, j int) bool { return labelish(cols[i]) && !labelish(cols[j]) })
	if len(cols) > MaxReportCols {
		cols = cols[:MaxReportCols]
	}
	if len(cols) == 0 {
		b.Head = []string{title}
		for _, it := range list {
			if s, ok := scalar(it); ok {
				b.Rows = append(b.Rows, []string{s})
			}
		}
	} else {
		for _, c := range cols {
			b.Head = append(b.Head, humanKey(c))
		}
		for _, it := range list {
			rec, _ := it.(map[string]any)
			row := make([]string, len(cols))
			for i, c := range cols {
				row[i], _ = scalar(rec[c])
			}
			b.Rows = append(b.Rows, row)
		}
	}
	if len(b.Rows) == 0 {
		return b, false
	}
	if len(b.Rows) > MaxReportRows {
		b.More = len(b.Rows) - MaxReportRows
		b.Rows = b.Rows[:MaxReportRows]
	}
	return b, true
}

func labelish(k string) bool { return k == "label" || k == "text" || k == "name" || k == "nickname" }

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func scalar(v any) (string, bool) {
	switch v.(type) {
	case float64, string, bool:
		return scalarText(v), true
	}
	return "", false
}

func scalarText(v any) string {
	switch x := v.(type) {
	case float64:
		return numText(x)
	case string:
		return clip(x, MaxReportTextRunes)
	case bool:
		if x {
			return "✓"
		}
		return "–"
	}
	return fmt.Sprint(v)
}

// humanKey turns a JSON key into a heading ("max_value" → "Max value").
func humanKey(k string) string {
	k = strings.ReplaceAll(k, "_", " ")
	if k == "" {
		return k
	}
	return strings.ToUpper(k[:1]) + k[1:]
}
