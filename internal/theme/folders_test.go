package theme

import (
	"strings"
	"testing"
)

func TestFolderColors_Contrast(t *testing.T) {
	for _, th := range All() {
		for _, v := range []Theme{th, Boost(th)} {
			for _, name := range FolderColorNames() {
				c := FolderColorIn(v, name)
				for _, bg := range folderBackgrounds(v) {
					r, err := Contrast(c, bg)
					if err != nil || r < FolderGraphic {
						t.Errorf("%s/%s: %s on %s = %.2f", v.Name, name, c, bg, r)
					}
				}
			}
		}
	}
}

func TestFolderColors_Valid(t *testing.T) {
	if !ValidFolderColor("") || !ValidFolderColor("blue") || ValidFolderColor("Blue") || ValidFolderColor("#ff0000") {
		t.Fatal("ValidFolderColor")
	}
	if len(FolderColorNames()) != 9 {
		t.Fatal("palette size")
	}
	th, _ := Get("light")
	if FolderColorIn(th, "nope") != th.Muted {
		t.Fatal("unknown colour falls back to muted")
	}
	if mixHex("bad", "#000000", 0.5) != "bad" || mixHex("#FFFFFF", "bad", 0.5) != "#FFFFFF" {
		t.Fatal("mixHex errors")
	}
	if got := mixHex("#FFFFFF", "#000000", 0.5); got != "#808080" {
		t.Fatalf("mixHex = %s", got)
	}
	css := CSS()
	for _, n := range FolderColorNames() {
		if !strings.Contains(css, "--folder-"+n+":#") {
			t.Fatalf("CSS lacks --folder-%s", n)
		}
	}
}
