package webui

import (
	"io/fs"
	"testing"
)

func TestFS_ServesIndex(t *testing.T) {
	f := FS()
	if f == nil {
		t.Fatal("embedded UI missing: run `make web`")
	}
	b, err := fs.ReadFile(f, "index.html")
	if err != nil || len(b) == 0 {
		t.Fatalf("index.html: %v", err)
	}
}
