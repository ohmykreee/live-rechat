// Package firewall opens the web port through the host firewall for the
// lifetime of the current process.
//
// Only Windows has a temporary implementation. It installs Windows Filtering
// Platform permit filters in a dynamic, session-scoped sublayer from a
// short-lived elevated helper. Closing the helper's engine handle removes the
// filters, so they never survive the program or a reboot.
package firewall

import (
	"context"
	"errors"
)

var (
	// ErrUnsupported reports that the platform has no temporary firewall
	// implementation.
	ErrUnsupported = errors.New("temporary firewall rules are not supported on this platform")
	// ErrCancelled reports that the user declined the administrator prompt.
	ErrCancelled = errors.New("administrator permission was not granted")
)

// Result describes the opened port.
type Result struct {
	Port int
}

// Available reports whether this build can open a temporary firewall rule.
func Available() bool { return available() }

// Fix opens port for inbound TCP traffic until the current process exits.
// It may display an operating-system administrator prompt.
func Fix(ctx context.Context, port int) (Result, error) {
	return fix(ctx, port)
}

// RunHelper runs the elevated helper entry point and returns a process exit
// code. The helper is an implementation detail of Fix and is not a user-facing
// command.
func RunHelper(args []string) int {
	return runHelper(args)
}
