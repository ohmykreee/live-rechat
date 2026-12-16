package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/browser"
	"github.com/ohmykreee/live-rechat/internal/config"
)

func TestCleanupBrowserProfilesOnlyRemovesStaleDedicatedProfiles(t *testing.T) {
	root := t.TempDir()
	oldProfile := filepath.Join(root, "browser-profile-old")
	recentProfile := filepath.Join(root, "browser-profile-recent")
	unrelatedDir := filepath.Join(root, "exports")
	profileFile := filepath.Join(root, "browser-profile-file")
	for _, path := range []string{oldProfile, recentProfile, unrelatedDir} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(oldProfile, "Cookies"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(profileFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	oldTime := time.Now().Add(-8 * 24 * time.Hour)
	recentTime := time.Now().Add(-24 * time.Hour)
	for _, path := range []string{oldProfile, unrelatedDir, profileFile} {
		if err := os.Chtimes(path, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(recentProfile, recentTime, recentTime); err != nil {
		t.Fatal(err)
	}

	cleanupBrowserProfiles(root)

	if _, err := os.Stat(oldProfile); !os.IsNotExist(err) {
		t.Fatalf("an expired login profile should be removed, stat error = %v", err)
	}
	for _, path := range []string{recentProfile, unrelatedDir, profileFile} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("cleanup removed %s: %v", filepath.Base(path), err)
		}
	}
}

func newLoginTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	rt := config.Runtime{
		ConfigPath:   filepath.Join(dir, "config.toml"),
		DataDir:      dir,
		DatabasePath: filepath.Join(dir, "test.db"),
	}
	application, err := New(config.Default(), rt, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(application.Stop)
	return application
}

func loginProfileDirs(t *testing.T, dataDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	dirs := []string{}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "browser-profile-") {
			dirs = append(dirs, filepath.Join(dataDir, entry.Name()))
		}
	}
	return dirs
}

func TestCaptureLoginRemovesTemporaryProfile(t *testing.T) {
	original := captureLoginCookies
	t.Cleanup(func() { captureLoginCookies = original })

	tests := []struct {
		name          string
		cookie        string
		captureErr    error
		breakConfig   bool
		wantErr       string
		wantErrPrefix string
		wantCookie    string
	}{
		{
			name:       "browser failure",
			captureErr: errors.New("login browser failed"),
			wantErr:    "login browser failed",
		},
		{
			name:       "success",
			cookie:     "SESSDATA=test-cookie; buvid3=test",
			wantCookie: "SESSDATA=test-cookie; buvid3=test",
		},
		{
			name:          "config save failure",
			cookie:        "SESSDATA=test-cookie",
			breakConfig:   true,
			wantErrPrefix: "login succeeded but the config could not be saved",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			application := newLoginTestApp(t)
			if test.breakConfig {
				application.runtime.ConfigPath = filepath.Join(t.TempDir(), "missing", "config.toml")
			}
			var gotOptions browser.Options
			var gotDomains []string
			captureLoginCookies = func(_ context.Context, _ *slog.Logger, options browser.Options, domains []string) (string, error) {
				gotOptions = options
				gotDomains = append([]string(nil), domains...)
				if test.captureErr != nil {
					return "", test.captureErr
				}
				return test.cookie, nil
			}
			err := application.CaptureLogin(context.Background(), "bilibili")
			switch {
			case test.wantErr != "":
				if err == nil || err.Error() != test.wantErr {
					t.Fatalf("CaptureLogin error = %v, want %q", err, test.wantErr)
				}
			case test.wantErrPrefix != "":
				if err == nil || !strings.HasPrefix(err.Error(), test.wantErrPrefix) {
					t.Fatalf("CaptureLogin error = %v, want prefix %q", err, test.wantErrPrefix)
				}
			default:
				if err != nil {
					t.Fatalf("CaptureLogin returned %v", err)
				}
			}
			if gotOptions.ProfileDir == "" {
				t.Fatal("CaptureLogin did not pass a profile directory to the browser")
			}
			if filepath.Dir(gotOptions.ProfileDir) != application.runtime.DataDir {
				t.Fatalf("profile directory %q is not under the data directory %q", gotOptions.ProfileDir, application.runtime.DataDir)
			}
			if !strings.HasPrefix(filepath.Base(gotOptions.ProfileDir), "browser-profile-") {
				t.Fatalf("unexpected profile directory name %q", filepath.Base(gotOptions.ProfileDir))
			}
			if gotOptions.LoginURL != "https://passport.bilibili.com/login" {
				t.Fatalf("login URL = %q", gotOptions.LoginURL)
			}
			if len(gotDomains) != 1 || gotDomains[0] != "bilibili.com" {
				t.Fatalf("domains = %v, want [bilibili.com]", gotDomains)
			}
			if _, err := os.Stat(gotOptions.ProfileDir); !os.IsNotExist(err) {
				t.Fatalf("profile directory should be removed, stat error = %v", err)
			}
			if dirs := loginProfileDirs(t, application.runtime.DataDir); len(dirs) != 0 {
				t.Fatalf("login left temporary profile directories: %v", dirs)
			}
			if test.wantCookie != "" {
				if got := application.Config().Sources.Bilibili.Cookie; got != test.wantCookie {
					t.Fatalf("saved cookie = %q, want %q", got, test.wantCookie)
				}
			}
			if test.wantErr == "login browser failed" && application.Config().Sources.Bilibili.Cookie != "" {
				t.Fatal("failed login changed the saved cookie")
			}
		})
	}
}
