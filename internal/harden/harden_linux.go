//go:build linux

package harden

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// allThreads runs a syscall on every OS thread of the process. Go's runtime
// supports this only when cgo is disabled; Plenum is built with
// CGO_ENABLED=0 for that reason (and for static binaries).
var allThreads = func(trap, a1, a2, a3 uintptr) (uintptr, uintptr, syscall.Errno) {
	return syscall.AllThreadsSyscall(trap, a1, a2, a3)
}

// seccompCall installs a filter; replaceable in tests so the test binary
// itself is not sandboxed.
var seccompCall = func(a1, a2, a3 uintptr) (uintptr, uintptr, syscall.Errno) {
	return unix.Syscall(unix.SYS_SECCOMP, a1, a2, a3)
}

// Apply enables the configured mechanisms in a safe order.
func Apply(o Options) (*Report, error) {
	r := &Report{Platform: runtime.GOOS + "/" + runtime.GOARCH}
	if o.NoNewPrivs || o.Landlock != Off || o.Seccomp != Off {
		if err := setNoNewPrivs(); err != nil {
			// Landlock and seccomp both depend on no_new_privs.
			if o.Landlock == Required || o.Seccomp == Required {
				return r, fmt.Errorf("harden: no_new_privs failed: %w", err)
			}
			r.warn("no_new_privs not applied: %v", err)
		} else {
			r.NoNewPrivs = true
		}
	}
	if o.DropCapabilities {
		if err := dropCapabilities(); err != nil {
			r.warn("dropping capabilities failed: %v", err)
		} else {
			r.CapabilitiesDrop = true
		}
	}
	if o.Landlock != Off {
		abi, err := applyLandlock(existing(append(append([]string{}, DefaultReadOnly...), o.ReadOnly...)), existing(o.ReadWrite))
		r.LandlockABI = abi
		if err := handle(r, o.Landlock, "landlock", err); err != nil {
			return r, err
		}
		r.Landlock = err == nil
	}
	if o.Seccomp != Off {
		n, err := applySeccomp(deniedSyscalls())
		if err := handle(r, o.Seccomp, "seccomp", err); err != nil {
			return r, err
		}
		if err == nil {
			r.Seccomp, r.SeccompDenied = true, n
		}
	}
	return r, nil
}

func setNoNewPrivs() error {
	if _, _, e := allThreads(unix.SYS_PRCTL, unix.PR_SET_NO_NEW_PRIVS, 1, 0); e != 0 {
		return e
	}
	return nil
}

func dropCapabilities() error {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return err
	}
	eff, err := parseCapEff(f)
	f.Close()
	if err != nil {
		return err
	}
	if eff == 0 {
		return nil // nothing to drop (the normal case under systemd)
	}
	// Clear ambient capabilities, then the bounding set (needs
	// CAP_SETPCAP, which we may hold now), then effective/permitted/
	// inheritable on every thread.
	allThreads(unix.SYS_PRCTL, unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0)
	for c := uintptr(0); c <= 63; c++ {
		allThreads(unix.SYS_PRCTL, unix.PR_CAPBSET_DROP, c, 0)
	}
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if _, _, e := allThreads(unix.SYS_CAPSET, uintptr(unsafe.Pointer(&hdr)), uintptr(unsafe.Pointer(&data[0])), 0); e != 0 {
		return e
	}
	return nil
}

// Landlock access rights by ABI version.
const (
	llFileRead  = unix.LANDLOCK_ACCESS_FS_READ_FILE
	llFileWrite = unix.LANDLOCK_ACCESS_FS_WRITE_FILE
	llDirRead   = unix.LANDLOCK_ACCESS_FS_READ_DIR
	llV1        = unix.LANDLOCK_ACCESS_FS_EXECUTE | llFileWrite | llFileRead | llDirRead |
		unix.LANDLOCK_ACCESS_FS_REMOVE_DIR | unix.LANDLOCK_ACCESS_FS_REMOVE_FILE |
		unix.LANDLOCK_ACCESS_FS_MAKE_CHAR | unix.LANDLOCK_ACCESS_FS_MAKE_DIR | unix.LANDLOCK_ACCESS_FS_MAKE_REG |
		unix.LANDLOCK_ACCESS_FS_MAKE_SOCK | unix.LANDLOCK_ACCESS_FS_MAKE_FIFO | unix.LANDLOCK_ACCESS_FS_MAKE_BLOCK |
		unix.LANDLOCK_ACCESS_FS_MAKE_SYM
	llRW = llFileRead | llFileWrite | llDirRead | unix.LANDLOCK_ACCESS_FS_REMOVE_FILE | unix.LANDLOCK_ACCESS_FS_REMOVE_DIR |
		unix.LANDLOCK_ACCESS_FS_MAKE_REG | unix.LANDLOCK_ACCESS_FS_MAKE_DIR
)

// handledFor returns the access rights handled at a given ABI.
func handledFor(abi int) uint64 {
	h := uint64(llV1)
	if abi >= 2 {
		h |= unix.LANDLOCK_ACCESS_FS_REFER
	}
	if abi >= 3 {
		h |= unix.LANDLOCK_ACCESS_FS_TRUNCATE
	}
	if abi >= 5 {
		h |= unix.LANDLOCK_ACCESS_FS_IOCTL_DEV
	}
	return h
}

