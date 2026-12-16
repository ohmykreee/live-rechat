package browser

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestFilterCookieString(t *testing.T) {
	cookies := []cdpCookie{
		{Name: "SESSDATA", Value: "abc", Domain: ".bilibili.com"},
		{Name: "buvid3", Value: "def", Domain: ".bilibili.com"},
		{Name: "other", Value: "nope", Domain: ".example.com"},
		{Name: "evil", Value: "nope", Domain: ".evilbilibili.com"},
	}
	got := filterCookieString(cookies, []string{"bilibili.com"})
	want := "SESSDATA=abc; buvid3=def"
	if got != want {
		t.Fatalf("unexpected cookies %q, want %q", got, want)
	}
}

func TestCookieDomainMatching(t *testing.T) {
	cases := []struct {
		cookie string
		domain string
		ok     bool
	}{
		{".bilibili.com", "bilibili.com", true},
		{"bilibili.com", "bilibili.com", true},
		{"passport.bilibili.com", "bilibili.com", true},
		{".evilbilibili.com", "bilibili.com", false},
		{".kuaishou.com", "bilibili.com", false},
	}
	for _, test := range cases {
		cookies := []cdpCookie{{Name: "x", Value: "1", Domain: test.cookie}}
		got := filterCookieString(cookies, []string{test.domain}) != ""
		if got != test.ok {
			t.Fatalf("cookie domain %q for %q: got %v want %v", test.cookie, test.domain, got, test.ok)
		}
	}
}

func TestRequiredCookies(t *testing.T) {
	cookies := []cdpCookie{{Name: "buvid3", Value: "x"}, {Name: "SESSDATA", Value: "y"}}
	if !hasRequiredCookie(cookies, []string{"SESSDATA"}) {
		t.Fatal("expected required cookie")
	}
	if hasRequiredCookie(cookies, []string{"passToken"}) {
		t.Fatal("unexpected required cookie")
	}
	if !hasRequiredCookie(cookies, nil) {
		t.Fatal("empty requirements should pass")
	}
}

func TestCommandExecutable(t *testing.T) {
	cases := []struct {
		command string
		want    string
	}{
		{`"C:\Program Files\Google\Chrome\Application\chrome.exe" --single-argument %1`, `C:\Program Files\Google\Chrome\Application\chrome.exe`},
		{`msedge.exe --single-argument %1`, "msedge.exe"},
		{"", ""},
	}
	for _, test := range cases {
		if got := commandExecutable(test.command); got != test.want {
			t.Fatalf("commandExecutable(%q) = %q, want %q", test.command, got, test.want)
		}
	}
}

func TestCDPAvailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"webSocketDebuggerUrl":"ws://127.0.0.1:1/devtools/browser/test"}`))
	}))
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	if !cdpAvailable(port) {
		t.Fatal("expected CDP endpoint to be available")
	}
	if err := waitForCDP(context.Background(), port, time.Second); err != nil {
		t.Fatalf("waitForCDP returned %v", err)
	}
}

func TestWaitForCDPMissingEndpoint(t *testing.T) {
	port, err := freePort(0)
	if err != nil {
		t.Fatal(err)
	}
	err = waitForCDP(context.Background(), port, 400*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "debugging interface") {
		t.Fatalf("expected unsupported browser error, got %v", err)
	}
}

const (
	browserHelperRoleEnv  = "LIVE_RECHAT_BROWSER_TEST_HELPER"
	browserHelperReadyEnv = "LIVE_RECHAT_BROWSER_TEST_READY"
	browserHelperChildEnv = "LIVE_RECHAT_BROWSER_TEST_CHILD_READY"
)

// TestBrowserProcessHelper is the helper process used by the lifecycle tests.
// It only acts when a parent test sets browserHelperRoleEnv.
func TestBrowserProcessHelper(t *testing.T) {
	role := os.Getenv(browserHelperRoleEnv)
	if role == "" {
		return
	}
	switch role {
	case "sleep":
		writeBrowserHelperReady(os.Getenv(browserHelperReadyEnv), "ready")
	case "listen":
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			os.Exit(1)
		}
		go func() {
			for {
				connection, err := listener.Accept()
				if err != nil {
					return
				}
				_ = connection.Close()
			}
		}()
		writeBrowserHelperReady(os.Getenv(browserHelperReadyEnv), listener.Addr().String())
	case "spawn":
		child := browserHelperCommand(os.Getenv(browserHelperChildEnv), "listen")
		if err := child.Start(); err != nil {
			os.Exit(1)
		}
		writeBrowserHelperReady(os.Getenv(browserHelperReadyEnv), "ready")
	default:
		os.Exit(1)
	}
	time.Sleep(60 * time.Second)
	os.Exit(0)
}

func browserHelperCommand(readyPath, role string) *exec.Cmd {
	command := exec.Command(os.Args[0], "-test.run=^TestBrowserProcessHelper$", "--")
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "LIVE_RECHAT_BROWSER_TEST_") {
			continue
		}
		env = append(env, entry)
	}
	command.Env = append(env,
		browserHelperRoleEnv+"="+role,
		browserHelperReadyEnv+"="+readyPath,
	)
	command.Stdout = nil
	command.Stderr = nil
	return command
}

func writeBrowserHelperReady(path, content string) {
	if path == "" {
		os.Exit(1)
	}
	if err := os.WriteFile(path+".tmp", []byte(content), 0o600); err != nil {
		os.Exit(1)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		os.Exit(1)
	}
}

func waitForBrowserHelperReady(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err == nil && len(data) > 0 {
			return string(data)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("helper process did not become ready within 10s")
	return ""
}

func TestStopBrowserProcessKillsAndReapsHelperProcess(t *testing.T) {
	ready := filepath.Join(t.TempDir(), "ready")
	command := browserHelperCommand(ready, "sleep")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill() })
	waitForBrowserHelperReady(t, ready)

	stopBrowserProcess(command)

	if command.ProcessState == nil {
		t.Fatal("helper process was not waited for")
	}
	if command.ProcessState.Success() {
		t.Fatal("helper process should have been terminated")
	}
}

func TestStopBrowserProcessKillsWindowsProcessTree(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("process-tree termination is only used on Windows")
	}
	ready := filepath.Join(t.TempDir(), "ready")
	childReady := filepath.Join(t.TempDir(), "child-ready")
	command := browserHelperCommand(ready, "spawn")
	command.Env = append(command.Env, browserHelperChildEnv+"="+childReady)
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill() })
	waitForBrowserHelperReady(t, ready)
	childAddress := waitForBrowserHelperReady(t, childReady)

	stopBrowserProcess(command)

	if command.ProcessState == nil {
		t.Fatal("helper process was not waited for")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		connection, err := net.DialTimeout("tcp", childAddress, 200*time.Millisecond)
		if err != nil {
			return
		}
		_ = connection.Close()
		if time.Now().After(deadline) {
			t.Fatalf("child process still accepts connections at %s", childAddress)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestCaptureCookiesStopsBrowserProcessOnFailure(t *testing.T) {
	tests := []struct {
		name        string
		timeout     time.Duration
		cancel      bool
		wantError   string
		wantStarted bool
	}{
		{name: "debugging interface timeout", timeout: 250 * time.Millisecond, wantError: "debugging interface", wantStarted: true},
		{name: "canceled context", timeout: 5 * time.Second, cancel: true, wantError: context.Canceled.Error()},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ready := filepath.Join(t.TempDir(), "ready")
			originalCommand := newLoginCommand
			originalCleanup := cleanupBrowserProcess
			t.Cleanup(func() {
				newLoginCommand = originalCommand
				cleanupBrowserProcess = originalCleanup
			})
			var stopped *exec.Cmd
			newLoginCommand = func(_ string, _ []string) *exec.Cmd {
				return browserHelperCommand(ready, "sleep")
			}
			cleanupBrowserProcess = func(command *exec.Cmd) {
				stopped = command
				stopBrowserProcess(command)
			}
			ctx := context.Background()
			if test.cancel {
				canceled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = canceled
			}
			controller := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
			_, err := controller.CaptureCookies(ctx, Options{
				Executable: os.Args[0],
				ProfileDir: filepath.Join(t.TempDir(), "profile"),
				DebugPort:  0,
				LoginURL:   "about:blank",
				Timeout:    test.timeout,
			}, []string{"example.com"})
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("CaptureCookies error = %v, want %q", err, test.wantError)
			}
			if stopped == nil {
				t.Fatal("CaptureCookies did not run browser cleanup")
			}
			if stopped.ProcessState == nil {
				t.Fatal("CaptureCookies did not wait for the browser process")
			}
			if stopped.ProcessState.Success() {
				t.Fatal("browser helper process should have been terminated")
			}
			if test.wantStarted {
				if _, err := os.Stat(ready); err != nil {
					t.Fatalf("browser helper process did not start: %v", err)
				}
			}
		})
	}
}
