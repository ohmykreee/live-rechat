//go:build !windows

package browser

import "os/exec"

// terminateProcessTree ends the directly launched browser process.
func terminateProcessTree(command *exec.Cmd) {
	_ = command.Process.Kill()
}
