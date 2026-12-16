// Package browser launches local browsers and reads login cookies over the
// Chrome DevTools Protocol. It is only used when a source asks for a login.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type Controller struct {
	logger *slog.Logger
}

func New(logger *slog.Logger) *Controller {
	if logger == nil {
		logger = slog.Default()
	}
	return &Controller{logger: logger}
}

// FindExecutable returns a configured browser or a common installed browser.
func FindExecutable(configured string) (string, error) {
	if strings.TrimSpace(configured) != "" {
		path := strings.Trim(strings.TrimSpace(configured), `"`)
		if isExecutable(path) {
			return path, nil
		}
		return "", errors.New("configured browser not found, check the browser path in settings")
	}
	candidates := []string{}
	if preferred := defaultBrowserExecutable(); preferred != "" {
		candidates = append(candidates, preferred)
	}
	candidates = append(candidates, commonBrowserCandidates()...)
	for _, candidate := range candidates {
		if candidate != "" && isExecutable(candidate) {
			return candidate, nil
		}
	}
	return "", errors.New("no usable browser found, set the browser path in settings")
}

func isExecutable(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func commandExecutable(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if command[0] == '"' {
		if end := strings.IndexByte(command[1:], '"'); end >= 0 {
			return command[1 : end+1]
		}
	}
	if fields := strings.Fields(command); len(fields) > 0 {
		return fields[0]
	}
	return ""
}

func commonBrowserCandidates() []string {
	switch runtime.GOOS {
	case "windows":
		programFiles := os.Getenv("ProgramFiles")
		programFilesX86 := os.Getenv("ProgramFiles(x86)")
		localAppData := os.Getenv("LOCALAPPDATA")
		return []string{
			filepath.Join(programFiles, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(programFilesX86, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(localAppData, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(programFilesX86, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(programFiles, "Microsoft", "Edge", "Application", "msedge.exe"),
		}
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	default:
		candidates := []string{}
		for _, name := range []string{"google-chrome", "google-chrome-stable", "microsoft-edge", "microsoft-edge-stable", "chromium", "chromium-browser"} {
			if path, err := exec.LookPath(name); err == nil {
				candidates = append(candidates, path)
			}
		}
		return candidates
	}
}

func (c *Controller) OpenURL(target, configured, profileDir string) error {
	executable, err := FindExecutable(configured)
	if err != nil {
		return err
	}
	args := []string{"--new-window", target}
	if profileDir != "" {
		args = append([]string{"--user-data-dir=" + profileDir}, args...)
	}
	command := exec.Command(executable, args...)
	command.Stdout = nil
	command.Stderr = nil
	if err := command.Start(); err != nil {
		return errors.New("start browser, check the browser path")
	}
	// The browser opened for the console belongs to the user; reap it when it
	// exits without terminating it.
	go func() { _ = command.Wait() }()
	return nil
}

type cdpCookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
	Path   string `json:"path"`
	Secure bool   `json:"secure"`
}

// newLoginCommand creates the browser process for CaptureCookies. Tests replace
// it to run a helper process instead of a real browser.
var newLoginCommand = func(executable string, args []string) *exec.Cmd {
	command := exec.Command(executable, args...)
	command.Stdout = nil
	command.Stderr = nil
	return command
}

// cleanupBrowserProcess ends the login browser and waits for it to be reaped.
// Tests replace it to observe that every CaptureCookies path runs cleanup.
var cleanupBrowserProcess = stopBrowserProcess

// CaptureCookies opens the login page and waits for cookies for the requested
// domains. The user must finish logging in in the opened browser.
func (c *Controller) CaptureCookies(ctx context.Context, opts Options, domains []string) (string, error) {
	executable, err := FindExecutable(opts.Executable)
	if err != nil {
		return "", err
	}
	if opts.ProfileDir != "" {
		if err := os.MkdirAll(opts.ProfileDir, 0o755); err != nil {
			return "", errors.New("create browser profile directory")
		}
	}
	port, err := freePort(opts.DebugPort)
	if err != nil {
		return "", errors.New("allocate a port for the login browser, close the program using it")
	}
	args := []string{
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--remote-debugging-address=127.0.0.1",
		"--disable-extensions",
		"--no-first-run",
		"--no-default-browser-check",
		"--new-window",
		opts.LoginURL,
	}
	if opts.ProfileDir != "" {
		args = append([]string{"--user-data-dir=" + opts.ProfileDir}, args...)
	}
	command := newLoginCommand(executable, args)
	if err := command.Start(); err != nil {
		return "", errors.New("start browser, check the browser path in settings")
	}
	defer cleanupBrowserProcess(command)

	probeTimeout := 10 * time.Second
	if opts.Timeout > 0 && opts.Timeout < probeTimeout {
		probeTimeout = opts.Timeout
	}
	if err := waitForCDP(ctx, port, probeTimeout); err != nil {
		return "", err
	}

	deadline := time.Now().Add(opts.Timeout)
	var lastErr error = errors.New("login timed out, click login again and finish signing in in the browser")
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(1200 * time.Millisecond):
		}
		cookies, err := readCookies(port)
		if err != nil {
			lastErr = err
			continue
		}
		if !hasRequiredCookie(cookies, opts.RequiredAny) {
			lastErr = errors.New("login not detected, click login again and finish signing in in the browser")
			continue
		}
		matched := filterCookieString(cookies, domains)
		if matched != "" {
			return matched, nil
		}
	}
	return "", lastErr
}

// stopBrowserProcess terminates the browser process tree and waits for the
// launched process to be reaped, so no child or zombie is left behind.
func stopBrowserProcess(command *exec.Cmd) {
	if command == nil || command.Process == nil {
		return
	}
	terminateProcessTree(command)
	_ = command.Wait()
}

func waitForCDP(ctx context.Context, port int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		if cdpAvailable(port) {
			return nil
		}
	}
	return errors.New("browser did not expose the debugging interface, use Chrome or Edge, or close the open login window and retry")
}

func cdpAvailable(port int) bool {
	client := &http.Client{Timeout: time.Second}
	response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", port))
	if err != nil {
		return false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false
	}
	var version struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(response.Body).Decode(&version); err != nil {
		return false
	}
	return version.WebSocketDebuggerURL != ""
}

type Options struct {
	Executable  string
	ProfileDir  string
	DebugPort   int
	LoginURL    string
	Timeout     time.Duration
	RequiredAny []string
}

func freePort(preferred int) (int, error) {
	if preferred > 0 {
		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", preferred))
		if err == nil {
			_ = listener.Close()
			return preferred, nil
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

func readCookies(port int) ([]cdpCookie, error) {
	target := fmt.Sprintf("http://127.0.0.1:%d/json/version", port)
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get(target)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var version struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(response.Body).Decode(&version); err != nil {
		return nil, err
	}
	if version.WebSocketDebuggerURL == "" {
		return nil, errors.New("browser debugger not ready")
	}
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	conn, _, err := dialer.Dial(version.WebSocketDebuggerURL, nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	command := map[string]any{"id": 1, "method": "Storage.getCookies", "params": map[string]any{}}
	if err := conn.WriteJSON(command); err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for i := 0; i < 20; i++ {
		var message struct {
			ID     int `json:"id"`
			Result struct {
				Cookies []cdpCookie `json:"cookies"`
			} `json:"result"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := conn.ReadJSON(&message); err != nil {
			return nil, err
		}
		if message.ID != 1 {
			continue
		}
		if message.Error != nil {
			return nil, errors.New(message.Error.Message)
		}
		return message.Result.Cookies, nil
	}
	return nil, errors.New("browser did not return cookies")
}

func hasRequiredCookie(cookies []cdpCookie, required []string) bool {
	if len(required) == 0 {
		return true
	}
	for _, cookie := range cookies {
		for _, name := range required {
			if cookie.Name == name && cookie.Value != "" {
				return true
			}
		}
	}
	return false
}

func filterCookieString(cookies []cdpCookie, domains []string) string {
	parts := []string{}
	seen := map[string]bool{}
	for _, cookie := range cookies {
		allowed := len(domains) == 0
		for _, domain := range domains {
			domain = "." + strings.Trim(domain, ".")
			cookieDomain := "." + strings.Trim(cookie.Domain, ".")
			if cookieDomain == domain || strings.HasSuffix(cookieDomain, domain) {
				allowed = true
				break
			}
		}
		if !allowed || seen[cookie.Name] {
			continue
		}
		seen[cookie.Name] = true
		parts = append(parts, cookie.Name+"="+cookie.Value)
	}
	return strings.Join(parts, "; ")
}
