// Package harden applies in-process sandboxing after the server has bound
// its listener and opened its database: no_new_privs, dropping all Linux
// capabilities, a Landlock filesystem ruleset and a seccomp deny-list.
//
// Each mechanism can be "off", "best_effort" (log and continue when the
// kernel lacks support) or "required" (refuse to start). On non-Linux
// platforms (macOS development) Apply is a no-op that reports what was
// skipped.
package harden

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Mode of a mechanism.
type Mode string

// Modes.
const (
	Off        Mode = "off"
	BestEffort Mode = "best_effort"
	Required   Mode = "required"
)

// Options select the mechanisms and filesystem policy.
type Options struct {
	NoNewPrivs       bool
	DropCapabilities bool
	Landlock         Mode
	Seccomp          Mode
	ReadOnly         []string
	ReadWrite        []string
}

// Report describes what was applied, for logs and the overview API.
type Report struct {
	Platform         string   `json:"platform"`
	NoNewPrivs       bool     `json:"no_new_privs"`
	CapabilitiesDrop bool     `json:"capabilities_dropped"`
	LandlockABI      int      `json:"landlock_abi"`
	Landlock         bool     `json:"landlock"`
	Seccomp          bool     `json:"seccomp"`
	SeccompDenied    int      `json:"seccomp_denied_syscalls"`
	Warnings         []string `json:"warnings,omitempty"`
}

// DefaultReadOnly are system paths the server may need to read after
// sandboxing: TLS roots for OIDC, DNS resolution and time zones.
var DefaultReadOnly = []string{
	"/etc/ssl", "/etc/pki", "/etc/ca-certificates", "/usr/share/ca-certificates", "/usr/local/share/ca-certificates",
	"/etc/resolv.conf", "/etc/hosts", "/etc/nsswitch.conf", "/etc/gai.conf", "/etc/localtime",
	"/usr/share/zoneinfo", "/etc/mime.types", "/dev/urandom", "/dev/null", "/proc/self",
	"/run/systemd/resolve",
}

// ErrUnsupported is returned when a required mechanism is unavailable.
var ErrUnsupported = errors.New("harden: mechanism not supported on this system")

func (r *Report) warn(format string, a ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, a...))
}

// handle applies the result of one mechanism according to its mode.
func handle(r *Report, mode Mode, name string, err error) error {
	if err == nil || mode == Off {
		return nil
	}
	if mode == Required {
		return fmt.Errorf("harden: %s required but failed: %w", name, err)
	}
	r.warn("%s not applied: %v", name, err)
	return nil
}

// existing returns the cleaned, de-duplicated absolute paths that exist.
func existing(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		if _, err := os.Stat(abs); err != nil {
			continue
		}
		if !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	}
	sort.Strings(out)
	return out
}

// parseCapEff extracts the effective capability mask from /proc/self/status
// content.
func parseCapEff(r io.Reader) (uint64, error) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "CapEff:") {
			return strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(line, "CapEff:")), 16, 64)
		}
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	return 0, errors.New("CapEff not found")
}
