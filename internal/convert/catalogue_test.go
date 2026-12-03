package convert

import (
	"strings"
	"testing"
)

func TestImportQuestions_CatalogueMeta(t *testing.T) {
	csv := "type,title,options,correct,explanation,tags,difficulty,topic,objective\n" +
		"quiz,Capital?,Oslo | Bergen,Oslo,Since 1814,geo; norden|capitals,Hard,Geography,Know capitals\n" +
		"quiz,Two?,1 | 2,2,,,2,,\n" +
		"quiz,Easy?,1 | 2,2,,,lätt,,\n" +
		"quiz,Bad?,1 | 2,2,,,impossible,,\n"
	res, err := ImportQuestions(FormatCSV, []byte(csv), "t", "en")
	if err != nil {
		t.Fatal(err)
	}
	s := res.Presentation.Slides
	if len(s) != 4 || s[0].Explanation != "Since 1814" {
		t.Fatalf("%+v", s)
	}
	m := res.Meta[s[0].ID]
	if m.Difficulty != 5 || m.Topic != "Geography" || m.Objective != "Know capitals" || strings.Join(m.Tags, ",") != "geo,norden,capitals" {
		t.Fatalf("%+v", m)
	}
	if res.Meta[s[1].ID].Difficulty != 2 || res.Meta[s[2].ID].Difficulty != 1 || res.Meta[s[3].ID].Difficulty != 0 {
		t.Fatalf("%+v", res.Meta)
	}
	if len(res.Warnings) != 1 || res.Warnings[0].Column != "difficulty" {
		t.Fatalf("%+v", res.Warnings)
	}
}
