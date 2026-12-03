// Package buildinfo describes the running binary: release version, source
// commit and build date.
//
// Release builds stamp the values with the linker (see Makefile and
// .github/workflows/release.yml):
//
//	-X main.version=v0.7.0
//	-X github.com/rom/plenum/internal/buildinfo.Commit=<git commit>
//	-X github.com/rom/plenum/internal/buildinfo.Date=$SOURCE_DATE_EPOCH
//
// Date is the SOURCE_DATE_EPOCH (Unix seconds) of the build, normally the
// commit time, so that two builds of the same commit are byte-identical.
// When a value is not stamped it falls back to the VCS information the Go
// toolchain embeds with -buildvcs (vcs.revision, vcs.time).
package buildinfo

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// Set by the linker; see the package comment.
var (
	Commit string
	Date   string
)

// Info is the build description of a binary.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Date      string `json:"date"` // RFC 3339, UTC; empty when unknown
	Modified  bool   `json:"modified,omitempty"`
	GoVersion string `json:"go"`
	Platform  string `json:"platform"`
}

// readBuildInfo is replaceable in tests.
var readBuildInfo = debug.ReadBuildInfo

// Get returns the build description for version (main.version).
func Get(version string) Info {
	in := Info{Version: version, Commit: Commit, Date: normDate(Date),
		GoVersion: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH}
	if bi, ok := readBuildInfo(); ok {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if in.Commit == "" {
					in.Commit = s.Value
				}
			case "vcs.time":
				if in.Date == "" {
					in.Date = normDate(s.Value)
				}
			case "vcs.modified":
				in.Modified = s.Value == "true"
			}
		}
	}
	if in.Version == "" {
		in.Version = "dev"
	}
	return in
}

// normDate turns Unix seconds (SOURCE_DATE_EPOCH) or an RFC 3339 time into
// RFC 3339 UTC. Anything else is dropped rather than printed unchecked.
func normDate(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
		return time.Unix(n, 0).UTC().Format(time.RFC3339)
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	return ""
}

// String is the output of "plenum version". The first line stays
// "plenum <version>" for scripts that parse it.
func (i Info) String() string {
	or := func(s string) string {
		if s == "" {
			return "unknown"
		}
		return s
	}
	commit := or(i.Commit)
	if i.Modified {
		commit += " (modified)"
	}
	return fmt.Sprintf("plenum %s\ncommit: %s\nbuilt:  %s\ngo:     %s %s\n",
		i.Version, commit, or(i.Date), i.GoVersion, i.Platform)
}
