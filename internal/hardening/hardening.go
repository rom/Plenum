// Package hardening applies in-process OS sandboxing after the server has
// opened its listeners and files: privilege drop, no_new_privs, capability
// clearing, Landlock filesystem restriction and a seccomp-bpf denylist.
//
// On non-Linux platforms (macOS development) every step is a no-op that
// reports "unsupported". Steps are best-effort unless hardening.strict is
// set, in which case any failure aborts startup.
package hardening

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Paths lists filesystem locations the sandboxed process still needs.
type Paths struct {
	ReadOnlyFiles []string // config file, TLS cert/key
	ReadOnlyDirs  []string // CA bundles, zoneinfo, ...
	ReadWriteDirs []string // data dir, SQLite dir, temp dir
}

// Status describes what was applied (exposed via /api/v1/admin/overview).
type Status map[string]any

// DeniedSyscalls are blocked by the seccomp filter (EPERM). Plenum never
// executes programs, loads kernel modules, traces processes or changes
// namespaces, so these are pure attack surface.
var DeniedSyscalls = []string{
	"execve", "execveat", "ptrace", "process_vm_readv", "process_vm_writev",
	"mount", "umount2", "pivot_root", "chroot", "swapon", "swapoff", "reboot",
	"kexec_load", "kexec_file_load", "init_module", "finit_module", "delete_module",
	"bpf", "perf_event_open", "keyctl", "add_key", "request_key", "unshare", "setns",
	"acct", "settimeofday", "clock_settime", "adjtimex", "open_by_handle_at",
	"name_to_handle_at", "userfaultfd", "quotactl", "syslog", "vhangup", "kcmp",
	"sethostname", "setdomainname", "fanotify_init", "setuid", "setgid", "setreuid",
	"setregid", "setresuid", "setresgid", "setgroups", "capset", "personality",
	"iopl", "ioperm", "uselib", "lookup_dcookie",
}

// DefaultPaths returns system paths required for TLS, DNS and time zones.
func DefaultPaths() []string {
	return []string{
		"/etc/ssl", "/etc/pki", "/etc/ca-certificates", "/usr/share/ca-certificates",
		"/usr/local/share/ca-certificates", "/usr/share/zoneinfo", "/etc/localtime",
		"/etc/resolv.conf", "/etc/hosts", "/etc/nsswitch.conf", "/etc/host.conf", "/etc/gai.conf",
		"/etc/services", "/etc/protocols", "/proc/self",
	}
}

// SQLiteDir extracts the directory of a SQLite DSN ("file:path?..." or a plain path).
func SQLiteDir(dsn string) string {
	p := strings.TrimPrefix(dsn, "file:")
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	if p == "" || p == ":memory:" || strings.Contains(dsn, "mode=memory") {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return ""
	}
	return filepath.Dir(abs)
}

// PrepareTempDir makes multipart uploads spill into the data dir, which the
// sandbox can write, instead of /tmp.
func PrepareTempDir(dataDir string) (string, error) {
	t := filepath.Join(dataDir, "tmp")
	if err := os.MkdirAll(t, 0o700); err != nil {
		return "", fmt.Errorf("create temp dir: %w", err)
	}
	if err := os.Setenv("TMPDIR", t); err != nil {
		return "", err
	}
	return t, nil
}

func splitExisting(paths []string) (files, dirs []string) {
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		if fi.IsDir() {
			dirs = append(dirs, p)
		} else {
			files = append(files, p)
		}
	}
	return
}
