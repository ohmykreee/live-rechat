//go:build windows && (amd64 || arm64)

package firewall

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	helperFlag    = "--firewall-helper"
	helperTimeout = 30 * time.Second
	helperPoll    = 100 * time.Millisecond
)

type helperStatus struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func available() bool { return true }

// fix starts an elevated copy of this program, waits for it to report that the
// dynamic WFP filters are active, and leaves it running until this process
// exits. The helper owns the engine handle, so the filters disappear when the
// helper stops.
func fix(ctx context.Context, port int) (Result, error) {
	if port < 1 || port > 65535 {
		return Result{}, fmt.Errorf("invalid port %d", port)
	}
	statusFile, err := os.CreateTemp("", "live-rechat-firewall-*.json")
	if err != nil {
		return Result{}, fmt.Errorf("cannot create firewall status file: %w", err)
	}
	statusPath := statusFile.Name()
	if err := statusFile.Close(); err != nil {
		_ = os.Remove(statusPath)
		return Result{}, fmt.Errorf("cannot create firewall status file: %w", err)
	}
	defer os.Remove(statusPath)

	executable, err := os.Executable()
	if err != nil {
		return Result{}, fmt.Errorf("cannot locate the program: %w", err)
	}
	args := []string{
		helperFlag,
		"--port", strconv.Itoa(port),
		"--parent", strconv.Itoa(os.Getpid()),
		"--status", statusPath,
	}
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = syscall.EscapeArg(arg)
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(executable)
	parameters, _ := windows.UTF16PtrFromString(strings.Join(quoted, " "))
	if err := windows.ShellExecute(0, verb, file, parameters, nil, windows.SW_HIDE); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return Result{}, ErrCancelled
		}
		return Result{}, fmt.Errorf("cannot start the firewall helper: %w", err)
	}

	timeout := time.NewTimer(helperTimeout)
	defer timeout.Stop()
	poll := time.NewTicker(helperPoll)
	defer poll.Stop()
	for {
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-timeout.C:
			return Result{}, errors.New("timed out waiting for the firewall helper; approve the administrator prompt and try again")
		case <-poll.C:
			raw, err := os.ReadFile(statusPath)
			if err != nil {
				continue
			}
			var status helperStatus
			if err := json.Unmarshal(raw, &status); err != nil {
				continue
			}
			if status.OK {
				return Result{Port: port}, nil
			}
			message := strings.TrimSpace(status.Error)
			if message == "" {
				message = "the firewall helper failed without a reason"
			}
			return Result{}, errors.New(message)
		}
	}
}

func runHelper(args []string) (code int) {
	statusPath := ""
	defer func() {
		if recovered := recover(); recovered != nil {
			writeHelperStatus(statusPath, fmt.Sprintf("firewall helper crashed: %v", recovered))
			code = 1
		}
	}()
	flags := flag.NewFlagSet("firewall-helper", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	port := flags.Int("port", 0, "")
	parent := flags.Int("parent", 0, "")
	status := flags.String("status", "", "")
	if err := flags.Parse(args); err != nil {
		writeHelperStatus(*status, err.Error())
		return 1
	}
	statusPath = *status
	if *port < 1 || *port > 65535 {
		writeHelperStatus(statusPath, "invalid port")
		return 1
	}
	if *parent <= 0 {
		writeHelperStatus(statusPath, "invalid parent process")
		return 1
	}
	session, err := permitTCPPort(uint16(*port))
	if err != nil {
		writeHelperStatus(statusPath, fmt.Sprintf("cannot add the temporary firewall rule: %v", err))
		return 1
	}
	defer session.Close()
	writeHelperStatus(statusPath, "")
	waitForProcess(uint32(*parent))
	return 0
}

func writeHelperStatus(path, failure string) {
	if path == "" {
		return
	}
	raw, err := json.Marshal(helperStatus{OK: failure == "", Error: failure})
	if err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0o600)
}

func waitForProcess(pid uint32) {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return
	}
	defer windows.CloseHandle(handle)
	_, _ = windows.WaitForSingleObject(handle, windows.INFINITE)
}
