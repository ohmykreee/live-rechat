//go:build windows

package kuaishou

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	createBreakawayFromJob = 0x01000000
	detachedProcess        = 0x00000008
)

func companionRunning() bool {
	command := exec.Command("tasklist", "/FI", "IMAGENAME eq "+companionExecutableName, "/NH")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := command.Output()
	if err != nil {
		return false
	}
	return len(output) > 0 && strings.Contains(strings.ToLower(string(output)), companionExecutableName)
}

func launchCompanion(executable string, args ...string) error {
	commandArgs := append([]string{"/c", "start", "", executable}, args...)
	baseFlags := uint32(syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess)
	start := func(flags uint32) error {
		command := exec.Command("cmd.exe", commandArgs...)
		command.Dir = filepath.Dir(executable)
		command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err := command.Start(); err != nil {
			return err
		}
		return command.Process.Release()
	}
	// Let the shell launch the elevated companion through a detached helper.
	// The helper exits immediately; the companion no longer belongs to this
	// process's console or job, so closing the console does not end it.
	err := start(baseFlags | createBreakawayFromJob)
	if err != nil {
		err = start(baseFlags)
	}
	if err != nil {
		return fmt.Errorf("cannot start the live companion: %w", err)
	}
	return nil
}
