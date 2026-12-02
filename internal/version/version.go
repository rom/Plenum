// Package version carries build metadata injected with -ldflags.
package version

// Set at build time: -ldflags "-X github.com/rom/plenum/internal/version.Version=v0.1.0".
var (
	Version = "0.1.0-dev"
	Commit  = "unknown"
	Date    = "unknown"
)
