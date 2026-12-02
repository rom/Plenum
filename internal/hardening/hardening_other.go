//go:build !linux

package hardening

import (
	"runtime"

	"github.com/rom/plenum/internal/config"
)

// Apply is a no-op outside Linux (macOS development). Production must run on Linux.
func Apply(c config.Hardening, _ Paths) (Status, error) {
	st := Status{"platform": runtime.GOOS + "/" + runtime.GOARCH, "enabled": c.Enabled}
	for _, k := range []string{"privilege_drop", "no_new_privs", "capabilities", "landlock", "seccomp"} {
		st[k] = "unsupported on " + runtime.GOOS
	}
	return st, nil
}
