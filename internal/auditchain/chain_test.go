package auditchain

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func chain(n int) []Entry {
	out := make([]Entry, n)
	prev := Genesis
	for i := range out {
		out[i] = Entry{Seq: int64(i + 1), ID: fmt.Sprintf("id%d", i), TS: int64(1000 + i), ActorID: "u1", Actor: "a@example.com",
			Action: "auth.login", TargetType: "user", TargetID: "u1", IP: "127.0.0.1", Outcome: "success", Detail: `{"n":` + fmt.Sprint(i) + `}`}
		Seal(&out[i], prev)
		prev = out[i].Hash
	}
	return out
}

func TestVerify_LogicValidChain(t *testing.T) {
	c := chain(10)
	if b := Verify(c, Genesis); b != nil {
		t.Fatal(b)
	}
	if b := Verify(c[4:], ""); b != nil {
		t.Fatalf("a suffix must verify without an anchor: %v", b)
	}
	if b := Verify(nil, Genesis); b != nil {
		t.Fatal("empty chain")
	}
	if len(Compute(&c[0])) != 64 {
		t.Fatal("hash length")
	}
}

func TestVerify_SecurityTamperDetection(t *testing.T) {
	cases := []struct {
		name   string
		mutate func([]Entry) []Entry
		index  int
	}{
		{"modify detail", func(c []Entry) []Entry { c[3].Detail = `{"n":999}`; return c }, 3},
		{"modify actor", func(c []Entry) []Entry { c[5].Actor = "mallory@example.com"; return c }, 5},
		{"modify and rehash", func(c []Entry) []Entry { c[2].Outcome = "failure"; c[2].Hash = Compute(&c[2]); return c }, 3},
		{"delete row", func(c []Entry) []Entry { return append(c[:4], c[5:]...) }, 4},
		{"reorder rows", func(c []Entry) []Entry { c[6], c[7] = c[7], c[6]; return c }, 6},
		{"insert row", func(c []Entry) []Entry {
			x := c[2]
			x.ID = "forged"
			return append(c[:3], append([]Entry{x}, c[3:]...)...)
		}, 3},
		{"rewrite first", func(c []Entry) []Entry { c[0].PrevHash = strings.Repeat("1", 64); c[0].Hash = Compute(&c[0]); return c }, 0},
		{"renumber", func(c []Entry) []Entry { c[8].Seq = 42; return c }, 8},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := Verify(tc.mutate(chain(10)), Genesis)
			if b == nil || b.Index != tc.index {
				t.Fatalf("want break at %d, got %+v", tc.index, b)
			}
			if !strings.Contains(b.Error(), "broken at entry") {
				t.Fatal(b.Error())
			}
		})
	}
}

func TestCanonical_EncodingUnambiguous(t *testing.T) {
	a := Entry{Seq: 1, Actor: "a:b", Action: "c"}
	b := Entry{Seq: 1, Actor: "a", Action: ":bc"}
	if Compute(&a) == Compute(&b) {
		t.Fatal("field boundaries must be unambiguous")
	}
	u := Entry{Seq: 1, Detail: "åäö 😀\n\x00"}
	if !bytes.Contains(Canonical(&u), []byte("åäö")) {
		t.Fatal("utf-8 kept verbatim")
	}
}

func export(t *testing.T, entries []Entry, key ed25519.PrivateKey) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := NewWriter(&buf, Manifest{GeneratedAt: 1700000000000, GeneratedBy: "admin", Instance: "https://plenum.example"})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if err := w.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	m, err := w.Close(key, Genesis)
	if err != nil {
		t.Fatal(err)
	}
	if m.Count != int64(len(entries)) {
		t.Fatal("count")
	}
	return buf.Bytes()
}

func read(t *testing.T, b []byte) *Export {
	t.Helper()
	ex, err := Read(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return ex
}

func TestExport_SecuritySignature(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	b := export(t, chain(25), key)
	rep := VerifyExport(read(t, b), pub)
	if !rep.OK() || rep.Signature != "valid" || !rep.KeyPinned || rep.Entries != 25 || rep.LastSeq != 25 || rep.KeyID != KeyID(pub) {
		t.Fatalf("%+v", rep)
	}
	// Embedded key: valid but not pinned.
	rep = VerifyExport(read(t, b), nil)
	if !rep.OK() || rep.KeyPinned || rep.Signature != "valid" {
		t.Fatalf("%+v", rep)
	}
	// Wrong pinned key.
	rep = VerifyExport(read(t, b), other)
	if rep.OK() || rep.Signature != "invalid" {
		t.Fatalf("%+v", rep)
	}
	// Re-signed by a forger with their own key: fails against the pinned key.
	_, forger, _ := ed25519.GenerateKey(rand.Reader)
	forged := export(t, chain(25)[:20], forger)
	if rep := VerifyExport(read(t, forged), pub); rep.OK() {
		t.Fatal("forged export accepted with pinned key")
	}
	// Unsigned export.
	rep = VerifyExport(read(t, export(t, chain(3), nil)), pub)
	if !rep.OK() || rep.Signature != "unsigned" {
		t.Fatalf("%+v", rep)
	}
}

// rezip rewrites an export with a transformation of its files.
func rezip(t *testing.T, b []byte, edit func(name string, data []byte) ([]byte, bool)) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, _ := f.Open()
		var data bytes.Buffer
		data.ReadFrom(rc)
		rc.Close()
		nd, keep := edit(f.Name, data.Bytes())
		if !keep {
			continue
		}
		w, _ := zw.Create(f.Name)
		w.Write(nd)
	}
	zw.Close()
	return out.Bytes()
}

