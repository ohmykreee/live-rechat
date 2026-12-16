package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/i18n"
)

func isolatedConfigPath(t *testing.T) string {
	t.Helper()
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(strings.ToUpper(key), "LIVE_RECHAT_") {
			t.Setenv(key, "")
		}
	}
	return filepath.Join(t.TempDir(), "config.toml")
}

func TestPreviewLanguageUsesSelectedConfigWithoutWriting(t *testing.T) {
	path := isolatedConfigPath(t)
	t.Setenv("LIVE_RECHAT_CONFIG", path)
	if got := PreviewLanguage(Overrides{}); got != i18n.DetectLanguage() {
		t.Fatalf("missing config: expected system language, got %q", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("preview should leave the config absent, stat error = %v", err)
	}
	if err := os.WriteFile(path, []byte("[app]\nlanguage = 'ja'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := PreviewLanguage(Overrides{}); got != "ja" {
		t.Fatalf("language from environment-selected file = %q, want ja", got)
	}
	cli := filepath.Join(filepath.Dir(path), "cli.toml")
	const body = "[app]\nlanguage = 'zh-TW'\n"
	if err := os.WriteFile(cli, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := PreviewLanguage(Overrides{ConfigPath: cli}); got != "zh-Hant" {
		t.Fatalf("language from CLI-selected file = %q, want zh-Hant", got)
	}
	if data, err := os.ReadFile(cli); err != nil || string(data) != body {
		t.Fatalf("preview should not rewrite the language alias: data=%q err=%v", data, err)
	}
}

func TestZeroReorderWindowSurvivesRestart(t *testing.T) {
	path := isolatedConfigPath(t)
	cfg := Default()
	cfg.App.Language = "en"
	cfg.Middleware.ReorderWindowMS = 0
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, _, err := Load(Overrides{ConfigPath: path})
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Middleware.ReorderWindowMS; got != 0 {
		t.Fatalf("reorder_window_ms after restart = %d, want the saved value 0", got)
	}
}

func TestLoadRejectsOversizedOverlayFont(t *testing.T) {
	path := isolatedConfigPath(t)
	const body = "[app]\nlanguage = 'en'\n[consumers.web]\nfont_size = 72\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(Overrides{ConfigPath: path})
	if err == nil {
		t.Fatalf("accepted font_size = 72 (maximum 64), loaded %d", cfg.Consumers.Web.FontSize)
	}
	if !strings.Contains(err.Error(), "font_size") {
		t.Fatalf("expected an error identifying font_size, got %v", err)
	}
}

func TestRejectedFilterTypoLeavesConfigIntact(t *testing.T) {
	path := isolatedConfigPath(t)
	const body = `[app]
language = ""

# Hide chat on the overlay.
[consumers.web.filters.bilibili]
mesage = false
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := Load(Overrides{ConfigPath: path})
	if err == nil || !strings.Contains(err.Error(), "mesage") {
		t.Fatalf("expected an error identifying the misspelled filter, got %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != body {
		t.Fatal("loading a rejected configuration rewrote the user's TOML before the typo was fixed")
	}
}
