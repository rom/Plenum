//go:build linux

package hardening

import (
	"errors"
	"fmt"
	"os/user"
	"runtime"
	"strconv"
	"syscall"

	seccomp "github.com/elastic/go-seccomp-bpf"
	"github.com/landlock-lsm/go-landlock/landlock"
	"golang.org/x/sys/unix"

	"github.com/rom/plenum/internal/config"
)

// Apply sandboxes the current process. Call it after listeners and the
// database are open and before serving requests.
func Apply(c config.Hardening, p Paths) (Status, error) {
	st := Status{"platform": runtime.GOOS + "/" + runtime.GOARCH, "enabled": c.Enabled}
	if !c.Enabled {
		return st, nil
	}
	var errs []error
	step := func(name string, enabled bool, fn func() (any, error)) {
		if !enabled {
			st[name] = "disabled"
			return
		}
		v, err := fn()
		if err != nil {
			st[name] = "failed: " + err.Error()
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			return
		}
		st[name] = v
	}
	// 1. Drop root privileges (only when started as root with run_as_user).
	step("privilege_drop", c.RunAsUser != "", func() (any, error) { return dropPrivileges(c.RunAsUser, c.RunAsGroup) })
	// 2. no_new_privs: setuid binaries and file caps can never elevate us.
	step("no_new_privs", c.NoNewPrivs, func() (any, error) {
		return "applied", unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	})
	// 3. Clear all capabilities on every thread.
	step("capabilities", c.DropCaps, func() (any, error) { return dropCapabilities() })
	// 4. Landlock: restrict the filesystem to what we need.
	step("landlock", c.Landlock, func() (any, error) { return applyLandlock(p) })
	// 5. seccomp denylist (last: it blocks setuid/capset used above).
	step("seccomp", c.Seccomp, func() (any, error) { return applySeccomp() })
	if c.StrictFailure && len(errs) > 0 {
		return st, errors.Join(errs...)
	}
	return st, nil
}

func dropPrivileges(userName, groupName string) (any, error) {
	if syscall.Getuid() != 0 {
		return "skipped (not root)", nil
	}
	u, err := user.Lookup(userName)
	if err != nil {
		return nil, err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	if groupName != "" {
		g, err := user.LookupGroup(groupName)
		if err != nil {
			return nil, err
		}
		gid, _ = strconv.Atoi(g.Gid)
	}
	if uid == 0 {
		return nil, errors.New("run_as_user must not be root")
	}
	// Go ≥1.16 applies these to all threads.
	if err := syscall.Setgroups([]int{gid}); err != nil {
		return nil, err
	}
	if err := syscall.Setgid(gid); err != nil {
		return nil, err
	}
	if err := syscall.Setuid(uid); err != nil {
		return nil, err
	}
	if syscall.Setuid(0) == nil {
		return nil, errors.New("privilege drop is reversible; refusing to continue")
	}
	return fmt.Sprintf("uid=%d gid=%d", uid, gid), nil
}

func dropCapabilities() (any, error) {
	// Drop the bounding set first (needs CAP_SETPCAP; ignore EPERM).
	for c := 0; c <= unix.CAP_LAST_CAP; c++ {
		_ = unix.Prctl(unix.PR_CAPBSET_DROP, uintptr(c), 0, 0, 0)
	}
	_ = unix.Prctl(unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0, 0, 0)
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	// Apply on all OS threads so no thread keeps capabilities.
	_, _, errno := syscall.AllThreadsSyscall(unix.SYS_CAPSET, uintptrOf(&hdr), uintptrOf(&data[0]), 0)
	if errno != 0 {
		if errno == syscall.ENOTSUP {
			// cgo binaries cannot use AllThreadsSyscall; fall back to this thread.
			if err := unix.Capset(&hdr, &data[0]); err != nil {
				return nil, err
			}
			return "cleared (current thread)", nil
		}
		return nil, errno
	}
	return "cleared", nil
}

func applyLandlock(p Paths) (any, error) {
	roFiles, roDirs := splitExisting(append(append([]string{}, p.ReadOnlyFiles...), append(p.ReadOnlyDirs, DefaultPaths()...)...))
	_, rwDirs := splitExisting(p.ReadWriteDirs)
	rules := []landlock.Rule{}
	if len(roDirs) > 0 {
		rules = append(rules, landlock.RODirs(roDirs...))
	}
	if len(roFiles) > 0 {
		rules = append(rules, landlock.ROFiles(roFiles...))
	}
	if len(rwDirs) > 0 {
		rules = append(rules, landlock.RWDirs(rwDirs...))
	}
	if err := landlock.V5.BestEffort().RestrictPaths(rules...); err != nil {
		return nil, err
	}
	abi, _, _ := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, 1) // LANDLOCK_CREATE_RULESET_VERSION
	return map[string]any{"abi": int(abi), "ro_dirs": len(roDirs), "ro_files": len(roFiles), "rw_dirs": rwDirs}, nil
}

func applySeccomp() (any, error) {
	if !seccomp.Supported() {
		return nil, errors.New("kernel does not support seccomp")
	}
	var names []string
	for _, n := range DeniedSyscalls {
		// Some syscalls do not exist on every architecture (e.g. iopl on arm64).
		if syscallExists(n) {
			names = append(names, n)
		}
	}
	f := seccomp.Filter{
		NoNewPrivs: true,
		Flag:       seccomp.FilterFlagTSync,
		Policy: seccomp.Policy{
			DefaultAction: seccomp.ActionAllow,
			Syscalls:      []seccomp.SyscallGroup{{Action: seccomp.ActionErrno, Names: names}},
		},
	}
	if err := seccomp.LoadFilter(f); err != nil {
		return nil, err
	}
	return map[string]any{"mode": "denylist", "denied": len(names)}, nil
}

func syscallExists(name string) bool {
	p := seccomp.Policy{DefaultAction: seccomp.ActionAllow, Syscalls: []seccomp.SyscallGroup{{Action: seccomp.ActionErrno, Names: []string{name}}}}
	_, err := p.Assemble()
	return err == nil
}
