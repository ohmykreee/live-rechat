package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		name string
		a    string
		b    string
		want int
	}{
		{name: "same version with and without prefix", a: "v1.0.0", b: "1.0.0", want: 0},
		{name: "newer minor version", a: "1.1.0", b: "1.0.9", want: 1},
		{name: "newer major version compares numerically", a: "2.0.0", b: "10.0.0", want: -1},
		{name: "missing core parts count as zero", a: "1.0", b: "1.0.0", want: 0},
		{name: "build metadata is ignored", a: "1.0.0+abc", b: "1.0.0", want: 0},
		{name: "pre-release is older than the final version", a: "1.0.0-rc.1", b: "1.0.0", want: -1},
		{name: "pre-release numbers compare numerically", a: "1.0.0-rc.2", b: "1.0.0-rc.10", want: -1},
		{name: "pre-release names compare alphabetically", a: "1.0.0-alpha", b: "1.0.0-beta", want: -1},
		{name: "numeric pre-release identifier is lower", a: "1.0.0-1", b: "1.0.0-alpha", want: -1},
		{name: "longer pre-release is higher", a: "1.0.0-alpha", b: "1.0.0-alpha.1", want: -1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			left, ok := parse(test.a)
			if !ok {
				t.Fatalf("cannot parse %q", test.a)
			}
			right, ok := parse(test.b)
			if !ok {
				t.Fatalf("cannot parse %q", test.b)
			}
			if got := compare(left, right); got != test.want {
				t.Fatalf("compare(%q, %q) = %d, want %d", test.a, test.b, got, test.want)
			}
		})
	}
}

func TestParseRejectsMalformedVersions(t *testing.T) {
	for _, raw := range []string{"", "v", "nightly", "1.x", "1..0", "1.-1"} {
		if _, ok := parse(raw); ok {
			t.Fatalf("parse(%q) should fail", raw)
		}
	}
}

func newReleaseTestChecker(t *testing.T, status int, body string) *Checker {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got != "live-rechat" {
			t.Errorf("User-Agent = %q, want live-rechat", got)
		}
		if got := r.Header.Get("Accept"); got != "application/vnd.github+json" {
			t.Errorf("Accept = %q, want the GitHub media type", got)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return &Checker{Client: server.Client(), APIURL: server.URL}
}

func TestCheckReportsNewerRelease(t *testing.T) {
	checker := newReleaseTestChecker(t, http.StatusOK, `{"tag_name":"v1.0.1"}`)
	status := checker.Check(context.Background(), "1.0.0")
	if status.State != StateAvailable {
		t.Fatalf("state = %q, want %q (error %q)", status.State, StateAvailable, status.Error)
	}
	if status.Latest != "1.0.1" {
		t.Fatalf("latest = %q, want 1.0.1", status.Latest)
	}
	if status.Current != "1.0.0" {
		t.Fatalf("current = %q, want 1.0.0", status.Current)
	}
	if status.ReleaseURL != ReleasePage {
		t.Fatalf("release URL = %q, want %q", status.ReleaseURL, ReleasePage)
	}
	if status.CheckedAt.IsZero() {
		t.Fatal("checked_at is empty")
	}
}

func TestCheckReportsConfiguredReleasePage(t *testing.T) {
	checker := newReleaseTestChecker(t, http.StatusOK, `{"tag_name":"v1.0.1"}`)
	checker.ReleaseURL = "https://example.com/releases/latest"
	status := checker.Check(context.Background(), "1.0.0")
	if status.ReleaseURL != checker.ReleaseURL {
		t.Fatalf("release URL = %q, want %q", status.ReleaseURL, checker.ReleaseURL)
	}
}

func TestCheckTreatsSameVersionAsUpToDate(t *testing.T) {
	// A nightly build still reports the tagged version number, so the same
	// number with a release tag must not ask for an update.
	checker := newReleaseTestChecker(t, http.StatusOK, `{"tag_name":"v1.0.0"}`)
	status := checker.Check(context.Background(), "1.0.0")
	if status.State != StateUpToDate {
		t.Fatalf("state = %q, want %q (error %q)", status.State, StateUpToDate, status.Error)
	}
}

func TestCheckTreatsOlderReleaseAsUpToDate(t *testing.T) {
	checker := newReleaseTestChecker(t, http.StatusOK, `{"tag_name":"v1.0.0"}`)
	status := checker.Check(context.Background(), "1.0.1")
	if status.State != StateUpToDate {
		t.Fatalf("state = %q, want %q (error %q)", status.State, StateUpToDate, status.Error)
	}
}

func TestCheckFailsWithoutReadableRelease(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{name: "missing release", status: http.StatusNotFound, body: `{"message":"Not Found"}`},
		{name: "broken response", status: http.StatusOK, body: `not json`},
		{name: "empty tag", status: http.StatusOK, body: `{"tag_name":""}`},
		{name: "unreadable tag", status: http.StatusOK, body: `{"tag_name":"nightly"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			checker := newReleaseTestChecker(t, test.status, test.body)
			status := checker.Check(context.Background(), "1.0.0")
			if status.State != StateFailed {
				t.Fatalf("state = %q, want %q", status.State, StateFailed)
			}
			if status.Error == "" {
				t.Fatal("a failed check must explain the failure")
			}
			if status.ReleaseURL != ReleasePage {
				t.Fatalf("release URL = %q, want %q", status.ReleaseURL, ReleasePage)
			}
		})
	}
}

func TestCheckFailsOnNetworkError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	apiURL := server.URL
	server.Close()

	checker := &Checker{Client: server.Client(), APIURL: apiURL}
	status := checker.Check(context.Background(), "1.0.0")
	if status.State != StateFailed {
		t.Fatalf("state = %q, want %q", status.State, StateFailed)
	}
	if !strings.Contains(status.Error, "release request failed") {
		t.Fatalf("unexpected error: %q", status.Error)
	}
}
