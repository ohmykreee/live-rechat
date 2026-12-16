package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/browser"
	"github.com/ohmykreee/live-rechat/internal/config"
)

// cleanupBrowserProfiles removes old per-login profiles. A fresh profile keeps
// user extensions and previous sessions out of the login browser.
func cleanupBrowserProfiles(dataDir string) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "browser-profile-") {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(dataDir, entry.Name()))
	}
}

// captureLoginCookies runs the browser flow for a login attempt. Tests replace
// it so profile cleanup can be checked without launching a browser.
var captureLoginCookies = func(ctx context.Context, logger *slog.Logger, options browser.Options, domains []string) (string, error) {
	return browser.New(logger).CaptureCookies(ctx, options, domains)
}

// CaptureLogin opens a dedicated browser profile, waits for the user to finish
// logging in, then stores the resulting cookies in the TOML configuration.
func (a *App) CaptureLogin(ctx context.Context, platform string) error {
	a.mu.RLock()
	cfg := a.cfg
	rt := a.runtime
	a.mu.RUnlock()
	loginURL := ""
	domains := []string{}
	required := []string{}
	switch platform {
	case "bilibili":
		loginURL = "https://passport.bilibili.com/login"
		domains = []string{"bilibili.com"}
		required = []string{"SESSDATA"}
	case "kuaishou":
		loginURL = "https://passport.kuaishou.com/pc/account/login"
		domains = []string{"kuaishou.com"}
		required = []string{"passToken", "kuaishou.web.cp.api_st", "kuaishou.web.cp.api_ph"}
	case "acfun":
		loginURL = "https://www.acfun.cn/login/"
		domains = []string{"acfun.cn"}
		required = []string{"acPasstoken", "auth_key"}
	default:
		return fmt.Errorf("unsupported login platform")
	}
	timeout := time.Duration(cfg.Browser.LoginTimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	cleanupBrowserProfiles(rt.DataDir)
	profile, err := os.MkdirTemp(rt.DataDir, "browser-profile-")
	if err != nil {
		return fmt.Errorf("cannot create browser profile directory: %w", err)
	}
	// Cleanup is registered before a.mu is locked below, so it runs after the
	// mutex is released (defers run in reverse order).
	defer func() {
		if err := os.RemoveAll(profile); err != nil {
			a.logger.Warn("login profile cleanup failed", "path", profile, "error", err)
		}
	}()
	cookie, err := captureLoginCookies(ctx, a.logger, browser.Options{
		Executable:  cfg.Browser.Executable,
		ProfileDir:  profile,
		DebugPort:   cfg.Browser.DebugPort,
		LoginURL:    loginURL,
		Timeout:     timeout,
		RequiredAny: required,
	}, domains)
	if err != nil {
		return err
	}
	if strings.TrimSpace(cookie) == "" {
		return fmt.Errorf("login finished without valid credentials, try again")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if platform == "bilibili" {
		a.cfg.Sources.Bilibili.Cookie = cookie
	} else if platform == "acfun" {
		a.cfg.Sources.AcFun.Cookie = cookie
	} else {
		a.cfg.Sources.Kuaishou.Cookie = cookie
	}
	if err := config.Save(a.runtime.ConfigPath, a.cfg); err != nil {
		return fmt.Errorf("login succeeded but the config could not be saved: %w", err)
	}
	a.sources.Apply(a.sourceSpecs(a.cfg))
	a.logger.Info("login credentials updated", "platform", platform)
	return nil
}
