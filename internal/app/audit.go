package app

import (
	"crypto/ed25519"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/rom/plenum/internal/auditchain"
)

// errVerifyFailed makes `plenum audit verify` exit non-zero.
var errVerifyFailed = errors.New("audit export failed verification")

func cmdAudit(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("audit: expected verify or keygen")
	}
	switch args[0] {
	case "verify":
		return cmdAuditVerify(args[1:], stdout, stderr)
	case "keygen":
		return cmdAuditKeygen(args[1:], stdout, stderr)
	}
	return fmt.Errorf("audit: unknown subcommand %q", args[0])
}

// splitArgs lets the file come before or after the flags.
func splitArgs(args []string) (flags, rest []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		rest = append(rest, a)
	}
	return flags, rest
}

func loadPubKey(v string) (ed25519.PublicKey, error) {
	if v == "" {
		return nil, nil
	}
	if b, err := os.ReadFile(v); err == nil { // #nosec G304 -- operator supplied path
		return auditchain.ParsePublicKey(b)
	}
	return auditchain.ParsePublicKey([]byte(v))
}

func cmdAuditVerify(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("audit verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	pubFlag := fs.String("pubkey", "", "public key (PEM file, or base64) the export must be signed with")
	anchor := fs.String("anchor", "", "expected prev_hash of the first entry (a head hash from an earlier export or log checkpoint)")
	fl, rest := splitArgs(args)
	if err := fs.Parse(fl); err != nil {
		return err
	}
	if len(rest) != 1 {
		return errors.New("audit verify: expected exactly one export file")
	}
	pub, err := loadPubKey(*pubFlag)
	if err != nil {
		return fmt.Errorf("audit verify: -pubkey: %w", err)
	}
	f, err := os.Open(rest[0]) // #nosec G304 -- operator supplied path
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	ex, err := auditchain.Read(f, st.Size())
	if err != nil {
		return err
	}
	rep := auditchain.VerifyExport(ex, pub)
	fmt.Fprintf(stdout, "entries:   %d (seq %d..%d)\n", rep.Entries, rep.FirstSeq, rep.LastSeq)
	fmt.Fprintf(stdout, "anchor:    %s\n", rep.Anchor)
	fmt.Fprintf(stdout, "head:      %s\n", rep.Head)
	ok := rep.OK()
	if *anchor != "" && rep.Entries > 0 && rep.Anchor != *anchor {
		fmt.Fprintf(stdout, "anchor:    MISMATCH, expected %s (entries before seq %d are missing or altered)\n", *anchor, rep.FirstSeq)
		ok = false
	}
	if rep.ChainOK {
		fmt.Fprintln(stdout, "chain:     OK")
	} else {
		fmt.Fprintf(stdout, "chain:     BROKEN at entry %d (seq %d): %s\n", rep.Break.Index, rep.Break.Seq, rep.Break.Reason)
	}
	if rep.HasManifest {
		if rep.ManifestOK {
			fmt.Fprintln(stdout, "manifest:  OK")
		} else {
			fmt.Fprintf(stdout, "manifest:  FAILED: %s\n", strings.Join(rep.Problems, "; "))
		}
		switch {
		case rep.Signature == "valid" && rep.KeyPinned:
			fmt.Fprintf(stdout, "signature: OK (key %s)\n", rep.KeyID)
		case rep.Signature == "valid":
			fmt.Fprintf(stdout, "signature: valid for the key embedded in the export (key %s); pass -pubkey to pin the key\n", rep.KeyID)
		case rep.Signature == "unsigned":
			fmt.Fprintln(stdout, "signature: none (the server has no signing key)")
		default:
			fmt.Fprintln(stdout, "signature: INVALID")
		}
	} else {
		fmt.Fprintln(stdout, "manifest:  none (bare JSON Lines; only the chain was checked)")
	}
	if !ok {
		return errVerifyFailed
	}
	fmt.Fprintln(stdout, "result:    OK")
	return nil
}

func cmdAuditKeygen(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("audit keygen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("out", "", "file for the private key (must not exist); the public key goes to FILE.pub")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("audit keygen: -out is required")
	}
	k, err := auditchain.GenerateKeyFile(*out)
	if err != nil {
		return err
	}
	pub := k.Public().(ed25519.PublicKey)
	fmt.Fprintf(stdout, "wrote %s and %s.pub (key %s)\n", *out, *out, auditchain.KeyID(pub))
	return nil
}
