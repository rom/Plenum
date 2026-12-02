//go:build linux && !amd64 && !arm64

package harden

func auditArch() (arch uint32, x32 bool, ok bool) { return 0, false, false }
func deniedSyscalls() []uintptr                   { return nil }
func enosysSyscalls() map[uintptr]bool            { return nil }
