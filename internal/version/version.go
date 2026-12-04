// Package version exposes build metadata.
package version

import "runtime"

var (
	// Version is overridden at build time with -ldflags.
	Version = "0.1.0"
	// Commit is the source revision.
	Commit = "dev"
	// BuildTime is the UTC build timestamp.
	BuildTime = "unknown"
)

// GoVersion is the runtime used by this build.
func GoVersion() string { return runtime.Version() }
