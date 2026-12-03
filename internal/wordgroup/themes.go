package wordgroup

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Doc is an open text answer to group into themes.
type Doc struct {
	ID   string
	Text string
}

// Theme is a group of answers that share a keyword. Label is the keyword
// as participants most often wrote it; Keywords adds up to two further
// words common within the theme. IDs lists the answers in input order.
type Theme struct {
	Label    string   `json:"label"`
	Keywords []string `json:"keywords,omitempty"`
	Count    int      `json:"count"`
	IDs      []string `json:"ids"`
}

// Limits for theme detection.
const (
	MaxThemeDocs  = 1000 // answers considered (the first ones given)
	MaxDocRunes   = 2000 // runes per answer considered
	DefaultThemes = 8
)

// stopwords are function words in the five supported languages, folded.
// A theme keyword is never one of them, whichever language the answer is
// in.
var stopwords = func() map[string]bool {
	lists := []string{
		// en
		`the and for are but not you all any can had her was one our out has him his how its may new now old see two way who did get let put say she too use that with have this will your from they know want been good much some time very when come here just like long make many more only over such take than them well were what also into most even back after think there their would about which could other these then because should those where while being does doing done really thing things lot lots yes yeah ok okay maybe more less each both own same nothing something anything everything better best`,
		// sv
		`och att det som för med den har inte var jag ett till kan han hon men ska sig så från vid när mot eller vara om alla mycket hade blev bli efter upp över också kunde nu sedan bara utan under här där vad vill skulle andra hur denna detta dessa dem dig mig oss mer mest någon något några inget ingen man fick får ett vår våra vårt deras hans hennes sina sitt sin samt även kanske ja nej bra bättre bäst`,
		// nb
		`og det som for med den har ikke var jeg til kan han hun men skal seg fra ved når mot eller være alle mye hadde ble bli etter opp over også kunne nå siden bare uten under her der hva vil skulle andre hvordan denne dette disse dem deg meg oss mer mest noen noe ingen fikk får vår våre deres hans hennes sine sitt sin enn kanskje nei bra bedre best`,
		// da
		`og det som for med den har ikke var jeg til kan han hun men skal sig fra ved når mod eller være alle meget havde blev blive efter op over også kunne nu siden bare uden under her der hvad vil skulle andre hvordan denne dette disse dem dig mig os mere mest nogen noget ingen fik får vores deres hans hendes sine sit sin end måske nej godt bedre bedst`,
		// fi
		`ja on ei se että oli ole olla mutta kun niin myös tai jos kuin mitä tämä nämä sen hän he me te minä sinä joka jotka mikä kanssa vielä sitten kaikki jo nyt vain voi koska ovat olen olet olemme olette siis sekä eli tässä siinä kyllä joo hyvä paljon enemmän parempi paras`,
	}
	m := map[string]bool{}
	for _, l := range lists {
		for _, w := range strings.Fields(l) {
			m[Fold(w)] = true
		}
	}
	return m
}()

// tokens splits text into folded words of at least three runes that are
// not stop words or plain numbers. It returns the folded forms and the
// lower-cased surface forms in parallel.
func tokens(text string) (folded, surface []string) {
	if utf8.RuneCountInString(text) > MaxDocRunes {
		text = string([]rune(text)[:MaxDocRunes])
	}
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) && r != '\''
	})
	for _, w := range words {
		w = strings.Trim(w, "'")
		f := Fold(w)
		if utf8.RuneCountInString(f) < 3 || stopwords[f] || strings.IndexFunc(f, unicode.IsLetter) < 0 {
			continue
		}
		folded = append(folded, f)
		surface = append(surface, w)
	}
	return folded, surface
}

// Themes groups answers by shared keywords. A keyword (stemmed, folded)
// becomes a theme when at least two answers that are not yet in a theme
// contain it; the most common keyword wins first (ties alphabetical) and
// takes all its answers. At most max themes are returned (DefaultThemes
// when max <= 0); answers without a theme are left out. The result is
// deterministic and sorted by size, then label.
func Themes(docs []Doc, lang string, max int) []Theme {
	if max <= 0 {
		max = DefaultThemes
	}
	if len(docs) > MaxThemeDocs {
		docs = docs[:MaxThemeDocs]
	}
	type docInfo struct {
		stems map[string]bool
	}
	info := make([]docInfo, len(docs))
	surfaces := map[string]map[string]int{} // stem -> surface -> count
	for i, d := range docs {
		f, s := tokens(d.Text)
		info[i].stems = map[string]bool{}
		for j, w := range f {
			st := Stem(w, lang)
			info[i].stems[st] = true
			if surfaces[st] == nil {
				surfaces[st] = map[string]int{}
			}
			surfaces[st][s[j]]++
		}
	}
	assigned := make([]bool, len(docs))
	var out []Theme
	for len(out) < max {
		df := map[string]int{}
		for i := range docs {
			if assigned[i] {
				continue
			}
			for st := range info[i].stems {
				df[st]++
			}
		}
		best, bestN := "", 1
		for st, n := range df {
			if n > bestN || (n == bestN && n > 1 && st < best) {
				best, bestN = st, n
			}
		}
		if best == "" {
			break
		}
		th := Theme{Label: pickSurface(surfaces[best])}
		co := map[string]int{}
		for i, d := range docs {
			if assigned[i] || !info[i].stems[best] {
				continue
			}
			assigned[i] = true
			th.IDs = append(th.IDs, d.ID)
			for st := range info[i].stems {
				if st != best {
					co[st]++
				}
			}
		}
		th.Count = len(th.IDs)
		th.Keywords = topKeywords(co, surfaces, 2)
		out = append(out, th)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Label < out[j].Label
	})
	return out
}

// pickSurface returns the most common spelling (ties: shortest, then
// alphabetical).
func pickSurface(m map[string]int) string {
	best, bestN := "", 0
	for s, n := range m {
		switch {
		case n > bestN,
			n == bestN && utf8.RuneCountInString(s) < utf8.RuneCountInString(best),
			n == bestN && utf8.RuneCountInString(s) == utf8.RuneCountInString(best) && s < best:
			best, bestN = s, n
		}
	}
	return best
}

// topKeywords returns up to n co-occurring keywords shared by at least two
// answers of a theme.
func topKeywords(co map[string]int, surfaces map[string]map[string]int, n int) []string {
	type kv struct {
		k string
		v int
	}
	var list []kv
	for k, v := range co {
		if v >= 2 {
			list = append(list, kv{k, v})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].k < list[j].k
	})
	var out []string
	for _, x := range list {
		if len(out) == n {
			break
		}
		out = append(out, pickSurface(surfaces[x.k]))
	}
	return out
}
