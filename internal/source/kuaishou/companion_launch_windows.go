//go:build windows

package kuaishou

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	shell32DLL    = syscall.NewLazyDLL("shell32.dll")
	shellExecuteW = shell32DLL.NewProc("ShellExecuteW")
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
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return fmt.Errorf("cannot start the live companion: %w", err)
	}
	file, err := syscall.UTF16PtrFromString(executable)
	if err != nil {
		return fmt.Errorf("cannot start the live companion: %w", err)
	}
	params, err := syscall.UTF16PtrFromString(strings.Join(args, " "))
	if err != nil {
		return fmt.Errorf("cannot start the live companion: %w", err)
	}
	directory, err := syscall.UTF16PtrFromString(filepath.Dir(executable))
	if err != nil {
		return fmt.Errorf("cannot start the live companion: %w", err)
	}
	result, _, _ := shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(params)),
		uintptr(unsafe.Pointer(directory)),
		1, // SW_SHOWNORMAL
	)
	if result <= 32 {
		return fmt.Errorf("cannot start the live companion (ShellExecute returned %d), open it manually or run as administrator", result)
	}
	return nil
}