func TestExport_SecurityTamperedFile(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	b := export(t, chain(10), key)
	// Truncate the tail: chain stays valid, manifest catches it.
	trunc := rezip(t, b, func(n string, d []byte) ([]byte, bool) {
		if n == EntriesFile {
			lines := bytes.SplitAfter(d, []byte("\n"))
			return bytes.Join(lines[:8], nil), true
		}
		return d, true
	})
	rep := VerifyExport(read(t, trunc), pub)
	if !rep.ChainOK || rep.ManifestOK || rep.OK() || len(rep.Problems) < 2 {
		t.Fatalf("%+v", rep)
	}
	// Modify one line.
	mod := rezip(t, b, func(n string, d []byte) ([]byte, bool) {
		if n == EntriesFile {
			return bytes.Replace(d, []byte(`"id3"`), []byte(`"idX"`), 1), true
		}
		return d, true
	})
	rep = VerifyExport(read(t, mod), pub)
	if rep.ChainOK || rep.Break.Index != 3 {
		t.Fatalf("%+v", rep)
	}
	// Edit the manifest: signature fails.
	man := rezip(t, b, func(n string, d []byte) ([]byte, bool) {
		if n == ManifestFile {
			return bytes.Replace(d, []byte("plenum.example"), []byte("evil.example"), 1), true
		}
		return d, true
	})
	if rep := VerifyExport(read(t, man), pub); rep.Signature != "invalid" || rep.OK() {
		t.Fatalf("%+v", rep)
	}
	// Remove the signature of a signed export.
	nosig := rezip(t, b, func(n string, d []byte) ([]byte, bool) { return d, n != SignatureFile })
	if rep := VerifyExport(read(t, nosig), pub); rep.Signature != "invalid" {
		t.Fatalf("%+v", rep)
	}
	// Wrong format string.
	fmtx := rezip(t, b, func(n string, d []byte) ([]byte, bool) {
		if n == ManifestFile {
			return bytes.Replace(d, []byte(Format), []byte("other"), 1), true
		}
		return d, true
	})
	if rep := VerifyExport(read(t, fmtx), nil); rep.ManifestOK {
		t.Fatal("format not checked")
	}
}

func TestExport_EdgeEmptyAndBareJSONL(t *testing.T) {
	ex := read(t, export(t, nil, nil))
	if ex.Manifest.HeadHash != Genesis || ex.Manifest.Count != 0 {
		t.Fatalf("%+v", ex.Manifest)
	}
	if rep := VerifyExport(ex, nil); !rep.OK() {
		t.Fatalf("%+v", rep)
	}
	var lines bytes.Buffer
	for _, e := range chain(4) {
		b, _ := json.Marshal(e)
		lines.Write(append(b, '\n', '\n'))
	}
	ex = read(t, lines.Bytes())
	rep := VerifyExport(ex, nil)
	if !rep.OK() || rep.HasManifest || rep.Signature != "absent" || rep.Entries != 4 {
		t.Fatalf("%+v", rep)
	}
}

func TestRead_Malformed(t *testing.T) {
	bad := [][]byte{
		[]byte("{not json}\n"),
		[]byte(`{"seq":1,"unknown":true}` + "\n"),
		[]byte("PK\x03\x04garbage"),
		[]byte(strings.Repeat("x", MaxLineBytes+10)),
	}
	for i, b := range bad {
		if _, err := Read(bytes.NewReader(b), int64(len(b))); !errors.Is(err, ErrMalformed) {
			t.Errorf("case %d: %v", i, err)
		}
	}
	good := export(t, chain(2), nil)
	missing := rezip(t, good, func(n string, d []byte) ([]byte, bool) { return d, n != ManifestFile })
	if _, err := Read(bytes.NewReader(missing), int64(len(missing))); !errors.Is(err, ErrMalformed) {
		t.Fatal("missing manifest accepted")
	}
	badMan := rezip(t, good, func(n string, d []byte) ([]byte, bool) {
		if n == ManifestFile {
			return []byte("{"), true
		}
		return d, true
	})
	if _, err := Read(bytes.NewReader(badMan), int64(len(badMan))); !errors.Is(err, ErrMalformed) {
		t.Fatal("bad manifest accepted")
	}
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	badSig := rezip(t, export(t, chain(2), key), func(n string, d []byte) ([]byte, bool) {
		if n == SignatureFile {
			return []byte("!!!"), true
		}
		return d, true
	})
	if _, err := Read(bytes.NewReader(badSig), int64(len(badSig))); !errors.Is(err, ErrMalformed) {
		t.Fatal("bad signature encoding accepted")
	}
	big := rezip(t, good, func(n string, d []byte) ([]byte, bool) {
		if n == ManifestFile {
			return bytes.Repeat([]byte(" "), maxSmallFile+5), true
		}
		return d, true
	})
	if _, err := Read(bytes.NewReader(big), int64(len(big))); !errors.Is(err, ErrMalformed) {
		t.Fatal("oversized manifest accepted")
	}
	badLine := rezip(t, good, func(n string, d []byte) ([]byte, bool) {
		if n == EntriesFile {
			return []byte("nope\n"), true
		}
		return d, true
	})
	if _, err := Read(bytes.NewReader(badLine), int64(len(badLine))); !errors.Is(err, ErrMalformed) {
		t.Fatal("bad entries accepted")
	}
	// Duplicate file names.
	var dup bytes.Buffer
	zw := zip.NewWriter(&dup)
	for i := 0; i < 2; i++ {
		w, _ := zw.Create(ManifestFile)
		w.Write([]byte("{}"))
	}
	zw.Close()
	if _, err := Read(bytes.NewReader(dup.Bytes()), int64(dup.Len())); !errors.Is(err, ErrMalformed) {
		t.Fatal("duplicate files accepted")
	}
}

