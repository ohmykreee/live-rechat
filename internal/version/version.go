// Package version exposes build metadata.
package version

import "runtime"

const (
	// ChannelRelease marks a build whose commit carries a version tag.
	ChannelRelease = "release"
	// ChannelNightly marks a build whose commit has no version tag.
	ChannelNightly = "nightly"
)

var (
	// Version is the version number without a leading "v"; overridden at build time with -ldflags.
	Version = "1.0.10"
	// Channel is ChannelRelease or ChannelNightly; overridden at build time with -ldflags.
	Channel = ChannelRelease
	// Commit is the source revision.
	Commit = "dev"
	// BuildTime is the UTC build timestamp.
	BuildTime = "unknown"
)

// GoVersion is the runtime used by this build.
func GoVersion() string { return runtime.Version() }

// IsNightly reports whether this build came from an untagged commit.
func IsNightly() bool { return Channel == ChannelNightly }

// Display returns the version label shown in diagnostics and on the command line.
func Display() string {
	if IsNightly() {
		return "nightly v" + Version
	}
	return "v" + Version
}
