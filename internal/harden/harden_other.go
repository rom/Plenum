//go:build !linux

package harden

import "runtime"

// Apply is a no-op outside Linux; required mechanisms fail.
func Apply(o Options) (*Report, error) {
	r := &Report{Platform: runtime.GOOS}
	if err := handle(r, o.Landlock, "landlock", ErrUnsupported); err != nil {
		return r, err
	}
	if err := handle(r, o.Seccomp, "seccomp", ErrUnsupported); err != nil {
		return r, err
	}
	return r, nil
}