func TestKeys_Logic(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	k, err := ParsePrivateKey(MarshalPrivateKey(key))
	if err != nil || !k.Equal(key) {
		t.Fatal("pem roundtrip", err)
	}
	k, err = ParsePrivateKey([]byte(base64.StdEncoding.EncodeToString(key.Seed()) + "\n"))
	if err != nil || !k.Equal(key) {
		t.Fatal("seed", err)
	}
	k, err = ParsePrivateKey([]byte(base64.StdEncoding.EncodeToString(key)))
	if err != nil || !k.Equal(key) {
		t.Fatal("64-byte", err)
	}
	p, err := ParsePublicKey(MarshalPublicKey(pub))
	if err != nil || !p.Equal(pub) {
		t.Fatal("pub pem", err)
	}
	p, err = ParsePublicKey([]byte(base64.StdEncoding.EncodeToString(pub)))
	if err != nil || !p.Equal(pub) {
		t.Fatal("pub b64", err)
	}
}

func TestKeys_Malformed(t *testing.T) {
	for _, in := range []string{"", "not base64!", base64.StdEncoding.EncodeToString([]byte("short")),
		"-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"} {
		if _, err := ParsePrivateKey([]byte(in)); err == nil {
			t.Errorf("private %q accepted", in)
		}
		if _, err := ParsePublicKey([]byte(strings.ReplaceAll(in, "PRIVATE", "PUBLIC"))); err == nil {
			t.Errorf("public %q accepted", in)
		}
	}
	// A valid PEM of another algorithm (an X25519 key) is refused.
	rsaLike := "-----BEGIN PRIVATE KEY-----\nMC4CAQAwBQYDK2VuBCIEIOBf0x5f5X6l3e5+Qc0Xb3H3TqJkT3u5KkKt8eR0Z9Vk\n-----END PRIVATE KEY-----\n"
	if _, err := ParsePrivateKey([]byte(rsaLike)); err == nil {
		t.Error("x25519 accepted")
	}
	pubX := "-----BEGIN PUBLIC KEY-----\nMCowBQYDK2VuAyEAB4BjBmZrFwmxUv1n2TKeg0jB4bMsR1xNWHaQ3Z9pGDc=\n-----END PUBLIC KEY-----\n"
	if _, err := ParsePublicKey([]byte(pubX)); err == nil {
		t.Error("x25519 public accepted")
	}
}

func TestLoadKey_Logic(t *testing.T) {
	dir := t.TempDir()
	if k, gen, err := LoadKey("", true); k != nil || gen || err != nil {
		t.Fatal("empty path")
	}
	path := filepath.Join(dir, "sub", "audit.key")
	if _, _, err := LoadKey(path, false); err == nil {
		t.Fatal("missing key without generate")
	}
	k, gen, err := LoadKey(path, true)
	if err != nil || !gen || k == nil {
		t.Fatal(gen, err)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
	pubPEM, _ := os.ReadFile(path + ".pub")
	pub, err := ParsePublicKey(pubPEM)
	if err != nil || !pub.Equal(k.Public()) {
		t.Fatal("pub file")
	}
	k2, gen, err := LoadKey(path, true)
	if err != nil || gen || !k2.Equal(k) {
		t.Fatal("reload", err)
	}
	if _, err := GenerateKeyFile(path); err == nil {
		t.Fatal("overwrote an existing key")
	}
	big := filepath.Join(dir, "big.key")
	os.WriteFile(big, bytes.Repeat([]byte("A"), maxSmallFile+1), 0o600)
	if _, _, err := LoadKey(big, false); !errors.Is(err, ErrBadKey) {
		t.Fatal("oversized key accepted")
	}
	if _, err := GenerateKeyFile("/proc/nope/x.key"); err == nil {
		t.Fatal("unwritable dir")
	}
}