// rulesetAttr is the ABI v1 layout of struct landlock_ruleset_attr; the
// kernel accepts this size on every Landlock version.
type rulesetAttr struct{ handledAccessFS uint64 }

// pathBeneath matches the packed struct landlock_path_beneath_attr (12
// bytes); the kernel reads exactly that many bytes.
type pathBeneath struct {
	allowed uint64
	fd      int32
	_       [4]byte
}

func landlockABI() (int, error) {
	v, _, e := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if e != 0 {
		return 0, fmt.Errorf("%w: landlock: %v", ErrUnsupported, e)
	}
	return int(v), nil
}

// ruleAccess returns the rights to grant on path given whether it is a
// directory and writable; rights are masked to what the ABI handles.
func ruleAccess(isDir, writable bool, handled uint64) uint64 {
	var a uint64
	switch {
	case isDir && writable:
		a = llRW | unix.LANDLOCK_ACCESS_FS_REFER | unix.LANDLOCK_ACCESS_FS_TRUNCATE
	case isDir:
		a = llFileRead | llDirRead
	case writable:
		a = llFileRead | llFileWrite | unix.LANDLOCK_ACCESS_FS_TRUNCATE
	default:
		a = llFileRead
	}
	return a & handled
}

func applyLandlock(ro, rw []string) (int, error) {
	abi, err := landlockABI()
	if err != nil {
		return 0, err
	}
	handled := handledFor(abi)
	attr := rulesetAttr{handledAccessFS: handled}
	fd, _, e := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if e != 0 {
		return abi, fmt.Errorf("landlock_create_ruleset: %w", e)
	}
	defer unix.Close(int(fd))
	add := func(p string, writable bool) error {
		pfd, err := unix.Open(p, unix.O_PATH|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		defer unix.Close(pfd)
		var st unix.Stat_t
		if err := unix.Fstat(pfd, &st); err != nil {
			return err
		}
		pb := pathBeneath{allowed: ruleAccess(st.Mode&unix.S_IFMT == unix.S_IFDIR, writable, handled), fd: int32(pfd)}
		if _, _, e := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, fd, unix.LANDLOCK_RULE_PATH_BENEATH, uintptr(unsafe.Pointer(&pb)), 0, 0, 0); e != 0 {
			return fmt.Errorf("landlock_add_rule %s: %w", p, e)
		}
		return nil
	}
	for _, p := range ro {
		if err := add(p, false); err != nil {
			return abi, err
		}
	}
	for _, p := range rw {
		if err := add(p, true); err != nil {
			return abi, err
		}
	}
	if _, _, e := allThreads(unix.SYS_LANDLOCK_RESTRICT_SELF, fd, 0, 0); e != 0 {
		return abi, fmt.Errorf("landlock_restrict_self: %w", e)
	}
	return abi, nil
}

// BPF opcodes.
const (
	bpfLdWAbs = 0x20 // BPF_LD | BPF_W | BPF_ABS
	bpfJeqK   = 0x15 // BPF_JMP | BPF_JEQ | BPF_K
	bpfJgeK   = 0x35 // BPF_JMP | BPF_JGE | BPF_K
	bpfRetK   = 0x06 // BPF_RET | BPF_K
)

// buildFilter compiles a seccomp program that returns EPERM (or ENOSYS for
// enosys) for the given syscalls and allows everything else. Calls from a
// foreign architecture are refused.
func buildFilter(arch uint32, denied []uintptr, enosys map[uintptr]bool, x32 bool) []unix.SockFilter {
	retErrno := func(errno uint32) unix.SockFilter {
		return unix.SockFilter{Code: bpfRetK, K: unix.SECCOMP_RET_ERRNO | (errno & 0xffff)}
	}
	prog := []unix.SockFilter{
		{Code: bpfLdWAbs, K: 4}, // seccomp_data.arch
		{Code: bpfJeqK, K: arch, Jt: 1, Jf: 0},
		retErrno(uint32(unix.EPERM)),
		{Code: bpfLdWAbs, K: 0}, // seccomp_data.nr
	}
	if x32 {
		prog = append(prog, unix.SockFilter{Code: bpfJgeK, K: 0x40000000, Jt: 0, Jf: 1}, retErrno(uint32(unix.EPERM)))
	}
	for _, nr := range denied {
		errno := uint32(unix.EPERM)
		if enosys[nr] {
			errno = uint32(unix.ENOSYS)
		}
		prog = append(prog, unix.SockFilter{Code: bpfJeqK, K: uint32(nr), Jt: 0, Jf: 1}, retErrno(errno))
	}
	return append(prog, unix.SockFilter{Code: bpfRetK, K: unix.SECCOMP_RET_ALLOW})
}

var errNoArch = errors.New("seccomp: unsupported architecture")

func applySeccomp(denied []uintptr) (int, error) {
	arch, x32, ok := auditArch()
	if !ok {
		return 0, fmt.Errorf("%w: %v", ErrUnsupported, errNoArch)
	}
	prog := buildFilter(arch, denied, enosysSyscalls(), x32)
	fprog := unix.SockFprog{Len: uint16(len(prog)), Filter: &prog[0]}
	if _, _, e := seccompCall(unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_TSYNC, uintptr(unsafe.Pointer(&fprog))); e != 0 {
		return 0, fmt.Errorf("seccomp: %w", e)
	}
	runtime.KeepAlive(prog)
	return len(denied), nil
}
