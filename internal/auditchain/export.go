package auditchain

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"strings"
	"time"
)

// Export file names inside the ZIP.
const (
	EntriesFile   = "audit.jsonl"
	ManifestFile  = "manifest.json"
	SignatureFile = "manifest.sig"
	// Format identifies the export layout.
	Format = "plenum-audit-export-v1"
)

// Limits applied when reading an export (the verifier may run on untrusted
// files).
const (
	MaxLineBytes    = 1 << 20
	MaxEntriesBytes = 4 << 30
	maxSmallFile    = 64 << 10
)

// Manifest describes an export. The detached signature covers its exact
// bytes as stored in the ZIP.
type Manifest struct {
	Format        string `json:"format"`
	GeneratedAt   int64  `json:"generated_at"`
	GeneratedBy   string `json:"generated_by,omitempty"`
	Instance      string `json:"instance,omitempty"`
	Count         int64  `json:"count"`
	FirstSeq      int64  `json:"first_seq"`
	LastSeq       int64  `json:"last_seq"`
	AnchorHash    string `json:"anchor_hash"`
	HeadHash      string `json:"head_hash"`
	EntriesSHA256 string `json:"entries_sha256"`
	Signed        bool   `json:"signed"`
	KeyID         string `json:"key_id,omitempty"`
	PublicKey     string `json:"public_key,omitempty"`
}

// KeyID is a short fingerprint of a public key.
func KeyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:8])
}

// Writer streams an export into a ZIP archive.
type Writer struct {
	zw      *zip.Writer
	entries io.Writer
	digest  hash.Hash
	m       Manifest
	first   bool
}

// NewWriter starts an export. m carries the metadata the caller knows
// (generated_by, instance); counts and hashes are filled in as entries are
// added.
func NewWriter(w io.Writer, m Manifest) (*Writer, error) {
	zw := zip.NewWriter(w)
	f, err := zw.CreateHeader(&zip.FileHeader{Name: EntriesFile, Method: zip.Deflate, Modified: time.UnixMilli(m.GeneratedAt).UTC()})
	if err != nil {
		return nil, err
	}
	m.Format = Format
	d := sha256.New()
	return &Writer{zw: zw, entries: io.MultiWriter(f, d), digest: d, m: m, first: true}, nil
}

// Add appends one entry (in seq order).
func (x *Writer) Add(e Entry) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if _, err := x.entries.Write(append(b, '\n')); err != nil {
		return err
	}
	if x.first {
		x.m.FirstSeq, x.m.AnchorHash, x.first = e.Seq, e.PrevHash, false
	}
	x.m.LastSeq, x.m.HeadHash = e.Seq, e.Hash
	x.m.Count++
	return nil
}

// Close writes the manifest and, when key is non-nil, its signature, and
// returns the final manifest. head is the chain head to record when the
// export holds no entries.
func (x *Writer) Close(key ed25519.PrivateKey, head string) (Manifest, error) {
	x.m.EntriesSHA256 = hex.EncodeToString(x.digest.Sum(nil))
	if x.m.Count == 0 {
		x.m.AnchorHash, x.m.HeadHash = head, head
	}
	if key != nil {
		pub := key.Public().(ed25519.PublicKey)
		x.m.Signed, x.m.KeyID, x.m.PublicKey = true, KeyID(pub), base64.StdEncoding.EncodeToString(pub)
	}
	mb, err := json.MarshalIndent(x.m, "", "  ")
	if err != nil {
		return x.m, err
	}
	mb = append(mb, '\n')
	mod := time.UnixMilli(x.m.GeneratedAt).UTC()
	f, err := x.zw.CreateHeader(&zip.FileHeader{Name: ManifestFile, Method: zip.Deflate, Modified: mod})
	if err != nil {
		return x.m, err
	}
	if _, err := f.Write(mb); err != nil {
		return x.m, err
	}
	if key != nil {
		f, err := x.zw.CreateHeader(&zip.FileHeader{Name: SignatureFile, Method: zip.Store, Modified: mod})
		if err != nil {
			return x.m, err
		}
		if _, err := io.WriteString(f, base64.StdEncoding.EncodeToString(ed25519.Sign(key, mb))+"\n"); err != nil {
			return x.m, err
		}
	}
	return x.m, x.zw.Close()
}

// Export is a parsed export file.
type Export struct {
	Entries     []Entry
	Manifest    *Manifest
	ManifestRaw []byte
	Signature   []byte
	// EntriesSHA256 is the digest of the entries file as read.
	EntriesSHA256 string
}

// ErrMalformed marks an unreadable export.
var ErrMalformed = errors.New("malformed audit export")

// Read parses an export: a ZIP produced by Writer, or a bare JSON Lines
// file (chain check only, no manifest or signature).
func Read(r io.ReaderAt, size int64) (*Export, error) {
	head := make([]byte, 4)
	if n, _ := r.ReadAt(head, 0); n == 4 && string(head) == "PK\x03\x04" {
		return readZip(r, size)
	}
	ex := &Export{}
	d := sha256.New()
	entries, err := readLines(io.TeeReader(io.NewSectionReader(r, 0, size), d))
	if err != nil {
		return nil, err
	}
	ex.Entries, ex.EntriesSHA256 = entries, hex.EncodeToString(d.Sum(nil))
	return ex, nil
}

