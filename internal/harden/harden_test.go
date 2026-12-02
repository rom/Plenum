package harden

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseCapEff(t *testing.T) {
	v, err := parseCapEff(strings.NewReader("Name:\tx\nCapInh:\t0000000000000000\nCapEff:\t000001ffffffffff\n"))
	if err != nil || v != 0x1ffffffffff {
		t.Fatalf("%x %v", v, err)
	}
	if _, err := parseCapEff(strings.NewReader("Name: x\n")); err == nil {
		t.Fatal("missing CapEff accepted")
	}
	if _, err := parseCapEff(strings.NewReader("CapEff:\tzz\n")); err == nil {
		t.Fatal("bad hex accepted")
	}
	if _, err := parseCapEff(errReader{}); err == nil {
		t.Fatal("read error swallowed")
	}
	long := "X:" + strings.Repeat("a", 70000) + "\n"
	if _, err := parseCapEff(strings.NewReader(long)); err == nil {
		t.Fatal("oversized line accepted")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestExisting(t *testing.T) {
	dir := t.TempDir()
	got := existing([]string{"", dir, dir + "/", filepath.Join(dir, "missing"), dir, "/"})
	if len(got) != 2 || got[0] != "/" || got[1] != dir {
		t.Fatalf("%v", got)
	}
	wd, _ := os.Getwd()
	if got := existing([]string{"."}); len(got) != 1 || got[0] != wd {
		t.Fatalf("relative: %v", got)
	}
}

func TestHandle(t *testing.T) {
	r := &Report{}
	if err := handle(r, Required, "x", nil); err != nil {
		t.Fatal("nil error")
	}
	if err := handle(r, Off, "x", errors.New("e")); err != nil {
		t.Fatal("off")
	}
	if err := handle(r, BestEffort, "x", errors.New("e")); err != nil || len(r.Warnings) != 1 {
		t.Fatal("best effort")
	}
	if err := handle(r, Required, "x", ErrUnsupported); !errors.Is(err, ErrUnsupported) {
		t.Fatal("required")
	}
}
