package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auditchain"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

// writeExport builds a signed export of a real store and returns its path
// and the public key file.
func writeExport(t *testing.T) (string, string, ed25519.PrivateKey) {
	t.Helper()
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "audit.key")
	if code, out, errs := run("audit", "keygen", "-out", keyFile); code != 0 || !strings.Contains(out, "wrote") {
		t.Fatal(code, out, errs)
	}
	key, _, err := auditchain.LoadKey(keyFile, false)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), "sqlite", "file:"+filepath.Join(dir, "a.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for i := 0; i < 12; i++ {
		st.AppendAudit(context.Background(), &store.AuditEvent{ID: "e" + string(rune('a'+i)), Action: "x"})
	}
	var buf bytes.Buffer
	w, _ := auditchain.NewWriter(&buf, auditchain.Manifest{GeneratedAt: 1})
	if err := st.WalkAudit(context.Background(), 1, 0, w.Add); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Close(key, ""); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "export.zip")
	os.WriteFile(path, buf.Bytes(), 0o600)
	return path, keyFile + ".pub", key
}

func TestAuditVerifyCLI_Logic(t *testing.T) {
	path, pub, key := writeExport(t)
	code, out, errs := run("audit", "verify", path, "-pubkey", pub)
	if code != 0 || !strings.Contains(out, "chain:     OK") || !strings.Contains(out, "signature: OK") || !strings.Contains(out, "result:    OK") {
		t.Fatal(code, out, errs)
	}
	// Flags first, base64 key, embedded key.
	b64 := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	if code, out, _ := run("audit", "verify", "-pubkey="+b64, path); code != 0 || !strings.Contains(out, "signature: OK") {
		t.Fatal(code, out)
	}
	if code, out, _ := run("audit", "verify", path); code != 0 || !strings.Contains(out, "pass -pubkey to pin") {
		t.Fatal(code, out)
	}
	if code, out, _ := run("audit", "verify", path, "-anchor", auditchain.Genesis); code != 0 {
		t.Fatal(code, out)
	}
	if code, out, _ := run("audit", "verify", path, "-anchor", strings.Repeat("a", 64)); code != 1 || !strings.Contains(out, "MISMATCH") {
		t.Fatal(code, out)
	}
}

func TestAuditVerifyCLI_SecurityTamper(t *testing.T) {
	path, pub, _ := writeExport(t)
	raw, _ := os.ReadFile(path)
	zr, _ := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, _ := f.Open()
		d, _ := io.ReadAll(rc)
		rc.Close()
		if f.Name == auditchain.EntriesFile {
			lines := bytes.SplitAfter(d, []byte("\n"))
			lines[4], lines[5] = lines[5], lines[4] // reorder rows 4 and 5
			d = bytes.Join(lines, nil)
		}
		w, _ := zw.Create(f.Name)
		w.Write(d)
	}
	zw.Close()
	bad := filepath.Join(t.TempDir(), "bad.zip")
	os.WriteFile(bad, out.Bytes(), 0o600)
	code, so, _ := run("audit", "verify", bad, "-pubkey", pub)
	if code != 1 || !strings.Contains(so, "BROKEN at entry 4") || !strings.Contains(so, "manifest:  FAILED") {
		t.Fatal(code, so)
	}
	_, key, _ := ed25519.GenerateKey(nil)
	other := filepath.Join(t.TempDir(), "other.pub")
	os.WriteFile(other, auditchain.MarshalPublicKey(key.Public().(ed25519.PublicKey)), 0o600)
	if code, so, _ := run("audit", "verify", path, "-pubkey", other); code != 1 || !strings.Contains(so, "signature: INVALID") {
		t.Fatal(code, so)
	}
}

func TestAuditCLI_Negative(t *testing.T) {
	for _, args := range [][]string{
		{"audit"}, {"audit", "nope"}, {"audit", "verify"}, {"audit", "verify", "/does/not/exist"},
		{"audit", "verify", "a", "b"}, {"audit", "verify", "x", "-pubkey", "not-a-key"}, {"audit", "keygen"},
		{"audit", "verify", "-bogus"}, {"audit", "keygen", "-bogus"},
	} {
		if code, _, _ := run(args...); code == 0 {
			t.Errorf("%v succeeded", args)
		}
	}
	junk := filepath.Join(t.TempDir(), "junk.jsonl")
	os.WriteFile(junk, []byte("not json\n"), 0o600)
	if code, _, _ := run("audit", "verify", junk); code != 1 {
		t.Fatal("junk accepted")
	}
	// Bare JSON Lines and unsigned exports are reported as such.
	path, _, _ := writeExport(t)
	ex, _ := os.ReadFile(path)
	r, _ := auditchain.Read(bytes.NewReader(ex), int64(len(ex)))
	var lines bytes.Buffer
	var unsigned bytes.Buffer
	uw, _ := auditchain.NewWriter(&unsigned, auditchain.Manifest{})
	for _, e := range r.Entries {
		b, _ := json.Marshal(e)
		lines.Write(append(b, '\n'))
		uw.Add(e)
	}
	uw.Close(nil, "")
	bare := filepath.Join(t.TempDir(), "bare.jsonl")
	os.WriteFile(bare, lines.Bytes(), 0o600)
	if code, out, _ := run("audit", "verify", bare); code != 0 || !strings.Contains(out, "manifest:  none") {
		t.Fatal(code, out)
	}
	us := filepath.Join(t.TempDir(), "unsigned.zip")
	os.WriteFile(us, unsigned.Bytes(), 0o600)
	if code, out, _ := run("audit", "verify", us); code != 0 || !strings.Contains(out, "signature: none") {
		t.Fatal(code, out)
	}
	existing := filepath.Join(t.TempDir(), "k")
	os.WriteFile(existing, []byte("x"), 0o600)
	if code, _, _ := run("audit", "keygen", "-out", existing); code == 0 {
		t.Fatal("keygen overwrote a file")
	}
}

func TestBuild_AuditKeyGeneratedAndInvalid(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "keys", "audit.key")
	path, _ := writeConfig(t, "compliance:\n  audit:\n    signing_key_file: "+keyFile+"\n    generate_signing_key: true\n")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	cfg.Logging.Level = "warn"
	rt, err := Build(context.Background(), cfg, "t", &logs)
	if err != nil {
		t.Fatal(err)
	}
	rt.Close()
	if _, err := os.Stat(keyFile + ".pub"); err != nil || !strings.Contains(logs.String(), "generated a new audit signing key") {
		t.Fatal("key not generated", logs.String())
	}
	os.WriteFile(keyFile, []byte("garbage"), 0o600)
	if _, err := Build(context.Background(), cfg, "t", io.Discard); err == nil || !strings.Contains(err.Error(), "signing_key_file") {
		t.Fatal(err)
	}
}