func readZip(r io.ReaderAt, size int64) (*Export, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	ex := &Export{}
	seen := map[string]bool{}
	for _, f := range zr.File {
		if seen[f.Name] {
			return nil, fmt.Errorf("%w: duplicate file %s", ErrMalformed, f.Name)
		}
		seen[f.Name] = true
		switch f.Name {
		case EntriesFile:
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrMalformed, err)
			}
			d := sha256.New()
			ex.Entries, err = readLines(io.TeeReader(io.LimitReader(rc, MaxEntriesBytes), d))
			rc.Close()
			if err != nil {
				return nil, err
			}
			ex.EntriesSHA256 = hex.EncodeToString(d.Sum(nil))
		case ManifestFile:
			if ex.ManifestRaw, err = readSmall(f); err != nil {
				return nil, err
			}
			var m Manifest
			if err := json.Unmarshal(ex.ManifestRaw, &m); err != nil {
				return nil, fmt.Errorf("%w: manifest: %v", ErrMalformed, err)
			}
			ex.Manifest = &m
		case SignatureFile:
			raw, err := readSmall(f)
			if err != nil {
				return nil, err
			}
			if ex.Signature, err = base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw))); err != nil {
				return nil, fmt.Errorf("%w: signature is not base64", ErrMalformed)
			}
		}
	}
	if !seen[EntriesFile] || ex.Manifest == nil {
		return nil, fmt.Errorf("%w: %s and %s are required", ErrMalformed, EntriesFile, ManifestFile)
	}
	return ex, nil
}

func readSmall(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, maxSmallFile+1))
	if err != nil || len(b) > maxSmallFile {
		return nil, fmt.Errorf("%w: %s unreadable or too large", ErrMalformed, f.Name)
	}
	return b, nil
}

func readLines(r io.Reader) ([]Entry, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), MaxLineBytes)
	var out []Entry
	line := 0
	for sc.Scan() {
		line++
		b := bytes.TrimSpace(sc.Bytes())
		if len(b) == 0 {
			continue
		}
		var e Entry
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&e); err != nil {
			return nil, fmt.Errorf("%w: line %d: %v", ErrMalformed, line, err)
		}
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	return out, nil
}

// Report is the outcome of VerifyExport.
type Report struct {
	Entries  int    `json:"entries"`
	FirstSeq int64  `json:"first_seq"`
	LastSeq  int64  `json:"last_seq"`
	Anchor   string `json:"anchor_hash"`
	Head     string `json:"head_hash"`
	// ChainOK is true when every link verifies.
	ChainOK bool   `json:"chain_ok"`
	Break   *Break `json:"break,omitempty"`
	// Manifest checks (zero values for bare JSON Lines input).
	HasManifest bool     `json:"has_manifest"`
	ManifestOK  bool     `json:"manifest_ok"`
	Problems    []string `json:"problems,omitempty"`
	// Signature: "valid", "invalid", "unsigned" or "absent".
	Signature string `json:"signature"`
	// KeyPinned is true when the signature was checked against a key the
	// verifier supplied rather than the one embedded in the manifest.
	KeyPinned bool   `json:"key_pinned"`
	KeyID     string `json:"key_id,omitempty"`
}

// OK reports whether everything that could be checked passed. Check
// KeyPinned as well: a signature checked only against the key embedded in
// the export does not stop someone who rewrote and re-signed it.
func (r *Report) OK() bool {
	if !r.ChainOK {
		return false
	}
	if !r.HasManifest {
		return true
	}
	return r.ManifestOK && (r.Signature == "unsigned" || r.Signature == "valid")
}

// VerifyExport checks the chain, the manifest and the signature. pub may
// be nil, in which case the key embedded in the manifest is used (this only
// proves integrity against accidental damage; pin the key to detect a
// forger who re-signs).
func VerifyExport(ex *Export, pub ed25519.PublicKey) *Report {
	rep := &Report{Entries: len(ex.Entries), Signature: "absent"}
	if n := len(ex.Entries); n > 0 {
		rep.FirstSeq, rep.LastSeq = ex.Entries[0].Seq, ex.Entries[n-1].Seq
		rep.Anchor, rep.Head = ex.Entries[0].PrevHash, ex.Entries[n-1].Hash
	}
	anchor := ""
	if ex.Manifest != nil {
		anchor = ex.Manifest.AnchorHash
	}
	rep.Break = Verify(ex.Entries, anchor)
	rep.ChainOK = rep.Break == nil
	m := ex.Manifest
	if m == nil {
		return rep
	}
	rep.HasManifest = true
	problem := func(s string) { rep.Problems = append(rep.Problems, s) }
	if m.Format != Format {
		problem("unknown format " + m.Format)
	}
	if m.Count != int64(len(ex.Entries)) {
		problem(fmt.Sprintf("manifest counts %d entries, file has %d (truncated or extended)", m.Count, len(ex.Entries)))
	}
	if len(ex.Entries) > 0 && (m.FirstSeq != rep.FirstSeq || m.LastSeq != rep.LastSeq) {
		problem("sequence range differs from the manifest")
	}
	if len(ex.Entries) > 0 && m.HeadHash != rep.Head {
		problem("head hash differs from the manifest")
	}
	if m.EntriesSHA256 != ex.EntriesSHA256 {
		problem("entries file digest differs from the manifest")
	}
	rep.ManifestOK = len(rep.Problems) == 0
	if !m.Signed {
		rep.Signature = "unsigned"
		return rep
	}
	key := pub
	if key != nil {
		rep.KeyPinned = true
	} else if raw, err := base64.StdEncoding.DecodeString(m.PublicKey); err == nil && len(raw) == ed25519.PublicKeySize {
		key = ed25519.PublicKey(raw)
	}
	if key != nil {
		rep.KeyID = KeyID(key)
	}
	if key != nil && len(ex.Signature) == ed25519.SignatureSize && ed25519.Verify(key, ex.ManifestRaw, ex.Signature) {
		rep.Signature = "valid"
	} else {
		rep.Signature = "invalid"
	}
	return rep
}
