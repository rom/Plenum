package moderation

import (
	"bufio"
	"os"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

var def = New(nil, nil)

func TestFilter_Corpus(t *testing.T) {
	f, err := os.Open("testdata/profanity_corpus.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kind, text, ok := strings.Cut(line, "\t")
		if !ok {
			t.Fatalf("bad corpus line %q", line)
		}
		n++
		got := def.Contains(text)
		if (kind == "flag") != got {
			t.Errorf("%s: Contains(%q)=%v", kind, text, got)
		}
	}
	if n < 30 {
		t.Fatalf("corpus too small: %d", n)
	}
}

func TestFilter_AllowList(t *testing.T) {
	if !def.Contains("Dick Smith") {
		t.Fatal("expected default filter to flag Dick")
	}
	f := New(nil, []string{"Dick", ""})
	if f.Contains("Dick Smith") {
		t.Fatal("allow list not applied")
	}
}

func TestFilter_ExtraWords(t *testing.T) {
	f := New([]string{"banana", "grape*", "", "*"}, nil)
	if !f.Contains("I like banana") || !f.Contains("grapefruit") {
		t.Fatal("extra words not applied")
	}
	if f.Contains("bananas are nice") {
		t.Fatal("exact entry should not prefix-match")
	}
}

func TestMask_Logical(t *testing.T) {
	out, ch := def.Mask("what the fuck is this")
	if !ch || out != "what the f*** is this" {
		t.Fatalf("got %q %v", out, ch)
	}
	out, ch = def.Mask("all good here")
	if ch || out != "all good here" {
		t.Fatalf("got %q %v", out, ch)
	}
	out, ch = def.Mask("f u c k off")
	if !ch || out != "f * * * off" {
		t.Fatalf("spaced: %q", out)
	}
	out, ch = def.Mask("jävla")
	if !ch || out != "j****" {
		t.Fatalf("nordic: %q", out)
	}
	if out, ch := def.Mask(""); out != "" || ch {
		t.Fatal("empty")
	}
	// Glued text without separate tokens is masked entirely.
	out, ch = def.Mask("fu ck")
	if !ch || strings.Trim(out, "*") != "" || utf8.RuneCountInString(out) != 5 {
		t.Fatalf("glued: %q", out)
	}
}

func TestMask_Whitespace(t *testing.T) {
	out, _ := def.Mask("  hello \t  world ")
	if out != "hello world" {
		t.Fatalf("%q", out)
	}
}

func TestApply_Modes(t *testing.T) {
	out, rej, mod := def.Apply(ModeBlock, "shit")
	if !rej || out != "" || mod {
		t.Fatal("block")
	}
	out, rej, mod = def.Apply(ModeBlock, "fine")
	if rej || out != "fine" || mod {
		t.Fatal("block clean")
	}
	out, rej, mod = def.Apply(ModeMask, "shit")
	if rej || !mod || out != "s***" {
		t.Fatalf("mask %q", out)
	}
	out, rej, mod = def.Apply(ModeMask, "fine")
	if rej || mod || out != "fine" {
		t.Fatal("mask clean")
	}
	out, rej, mod = def.Apply(ModeOff, "shit")
	if rej || mod || out != "shit" {
		t.Fatal("off")
	}
}

func TestFilter_Encoding(t *testing.T) {
	bypass := []string{
		"sh" + string(rune(0x200B)) + "it",    // zero-width
		string([]rune{0x0455, 'h', 'i', 't'}), // cyrillic dze looks like s? not in fold map
	}
	if !def.Contains(bypass[0]) {
		t.Error("zero-width bypass not caught")
	}
	_ = def.Contains(bypass[1]) // must not panic
	if !def.Contains("fuuuuuuck") || !def.Contains("SHIIIIT") {
		t.Error("stretched words not caught (regression)")
	}
}

func TestFilter_Concurrency(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				def.Mask("fuck this shit")
				def.Contains("hello")
			}
		}()
	}
	wg.Wait()
}

func TestFilter_SizeResource(t *testing.T) {
	big := strings.Repeat("a b ", 20000)
	if def.Contains(big) {
		t.Fatal("false positive on big input")
	}
}

func FuzzMask(f *testing.F) {
	for _, s := range []string{"", "fuck", "f u c k", "hej då", "\xff", "a a a a a"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out, changed := def.Mask(s)
		if !changed {
			return
		}
		if def.Contains(out) && strings.Trim(out, "* ") != "" {
			// masked output keeps the first letter of each token only
			for _, tok := range strings.Fields(out) {
				if utf8.RuneCountInString(tok) > 1 && strings.Trim(tok[1:], "*") != "" && def.bad(tok) {
					t.Fatalf("masked output still offensive: %q -> %q", s, out)
				}
			}
		}
	})
}
