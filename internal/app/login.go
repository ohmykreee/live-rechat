package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"ohmykreee/live-rechat/internal/browser"
	"ohmykreee/live-rechat/internal/config"
)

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
	default:
		return fmt.Errorf("不支持的登录平台")
	}
	timeout := time.Duration(cfg.Browser.LoginTimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	profile := strings.TrimSpace(cfg.Browser.UserDataDir)
	if profile == "" {
		profile = filepath.Join(rt.DataDir, "browser-profile")
	}
	controller := browser.New(a.logger)
	cookie, err := controller.CaptureCookies(ctx, browser.Options{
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
		return fmt.Errorf("登录完成但没有获取到有效凭证，请重试")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if platform == "bilibili" {
		a.cfg.Sources.Bilibili.Cookie = cookie
	} else {
		a.cfg.Sources.Kuaishou.Cookie = cookie
	}
	if err := config.Save(a.runtime.ConfigPath, a.cfg); err != nil {
		return fmt.Errorf("登录成功但无法保存配置：%w", err)
	}
	a.sources.Apply(a.sourceSpecs(a.cfg))
	a.logger.Info("登录凭证已更新", "platform", platform)
	return nil
}
