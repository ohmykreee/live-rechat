package browser

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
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
