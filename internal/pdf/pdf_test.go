package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// CheckStructure verifies the header, that every xref entry points at its
// object, the trailer and startxref. It returns the number of objects.
func checkStructure(t *testing.T, b []byte) int {
	t.Helper()
	if !bytes.HasPrefix(b, []byte("%PDF-1.4\n")) || !bytes.HasSuffix(b, []byte("%%EOF\n")) {
		t.Fatal("bad header/trailer")
	}
	m := regexp.MustCompile(`startxref\n(\d+)\n%%EOF\n$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no startxref")
	}
	xref, _ := strconv.Atoi(string(m[1]))
	if !bytes.HasPrefix(b[xref:], []byte("xref\n0 ")) {
		t.Fatalf("startxref %d does not point at xref", xref)
	}
	lines := strings.Split(string(b[xref:]), "\n")
	var n int
	fmt.Sscanf(lines[1], "0 %d", &n)
	if lines[2] != "0000000000 65535 f " {
		t.Fatalf("free entry %q", lines[2])
	}
	for i := 1; i < n; i++ {
		e := lines[2+i]
		if len(e) != 19 || !strings.HasSuffix(e, " 00000 n ") {
			t.Fatalf("xref entry %d: %q", i, e)
		}
		off, _ := strconv.Atoi(e[:10])
		want := fmt.Sprintf("%d 0 obj\n", i)
		if !bytes.HasPrefix(b[off:], []byte(want)) {
			t.Fatalf("object %d not at offset %d", i, off)
		}
	}
	if !strings.Contains(string(b[xref:]), fmt.Sprintf("/Size %d /Root 1 0 R", n)) {
		t.Fatal("trailer size")
	}
	// Every stream's /Length matches its data.
	re := regexp.MustCompile(`/Length (\d+) >>\nstream\n`)
	for _, loc := range re.FindAllSubmatchIndex(b, -1) {
		l, _ := strconv.Atoi(string(b[loc[2]:loc[3]]))
		if !bytes.HasPrefix(b[loc[1]+l:], []byte("\nendstream")) {
			t.Fatalf("stream length %d wrong at %d", l, loc[0])
		}
	}
	return n - 1
}

func pdfinfo(t *testing.T, b []byte) string {
	t.Helper()
	bin, err := exec.LookPath("pdfinfo")
	if err != nil {
		t.Log("pdfinfo not installed; skipping external check")
		return ""
	}
	f := filepath.Join(t.TempDir(), "x.pdf")
	os.WriteFile(f, b, 0o600)
	out, err := exec.Command(bin, f).CombinedOutput()
	if err != nil || strings.Contains(string(out), "Syntax Error") {
		t.Fatalf("pdfinfo: %v\n%s", err, out)
	}
	return string(out)
}

func contents(t *testing.T, b []byte) string {
	t.Helper()
	var all strings.Builder
	re := regexp.MustCompile(`/Filter /FlateDecode /Length (\d+) >>\nstream\n`)
	for _, loc := range re.FindAllSubmatchIndex(b, -1) {
		l, _ := strconv.Atoi(string(b[loc[2]:loc[3]]))
		z, err := zlib.NewReader(bytes.NewReader(b[loc[1] : loc[1]+l]))
		if err != nil {
			t.Fatal(err)
		}
		d, _ := io.ReadAll(z)
		all.Write(d)
	}
	return all.String()
}

func TestDoc_Structure(t *testing.T) {
	d := New(A4LandscapeW, A4LandscapeH)
	d.Title = "Årsmöte – résumé ✓"
	d.Author = "Plenum"
	d.Created = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	p := d.AddPage()
	p.FillRect(10, 10, 100, 50, Hex("#4B4BE0"))
	p.FillRect(10, 10, 0, 50, Hex("#000000")) // ignored
	p.StrokeRect(10, 10, 100, 50, 1, Color{})
	p.Line(0, 0, 100, 100, 0.5, Hex("#FF0000"))
	p.Circle(50, 50, 5, Hex("#00FF00"))
	p.Text(20, 40, Regular, 12, Color{}, "Smörgåsbord å ä ö æ ø Æ Ø Å — (paren) \\ back")
	p.Text(20, 60, Bold, 14, Color{}, "")
	d.AddPage().Text(10, 10, Bold, 10, Color{}, "Page 2 €")
	var buf bytes.Buffer
	if _, err := d.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	if n := checkStructure(t, b); n != 9 { // catalog, pages, 2 fonts, 2×(page+content), info
		t.Fatalf("objects %d", n)
	}
	c := contents(t, b)
	for _, want := range []string{"/F1 12 Tf", "/F2 10 Tf", `\(paren\) \\ back`, "Sm\\366rg\\345sbord", "\\346 \\370 \\306 \\330 \\305", "\\200", " re f", " re S", " l S", " c f"} {
		if !strings.Contains(c, want) {
			t.Errorf("content missing %q", want)
		}
	}
	if strings.Contains(c, "0 50 re f\n0 0 0 rg") {
		t.Error("zero-width rect drawn")
	}
	if !bytes.Contains(b, []byte("/Title <FEFF00C5")) || !bytes.Contains(b, []byte("/Author (Plenum)")) || !bytes.Contains(b, []byte("D:20260102030405Z")) {
		t.Errorf("info dict: %s", b[bytes.LastIndex(b, []byte("/Producer")):])
	}
	out := pdfinfo(t, b)
	if out != "" && (!regexp.MustCompile(`Pages:\s+2\n`).MatchString(out) || !strings.Contains(out, "Årsmöte")) {
		t.Fatalf("pdfinfo: %s", out)
	}
}

func TestDoc_EmptyAndLimits(t *testing.T) {
	var buf bytes.Buffer
	d := New(100, 100)
	if _, err := d.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	checkStructure(t, buf.Bytes())
	pdfinfo(t, buf.Bytes())
	d = New(10, 10)
	for i := 0; i < MaxPages+5; i++ {
		d.AddPage().Text(1, 1, Regular, 1, Color{}, "x")
	}
	if d.Pages() != MaxPages {
		t.Fatal(d.Pages())
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestDoc_WriteError(t *testing.T) {
	if _, err := New(10, 10).WriteTo(failWriter{}); err == nil {
		t.Fatal("error not reported")
	}
}

func TestEncode(t *testing.T) {
	cases := map[string]string{
		"abc":         "abc",
		"åäöÅÄÖæøÆØ":  "\xe5\xe4\xf6\xc5\xc4\xd6\xe6\xf8\xc6\xd8",
		"šžŠŽ€–—…":    "\x9a\x9e\x8a\x8e\x80\x96\x97\x85",
		"😀日":          "??",
		"a\tb\nc\x00": "a b c ",
		"\u0085":      " ",
		"−5":          "-5",
		"a b":         "a b",
	}
	for in, want := range cases {
		if got := string(Encode(in)); got != want {
			t.Errorf("Encode(%q)=%q want %q", in, got, want)
		}
	}
}

func TestHexAndNum(t *testing.T) {
	if c := Hex("#FF8000"); c.R != 1 || c.G < 0.5 || c.G > 0.51 || c.B != 0 {
		t.Fatal(c)
	}
	for _, bad := range []string{"", "FF8000", "#GG0000", "#12345"} {
		if Hex(bad) != (Color{}) {
			t.Error(bad)
		}
	}
	nan := 0.0
	nan = nan / nan
	for in, want := range map[float64]string{0: "0", 1.5: "1.5", -0.001: "0", 2.004: "2", 1e9: "0", nan: "0", 12.345: "12.35"} {
		if got := num(in); got != want {
			t.Errorf("num(%v)=%s want %s", in, got, want)
		}
	}
}

func TestTextMetrics(t *testing.T) {
	if w := TextWidth(Regular, 10, "Hello"); w < 22 || w > 24 { // Helvetica: 722+556+222+222+556 = 2278
		t.Fatal(w)
	}
	if TextWidth(Bold, 10, "Hello") <= TextWidth(Regular, 10, "Hello") {
		t.Fatal("bold must be wider")
	}
	if got := Fit(Regular, 10, "Hello world", 1000); got != "Hello world" {
		t.Fatal(got)
	}
	if got := Fit(Regular, 10, "Hello world", 30); !strings.HasSuffix(got, "…") || TextWidth(Regular, 10, got) > 30 {
		t.Fatal(got)
	}
	if got := Fit(Regular, 10, "Hello", 1); got != "" {
		t.Fatal(got)
	}
	lines := Wrap(Regular, 10, "The quick brown fox jumps over the lazy dog", 80, 0)
	if len(lines) < 3 {
		t.Fatal(lines)
	}
	for _, l := range lines {
		if TextWidth(Regular, 10, l) > 80 {
			t.Fatalf("line too wide: %q", l)
		}
	}
	long := Wrap(Regular, 10, strings.Repeat("W", 100), 50, 0)
	if len(long) < 10 {
		t.Fatal(long)
	}
	cut := Wrap(Regular, 10, strings.Repeat("word ", 100), 60, 3)
	if len(cut) != 3 || !strings.HasSuffix(cut[2], "…") {
		t.Fatal(cut)
	}
	if got := Wrap(Regular, 10, "a\n\nb", 100, 0); len(got) != 2 {
		t.Fatalf("%q", got)
	}
	if got := Wrap(Regular, 10, "", 100, 0); len(got) != 1 || got[0] != "" {
		t.Fatalf("%q", got)
	}
}

func encodePNG(t *testing.T, img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestImages(t *testing.T) {
	d := New(200, 200)
	opaque := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for i := range opaque.Pix {
		opaque.Pix[i] = 0xFF
	}
	trans := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	trans.Set(0, 0, color.NRGBA{255, 0, 0, 128})
	var jp, jg bytes.Buffer
	jpeg.Encode(&jp, opaque, nil)
	jpeg.Encode(&jg, image.NewGray(image.Rect(0, 0, 5, 5)), nil)
	p := d.AddPage()
	for _, data := range [][]byte{encodePNG(t, opaque), encodePNG(t, trans), jp.Bytes(), jg.Bytes()} {
		img, err := d.AddImage(data)
		if err != nil {
			t.Fatal(err)
		}
		p.DrawImage(img, 10, 10, 50, 50)
	}
	p.DrawImage(nil, 0, 0, 10, 10)
	if w, h, ok := ImageSize(jp.Bytes()); !ok || w != 4 || h != 3 {
		t.Fatal(w, h)
	}
	var buf bytes.Buffer
	d.WriteTo(&buf)
	b := buf.Bytes()
	if n := checkStructure(t, b); n != 1+1+2+2+5+1 {
		t.Fatalf("objects %d", n)
	}
	for _, want := range []string{"/Im1 ", "/Im4 ", "/SMask", "/DCTDecode", "/DeviceGray", "/Width 4 /Height 3"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("missing %q", want)
		}
	}
	pdfinfo(t, b)
	// Rejected input.
	big := image.NewGray(image.Rect(0, 0, 1, 1))
	for _, bad := range [][]byte{nil, []byte("GIF89a"), []byte("\xFF\xD8garbage"), []byte("\x89PNG\r\n\x1a\ngarbage"), pngHeader(5000, 5000), encodePNG(t, big)[:30]} {
		if _, err := d.AddImage(bad); !errors.Is(err, ErrImage) {
			t.Errorf("accepted bad image %q", bad[:min(len(bad), 10)])
		}
	}
	if _, _, ok := ImageSize([]byte("x")); ok {
		t.Fatal("ImageSize accepted garbage")
	}
}

// pngHeader returns a PNG whose header claims a huge size.
func pngHeader(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1)))
	data := b.Bytes()
	// IHDR width/height at offsets 16..23 (CRC is not checked by DecodeConfig).
	data[16], data[17], data[18], data[19] = byte(w>>24), byte(w>>16), byte(w>>8), byte(w)
	data[20], data[21], data[22], data[23] = byte(h>>24), byte(h>>16), byte(h>>8), byte(h)
	return data
}
