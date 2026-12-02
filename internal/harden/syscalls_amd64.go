//go:build linux && amd64

package harden

import "golang.org/x/sys/unix"

func auditArch() (arch uint32, x32 bool, ok bool) { return unix.AUDIT_ARCH_X86_64, true, true }

// deniedSyscalls are never needed by the Plenum server. Blocking them
// shrinks the kernel attack surface available to an attacker who achieves
// code execution, and prevents spawning other programs.
func deniedSyscalls() []uintptr {
	return []uintptr{
		unix.SYS_EXECVE, unix.SYS_EXECVEAT, unix.SYS_FORK, unix.SYS_VFORK,
		unix.SYS_PTRACE, unix.SYS_PROCESS_VM_READV, unix.SYS_PROCESS_VM_WRITEV,
		unix.SYS_KEXEC_LOAD, unix.SYS_KEXEC_FILE_LOAD, unix.SYS_INIT_MODULE, unix.SYS_FINIT_MODULE,
		unix.SYS_DELETE_MODULE, unix.SYS_MOUNT, unix.SYS_UMOUNT2, unix.SYS_PIVOT_ROOT, unix.SYS_CHROOT,
		unix.SYS_SWAPON, unix.SYS_SWAPOFF, unix.SYS_REBOOT, unix.SYS_SETHOSTNAME, unix.SYS_SETDOMAINNAME,
		unix.SYS_ACCT, unix.SYS_BPF, unix.SYS_PERF_EVENT_OPEN, unix.SYS_USERFAULTFD, unix.SYS_KEYCTL,
		unix.SYS_ADD_KEY, unix.SYS_REQUEST_KEY, unix.SYS_UNSHARE, unix.SYS_SETNS,
		unix.SYS_OPEN_BY_HANDLE_AT, unix.SYS_NAME_TO_HANDLE_AT, unix.SYS_IOPL, unix.SYS_IOPERM,
		unix.SYS_PERSONALITY, unix.SYS_QUOTACTL, unix.SYS_LOOKUP_DCOOKIE, unix.SYS_FANOTIFY_INIT,
		unix.SYS_SYSLOG, unix.SYS_VHANGUP, unix.SYS_CLOCK_SETTIME, unix.SYS_SETTIMEOFDAY,
		unix.SYS_ADJTIMEX, unix.SYS_CLOCK_ADJTIME, unix.SYS_MOVE_PAGES, unix.SYS_MIGRATE_PAGES,
		unix.SYS_IO_URING_SETUP, unix.SYS_IO_URING_ENTER, unix.SYS_IO_URING_REGISTER, unix.SYS_CLONE3,
		unix.SYS_MOUNT_SETATTR, unix.SYS_FSOPEN, unix.SYS_FSMOUNT, unix.SYS_FSCONFIG, unix.SYS_MOVE_MOUNT,
		unix.SYS_OPEN_TREE, unix.SYS_USELIB, unix.SYS_KCMP,
	}
}

// enosysSyscalls return ENOSYS so that libraries fall back gracefully.
func enosysSyscalls() map[uintptr]bool {
	return map[uintptr]bool{unix.SYS_CLONE3: true, unix.SYS_IO_URING_SETUP: true}
}
