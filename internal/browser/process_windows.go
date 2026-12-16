//go:build windows

package browser

import (
	"context"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

// terminateProcessTree ends the browser process and its children. taskkill
// covers renderer and helper processes that Chromium may leave behind; the
// direct kill is the fallback when taskkill is unavailable or fails.
func terminateProcessTree(command *exec.Cmd) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	killer := exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(command.Process.Pid), "/T", "/F")
	killer.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	killer.WaitDelay = time.Second
	if err := killer.Run(); err != nil {
		_ = command.Process.Kill()
	}
}
