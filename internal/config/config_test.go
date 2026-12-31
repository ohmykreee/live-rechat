package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/i18n"
)

const testPulseText = "Dungeonlab+pulse:35,1,8=0,20,0,1,1/0-1,20-0,40-0,60-0,80-0,100-1,100-1,100-1"

func TestDefaultConfigIsValid(t *testing.T) {
	cfg := Default()
	normalize(&cfg)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config should be valid: %v", err)
	}
	if cfg.Consumers.Webhook.TimeoutMS != webhookTimeoutDefault || cfg.Consumers.Webhook.Rules == nil {
		t.Fatalf("webhook defaults not normalized: %+v", cfg.Consumers.Webhook)
	}
	if cfg.Consumers.DGLab.MaxIntensity != DGLabMaxIntensityDefault || cfg.Consumers.DGLab.Rules == nil {
		t.Fatalf("dglab defaults not normalized: %+v", cfg.Consumers.DGLab)
	}
	if len(cfg.Consumers.DGLab.CustomWaveforms) != DGLabCustomWaveformCount {
		t.Fatalf("dglab custom waveform slots not normalized: %+v", cfg.Consumers.DGLab.CustomWaveforms)
	}
	if cfg.Server.AvatarConcurrency != avatarConcurrencyDefault {
		t.Fatalf("unexpected default avatar concurrency %d", cfg.Server.AvatarConcurrency)
	}
	if cfg.Consumers.Web.WSClientLimit != wsClientLimitDefault {
		t.Fatalf("unexpected default overlay websocket client limit %d", cfg.Consumers.Web.WSClientLimit)
	}
}

func TestKuaishouCompanionConfig(t *testing.T) {
	cfg := Default()
	cfg.Sources.Kuaishou.Enabled = true
	cfg.Sources.Kuaishou.Method = "companion"
	cfg.Sources.Kuaishou.Executable = `C:\Program Files\KwaiLive\bin\5.174.0.4155\kwailive.exe`
	normalize(&cfg)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("companion config should be valid: %v", err)
	}
	if cfg.Sources.Kuaishou.Executable == "" {
		t.Fatal("companion executable was lost")
	}
}

func TestValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"port", func(c *Config) { c.Server.Port = 0 }, "server port"},
		{"app theme", func(c *Config) { c.App.Theme = "sepia" }, "app theme"},
		{"web theme", func(c *Config) { c.Consumers.Web.Theme = "sepia" }, "overlay theme"},
		{"bilibili room", func(c *Config) { c.Sources.Bilibili.Enabled = true; c.Sources.Bilibili.Method = "web" }, "room id"},
		{"bilibili method", func(c *Config) { c.Sources.Bilibili.Enabled = true; c.Sources.Bilibili.Method = "invalid" }, "Bilibili method"},
		{"bilibili method while disabled", func(c *Config) { c.Sources.Bilibili.Enabled = false; c.Sources.Bilibili.Method = "invalid" }, "Bilibili method"},
		{"kuaishou method while disabled", func(c *Config) { c.Sources.Kuaishou.Enabled = false; c.Sources.Kuaishou.Method = "invalid" }, "Kuaishou method"},
		{"acfun method while disabled", func(c *Config) { c.Sources.AcFun.Enabled = false; c.Sources.AcFun.Method = "invalid" }, "AcFun method"},
		{"acfun room", func(c *Config) { c.Sources.AcFun.Enabled = true }, "AcFun"},
		{"acfun login without cookie", func(c *Config) {
			c.Sources.AcFun.Enabled = true
			c.Sources.AcFun.Method = "login"
			c.Sources.AcFun.Room = "40740702"
		}, "log in to AcFun"},
		{"youtube method while disabled", func(c *Config) { c.Sources.YouTube.Enabled = false; c.Sources.YouTube.Method = "invalid" }, "YouTube method"},
		{"twitch method while disabled", func(c *Config) { c.Sources.Twitch.Enabled = false; c.Sources.Twitch.Method = "invalid" }, "Twitch method"},
		{"kuaishou relay", func(c *Config) {
			c.Sources.Kuaishou.Enabled = true
			c.Sources.Kuaishou.Method = "relay"
			c.Sources.Kuaishou.RelayURL = "http://example.com"
		}, "Kuaishou relay URL"},
		{"osc value", func(c *Config) {
			c.Consumers.OSC.Enabled = true
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Param: "Gift", ValueType: "int", Value: "abc"}}
		}, "trigger value does not match the value type"},
		{"osc param", func(c *Config) {
			c.Consumers.OSC.Enabled = true
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Param: "Gift Trigger", ValueType: "bool", Value: "true"}}
		}, "parameter name"},
		{"osc amount", func(c *Config) {
			c.Consumers.OSC.Enabled = true
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Param: "Gift", ValueType: "bool", Value: "true", MinAmount: 9, MaxAmount: 2}}
		}, "minimum amount"},
		{"osc message regex required", func(c *Config) {
			c.Consumers.OSC.Enabled = true
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Kind: "message", Param: "Chat", ValueType: "bool", Value: "true"}}
		}, "chat messages require a regular expression"},
		{"osc invalid regex", func(c *Config) {
			c.Consumers.OSC.Enabled = true
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Kind: "paid_top", ContentRegex: "(", Param: "SC", ValueType: "bool", Value: "true"}}
		}, "invalid regular expression"},
		{"osc missing kind", func(c *Config) {
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Param: "Gift", ValueType: "bool", Value: "true"}}
		}, `OSC rule "x" has an invalid message kind`},
		{"highlight history", func(c *Config) { c.Consumers.Web.Highlight.History = 0 }, "highlight history"},
		{"highlight platform", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Kind: "gift"}}
		}, "must select at least one platform"},
		{"highlight kind", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Platforms: []string{"bilibili"}}}
		}, "invalid message kind"},
		{"highlight message regex", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Platforms: []string{"bilibili"}, Kind: "message"}}
		}, "chat messages require a regular expression"},
		{"highlight invalid regex", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Platforms: []string{"bilibili"}, Kind: "paid_top", ContentRegex: "("}}
		}, `highlight "x" has an invalid regular expression`},
		{"highlight amount", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Platforms: []string{"bilibili"}, Kind: "gift", MinAmount: 9, MaxAmount: 2}}
		}, "minimum amount must not exceed maximum amount"},
		{"webhook timeout", func(c *Config) { c.Consumers.Webhook.TimeoutMS = 10 }, "webhook timeout"},
		{"webhook url missing", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "gift"}}
		}, "missing a push URL"},
		{"webhook url scheme", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "gift", URL: "ftp://example.com/hook"}}
		}, "must have a push URL starting with http:// or https://"},
		{"webhook message regex", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "message", URL: "https://example.com/hook"}}
		}, "chat messages require a regular expression"},
		{"webhook invalid regex", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "paid_top", ContentRegex: "(", URL: "https://example.com/hook"}}
		}, "invalid regular expression"},
		{"webhook missing kind", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", URL: "https://example.com/hook"}}
		}, `webhook rule "x" has an invalid message kind`},
		{"webhook platform", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "gift", Platforms: []string{"douyu"}, URL: "https://example.com/hook"}}
		}, "invalid platform"},
		{"webhook amount", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "gift", MinAmount: 9, MaxAmount: 2, URL: "https://example.com/hook"}}
		}, "minimum amount must not exceed maximum amount"},
		{"dglab max intensity", func(c *Config) { c.Consumers.DGLab.MaxIntensity = DGLabMaxIntensityMax + 1 }, "maximum intensity"},
		{"dglab channel", func(c *Config) {
			c.Consumers.DGLab.Rules = []DGLabRule{{ID: "x", Name: "x", Kind: "gift", Channel: "C", Intensity: 10, DurationMS: 1000, Waveform: "breathe"}}
		}, "channel must be A or B"},
		{"dglab intensity", func(c *Config) {
			c.Consumers.DGLab.Rules = []DGLabRule{{ID: "x", Name: "x", Kind: "gift", Channel: "A", Intensity: 201, DurationMS: 1000, Waveform: "breathe"}}
		}, "intensity must be between 0 and 200"},
		{"dglab duration", func(c *Config) {
			c.Consumers.DGLab.Rules = []DGLabRule{{ID: "x", Name: "x", Kind: "gift", Channel: "A", Intensity: 10, DurationMS: 50, Waveform: "breathe"}}
		}, "duration must be between"},
		{"dglab waveform", func(c *Config) {
			c.Consumers.DGLab.Rules = []DGLabRule{{ID: "x", Name: "x", Kind: "gift", Channel: "A", Intensity: 10, DurationMS: 1000, Waveform: "unknown"}}
		}, "unknown waveform preset"},
		{"dglab custom waveform invalid", func(c *Config) {
			c.Consumers.DGLab.CustomWaveforms = []string{"not a pulse file", "", ""}
		}, "custom waveform 1 is invalid"},
		{"dglab custom waveform empty slot", func(c *Config) {
			c.Consumers.DGLab.Rules = []DGLabRule{{ID: "x", Name: "x", Kind: "gift", Channel: "A", Intensity: 10, DurationMS: 1000, Waveform: "custom2"}}
		}, "slot is empty"},
		{"dglab empty action", func(c *Config) {
			c.Consumers.DGLab.Rules = []DGLabRule{{ID: "x", Name: "x", Kind: "gift", Channel: "A", DurationMS: 1000}}
		}, "must set a waveform or an intensity"},
		{"dglab missing kind", func(c *Config) {
			c.Consumers.DGLab.Rules = []DGLabRule{{ID: "x", Name: "x", Channel: "A", Intensity: 10, DurationMS: 1000, Waveform: "breathe"}}
		}, `dglab rule "x" has an invalid message kind`},
		{"dglab message regex", func(c *Config) {
			c.Consumers.DGLab.Rules = []DGLabRule{{ID: "x", Name: "x", Kind: "message", Channel: "A", Intensity: 10, DurationMS: 1000, Waveform: "breathe"}}
		}, "chat messages require a regular expression"},
		{"dglab invalid regex", func(c *Config) {
			c.Consumers.DGLab.Rules = []DGLabRule{{ID: "x", Name: "x", Kind: "paid_top", ContentRegex: "(", Channel: "A", Intensity: 10, DurationMS: 1000, Waveform: "breathe"}}
		}, "invalid regular expression"},
		{"dglab platform", func(c *Config) {
			c.Consumers.DGLab.Rules = []DGLabRule{{ID: "x", Name: "x", Kind: "gift", Platforms: []string{"douyu"}, Channel: "A", Intensity: 10, DurationMS: 1000, Waveform: "breathe"}}
		}, "invalid platform"},
		{"persist queue fsync", func(c *Config) { c.Middleware.PersistQueueFsyncMS = -1 }, "persist_queue_fsync_ms"},
		{"persist queue fsync too large", func(c *Config) { c.Middleware.PersistQueueFsyncMS = PersistQueueFsyncMaxMS + 1 }, "persist_queue_fsync_ms"},
		{"reorder window negative", func(c *Config) { c.Middleware.ReorderWindowMS = -1 }, "reorder_window_ms"},
		{"reorder window too large", func(c *Config) { c.Middleware.ReorderWindowMS = reorderWindowMSMax + 1 }, "reorder_window_ms"},
		{"history size too small", func(c *Config) { c.Middleware.HistorySize = 0 }, "history_size"},
		{"history size too large", func(c *Config) { c.Middleware.HistorySize = historySizeMax + 1 }, "history_size"},
		{"overlay max messages too large", func(c *Config) { c.Consumers.Web.MaxMessages = maxMessagesMax + 1 }, "max_messages"},
		{"overlay max messages exceed history size", func(c *Config) {
			c.Middleware.HistorySize = 10
			c.Consumers.Web.MaxMessages = 11
		}, "max_messages must not exceed history_size"},
		{"present ttl too large", func(c *Config) { c.Consumers.Web.PresentTTLSeconds = presenceTTLSecondsMax + 1 }, "present_ttl_seconds"},
		{"present limit too large", func(c *Config) { c.Consumers.Web.PresentLimit = presentLimitMax + 1 }, "present_limit"},
		{"avatar concurrency zero", func(c *Config) { c.Server.AvatarConcurrency = 0 }, "avatar_concurrency must be between 1 and"},
		{"avatar concurrency negative", func(c *Config) { c.Server.AvatarConcurrency = -1 }, "avatar_concurrency must be between 1 and"},
		{"avatar concurrency too large", func(c *Config) { c.Server.AvatarConcurrency = avatarConcurrencyMax + 1 }, "avatar_concurrency"},
		{"ws client limit zero", func(c *Config) { c.Consumers.Web.WSClientLimit = 0 }, "ws_client_limit must be between 1 and"},
		{"ws client limit negative", func(c *Config) { c.Consumers.Web.WSClientLimit = -1 }, "ws_client_limit must be between 1 and"},
		{"ws client limit too large", func(c *Config) { c.Consumers.Web.WSClientLimit = wsClientLimitMax + 1 }, "ws_client_limit"},
		{"font size too large", func(c *Config) { c.Consumers.Web.FontSize = fontSizeMax + 1 }, "font_size"},
		{"filter platform", func(c *Config) { c.Consumers.Web.Filters["douyu"] = map[string]bool{"message": true} }, "unknown platform"},
		{"filter kind", func(c *Config) { c.Consumers.Web.Filters["bilibili"]["reaction"] = true }, "unknown message kind"},
		{"highlight amount not finite", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Platforms: []string{"bilibili"}, Kind: "gift", MinAmount: math.NaN()}}
		}, "finite number"},
		{"osc amount not finite", func(c *Config) {
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Param: "Gift", ValueType: "bool", Value: "true", MaxAmount: math.Inf(1)}}
		}, "finite number"},
		{"webhook amount not finite", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", URL: "https://example.com/hook", MinAmount: math.NaN()}}
		}, "finite number"},
		{"demo interval too large", func(c *Config) { c.Sources.Demo.IntervalSeconds = demoIntervalSecondsMax + 1 }, "demo interval"},
		{"osc reset timeout too large", func(c *Config) {
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Param: "Gift", ValueType: "bool", Value: "true", ResetAfterMS: resetAfterMSMax + 1}}
		}, "reset timeout"},
		{"osc port while disabled", func(c *Config) { c.Consumers.OSC.Enabled = false; c.Consumers.OSC.Port = 70000 }, "OSC port"},
		{"osc host empty", func(c *Config) { c.Consumers.OSC.Enabled = true; c.Consumers.OSC.Host = "  " }, "OSC host"},
		{"login timeout too large", func(c *Config) { c.Browser.LoginTimeoutMS = loginTimeoutMSMax + 1 }, "login_timeout_ms"},
		{"browser debug port", func(c *Config) { c.Browser.DebugPort = 70000 }, "debug_port"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := Default()
			test.mutate(&cfg)
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected error containing %q, got %v", test.want, err)
			}
		})
	}
}

func TestNumericSettingBoundsAreAccepted(t *testing.T) {
	cfg := Default()
	cfg.Middleware.ReorderWindowMS = reorderWindowMSMax
	cfg.Middleware.HistorySize = historySizeMax
	cfg.Sources.Demo.IntervalSeconds = demoIntervalSecondsMax
	cfg.Consumers.Web.MaxMessages = maxMessagesMax
	cfg.Consumers.Web.PresentTTLSeconds = presenceTTLSecondsMax
	cfg.Consumers.Web.PresentLimit = presentLimitMax
	cfg.Server.AvatarConcurrency = avatarConcurrencyMax
	cfg.Consumers.Web.WSClientLimit = wsClientLimitMax
	cfg.Consumers.Web.FontSize = fontSizeMax
	cfg.Consumers.Web.Highlight.History = webHighlightHistoryMax
	cfg.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Kind: "gift", Param: "Gift", ValueType: "bool", Value: "true", ResetAfterMS: resetAfterMSMax}}
	cfg.Consumers.Webhook.TimeoutMS = webhookTimeoutMax
	cfg.Browser.LoginTimeoutMS = loginTimeoutMSMax
	if err := cfg.Validate(); err != nil {
		t.Fatalf("upper bounds should be accepted: %v", err)
	}
	// The bounds exist so these conversions cannot overflow into a negative
	// duration, which would switch timers off or make them fire immediately.
	if time.Duration(cfg.Middleware.ReorderWindowMS)*time.Millisecond <= 0 {
		t.Fatal("reorder window overflows time.Duration at its upper bound")
	}
	if time.Duration(cfg.Browser.LoginTimeoutMS)*time.Millisecond <= 0 {
		t.Fatal("login timeout overflows time.Duration at its upper bound")
	}
	if time.Duration(cfg.Consumers.OSC.Rules[0].ResetAfterMS)*time.Millisecond <= 0 {
		t.Fatal("OSC reset timeout overflows time.Duration at its upper bound")
	}
	if time.Duration(cfg.Consumers.Web.PresentTTLSeconds)*time.Second <= 0 {
		t.Fatal("present TTL overflows time.Duration at its upper bound")
	}
	if time.Duration(cfg.Sources.Demo.IntervalSeconds)*time.Second <= 0 {
		t.Fatal("demo interval overflows time.Duration at its upper bound")
	}
	minimum := Default()
	minimum.Server.AvatarConcurrency = 1
	minimum.Consumers.Web.WSClientLimit = 1
	if err := minimum.Validate(); err != nil {
		t.Fatalf("minimum limits should be accepted: %v", err)
	}
}

func TestOverlayMaxMessagesMayEqualHistorySize(t *testing.T) {
	cfg := Default()
	cfg.Middleware.HistorySize = 10
	cfg.Consumers.Web.MaxMessages = 10
	if err := cfg.Validate(); err != nil {
		t.Fatalf("message limit equal to history size should be accepted: %v", err)
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	dataDir := filepath.Join(dir, "custom-data")
	cfg, rt, err := Load(Overrides{
		ConfigPath: configPath,
		DataDir:    dataDir,
		PortSet:    true,
		Port:       19001,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !rt.CreatedConfig {
		t.Fatal("expected a default config file to be created")
	}
	if cfg.Server.Port != 19001 {
		t.Fatalf("CLI port override not applied: %d", cfg.Server.Port)
	}
	if rt.DataDir != dataDir {
		t.Fatalf("unexpected data dir %q", rt.DataDir)
	}
	if rt.DatabasePath != filepath.Join(dataDir, "live-rechat.db") {
		t.Fatalf("unexpected db path %q", rt.DatabasePath)
	}
	if cfg.Storage.DataDir != "" || cfg.Storage.DatabasePath != "" {
		t.Fatalf("resolved paths must stay out of the config struct: %+v", cfg.Storage)
	}
	for _, path := range []string{configPath, dataDir, rt.DatabasePath} {
		if path == rt.DatabasePath {
			if _, err := os.Stat(filepath.Dir(path)); err != nil {
				t.Fatalf("database dir missing: %v", err)
			}
			continue
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing %s: %v", path, err)
		}
	}

	var persisted Config
	if _, err := toml.DecodeFile(configPath, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Sources.Bilibili.Method == "" || persisted.SchemaVersion == 0 {
		t.Fatalf("unexpected persisted config: %+v", persisted)
	}
	if persisted.Storage.DataDir != "" || persisted.Storage.DatabasePath != "" {
		t.Fatalf("startup overrides must not be persisted: %+v", persisted.Storage)
	}

	cfg.Sources.Bilibili.Method = "official"
	cfg.Sources.Bilibili.IdentityCode = "secret"
	if err := Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	var reloaded Config
	if _, err := toml.DecodeFile(configPath, &reloaded); err != nil {
		t.Fatal(err)
	}
	if reloaded.Sources.Bilibili.IdentityCode != "secret" {
		t.Fatal("saved value not reloaded")
	}
}

func TestStoragePathPriorityAndPersistence(t *testing.T) {
	t.Setenv("LIVE_RECHAT_DATA_DIR", "")
	t.Setenv("LIVE_RECHAT_DB_PATH", "")
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	body := "[storage]\ndata_dir = \"custom-data\"\ndatabase_path = \"db/custom.db\"\n"
	if err := os.WriteFile(configPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	// A value in the file wins over the default location next to config.toml.
	cfg, rt, err := Load(Overrides{ConfigPath: configPath})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "custom-data"); rt.DataDir != want {
		t.Fatalf("data dir = %q, want %q", rt.DataDir, want)
	}
	if want := filepath.Join(dir, "custom-data", "db", "custom.db"); rt.DatabasePath != want {
		t.Fatalf("database path = %q, want %q", rt.DatabasePath, want)
	}
	if cfg.Storage.DataDir != "custom-data" || cfg.Storage.DatabasePath != "db/custom.db" {
		t.Fatalf("loaded values changed in memory: %+v", cfg.Storage)
	}

	// Environment and CLI values win for this run without touching the file.
	envData := filepath.Join(dir, "env-data")
	cliDB := filepath.Join(dir, "cli.db")
	t.Setenv("LIVE_RECHAT_DATA_DIR", envData)
	cfg, rt, err = Load(Overrides{ConfigPath: configPath, DatabasePath: cliDB})
	if err != nil {
		t.Fatal(err)
	}
	if rt.DataDir != envData {
		t.Fatalf("environment should win over the file: %q", rt.DataDir)
	}
	if rt.DatabasePath != cliDB {
		t.Fatalf("CLI should win over the file: %q", rt.DatabasePath)
	}
	if cfg.Storage.DataDir != "custom-data" || cfg.Storage.DatabasePath != "db/custom.db" {
		t.Fatalf("overrides leaked into the config struct: %+v", cfg.Storage)
	}
	if err := Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	var persisted Config
	if _, err := toml.DecodeFile(configPath, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Storage.DataDir != "custom-data" || persisted.Storage.DatabasePath != "db/custom.db" {
		t.Fatalf("overrides were written to the config file: %+v", persisted.Storage)
	}
}

func TestPersistQueueDefaultsAndOverrides(t *testing.T) {
	cfg := Default()
	if cfg.Middleware.PersistQueue {
		t.Fatal("queue persistence must be off by default")
	}
	if cfg.Middleware.PersistQueueFsyncMS != PersistQueueFsyncDefaultMS {
		t.Fatalf("unexpected default sync interval %d", cfg.Middleware.PersistQueueFsyncMS)
	}

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	t.Setenv("LIVE_RECHAT_PERSIST_QUEUE", "true")
	cfg, rt, err := Load(Overrides{ConfigPath: configPath})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Middleware.PersistQueue {
		t.Fatal("environment should enable queue persistence")
	}
	if !containsOverride(rt.Overrides, "middleware.persist_queue (env)") {
		t.Fatalf("environment override not recorded: %v", rt.Overrides)
	}

	disabled := false
	cfg, rt, err = Load(Overrides{ConfigPath: configPath, PersistQueue: &disabled})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Middleware.PersistQueue {
		t.Fatal("the command line should win over the environment")
	}
	if !containsOverride(rt.Overrides, "middleware.persist_queue (cli)") {
		t.Fatalf("command line override not recorded: %v", rt.Overrides)
	}
}

func containsOverride(overrides []string, want string) bool {
	for _, value := range overrides {
		if value == want {
			return true
		}
	}
	return false
}

func TestEnvironmentAndCLIPrecedence(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	t.Setenv("LIVE_RECHAT_HOST", "0.0.0.0")
	t.Setenv("LIVE_RECHAT_PORT", "18000")
	port := 18001
	cfg, _, err := Load(Overrides{ConfigPath: configPath, PortSet: true, Port: port})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Host != "0.0.0.0" {
		t.Fatalf("environment host not applied: %q", cfg.Server.Host)
	}
	if cfg.Server.Port != 18001 {
		t.Fatalf("CLI should win over environment: %d", cfg.Server.Port)
	}
}

func TestHostIsLoopback(t *testing.T) {
	if !HostIsLoopback("127.0.0.1") || !HostIsLoopback("localhost") || !HostIsLoopback("::1") {
		t.Fatal("expected loopback addresses")
	}
	if HostIsLoopback("0.0.0.0") || HostIsLoopback("192.168.1.5") {
		t.Fatal("unexpected loopback address")
	}
}

func TestFilterDefaults(t *testing.T) {
	cfg := Default()
	if cfg.FiltersFor("bilibili", domain.KindMessage) != true {
		t.Fatal("messages should be shown by default")
	}
	if cfg.FiltersFor("bilibili", domain.KindInteraction) != false {
		t.Fatal("high-frequency interactions should be hidden by default")
	}
}

func TestExampleConfig(t *testing.T) {
	var cfg Config
	meta, err := toml.DecodeFile(filepath.Join("..", "..", "config.example.toml"), &cfg)
	if err != nil {
		t.Fatal(err)
	}
	if unknown := meta.Undecoded(); len(unknown) != 0 {
		t.Fatalf("example config has keys the program no longer knows: %v", unknown)
	}
	normalize(&cfg)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("example config should be valid: %v", err)
	}
	if cfg.Server.Port != DefaultPort {
		t.Fatalf("unexpected example port %d", cfg.Server.Port)
	}
}

func TestDefaultConfigMatchesExample(t *testing.T) {
	cfg := Default()
	normalize(&cfg)
	var example Config
	if _, err := toml.DecodeFile(filepath.Join("..", "..", "config.example.toml"), &example); err != nil {
		t.Fatal(err)
	}
	normalize(&example)
	// app_id and sign_url are optional overrides; the example may carry values,
	// so they are skipped when comparing against the default config.
	cfg.Sources.Bilibili.AppID = ""
	cfg.Sources.Bilibili.SignURL = ""
	example.Sources.Bilibili.AppID = ""
	example.Sources.Bilibili.SignURL = ""
	if !reflect.DeepEqual(cfg, example) {
		t.Fatalf("default config differs from the example config:\ndefault: %+v\nexample: %+v", cfg, example)
	}
}

func TestConfigSchemaVersionLoad(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
	}{
		{"explicit current", "schema_version = 1\n\n[app]\n  language = \"en\"\n"},
		{"missing version", "[app]\n  language = \"en\"\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.toml")
			if err := os.WriteFile(path, []byte(test.body), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, _, err := Load(Overrides{ConfigPath: path, DataDir: filepath.Join(dir, "data")})
			if err != nil {
				t.Fatal(err)
			}
			if cfg.SchemaVersion != schemaVersion {
				t.Fatalf("schema_version = %d, want %d", cfg.SchemaVersion, schemaVersion)
			}
		})
	}

	for _, test := range []struct {
		name string
		body string
	}{
		{"zero", "schema_version = 0\n"},
		{"negative", "schema_version = -1\n"},
		{"newer", "schema_version = 2\n"},
		{"far future", "schema_version = 99\n"},
		{"wrong type", "schema_version = \"1\"\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.toml")
			body := test.body + "\n[app]\n  language = \"en\"\n"
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, _, err := Load(Overrides{ConfigPath: path, DataDir: filepath.Join(dir, "data")})
			if err == nil || !strings.Contains(err.Error(), "schema_version") {
				t.Fatalf("expected a schema_version error, got %v", err)
			}
			after, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(after) != body {
				t.Fatalf("rejected load rewrote the config file:\n%s", after)
			}
		})
	}
}

func TestConfigSchemaVersionIsNotNormalized(t *testing.T) {
	for _, version := range []int{0, -1, 2} {
		cfg := Default()
		cfg.SchemaVersion = version
		normalize(&cfg)
		if cfg.SchemaVersion != version {
			t.Fatalf("normalize changed schema_version from %d to %d", version, cfg.SchemaVersion)
		}
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "schema_version") {
			t.Fatalf("schema_version %d should fail validation, got %v", version, err)
		}
	}
}

func TestGeneratedDefaultConfigOmitsBilibiliOfficialOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	cfg, _, err := Load(Overrides{ConfigPath: path, DataDir: filepath.Join(dir, "data")})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Sources.Bilibili.AppID != "" || cfg.Sources.Bilibili.SignURL != "" {
		t.Fatalf("new config should leave official overrides empty: %+v", cfg.Sources.Bilibili)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"app_id", "sign_url"} {
		if strings.Contains(string(body), key) {
			t.Fatalf("generated config should omit %s", key)
		}
	}
}

func TestBilibiliOfficialConfigAcceptsDefaultAndOverrideValues(t *testing.T) {
	cfg := Default()
	cfg.Sources.Bilibili.Enabled = true
	cfg.Sources.Bilibili.Method = "official"
	cfg.Sources.Bilibili.IdentityCode = "test-identity-code"
	normalize(&cfg)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("empty official overrides should use the built-in values: %v", err)
	}

	cfg.Sources.Bilibili.AppID = " 123456 "
	cfg.Sources.Bilibili.SignURL = " https://signer.example/sign "
	normalize(&cfg)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("custom official overrides should be valid: %v", err)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	var loaded Config
	if _, err := toml.DecodeFile(path, &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.Sources.Bilibili.AppID != "123456" || loaded.Sources.Bilibili.SignURL != "https://signer.example/sign" {
		t.Fatalf("custom official overrides were not saved: %+v", loaded.Sources.Bilibili)
	}

	cfg.Sources.Bilibili.SignURL = "not a url"
	normalize(&cfg)
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "signing service URL is invalid") {
		t.Fatalf("invalid custom signing service URL should fail validation, got %v", err)
	}
}

func TestUnknownConfigKeyStopsLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	body := "schema_version = 1\n\n[app]\n  theme = \"auto\"\n  keep_history = false\n\n[[consumers.osc.rules]]\n  id = \"rule-1\"\n  nonsense = 1\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := Load(Overrides{ConfigPath: path, DataDir: filepath.Join(dir, "data")})
	if err == nil {
		t.Fatal("unknown keys should stop the load")
	}
	for _, want := range []string{"unknown keys", "app.keep_history", "consumers.osc.rules.nonsense"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error should mention %q, got %v", want, err)
		}
	}
}

func TestOutOfRangeIntegersStopLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	body := "schema_version = 1\n\n[middleware]\n  history_size = 50001\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := Load(Overrides{ConfigPath: path, DataDir: filepath.Join(dir, "data")})
	if err == nil || !strings.Contains(err.Error(), "history_size must be between 1 and 50000") {
		t.Fatalf("out-of-range history size should stop the load, got %v", err)
	}
}

func TestHighlightRoundTrip(t *testing.T) {
	cfg := Default()
	cfg.Consumers.Web.Highlight = WebHighlightConfig{
		Enabled: true, History: 3,
		Rules: []WebHighlightRule{{
			ID: "gift", Name: "high value gift", Enabled: true,
			Platforms: []string{"bilibili"}, Kind: "gift", MappingID: "mapping-gift",
			MinAmount: 10, MaxAmount: 100,
		}},
	}
	normalize(&cfg)
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	var loaded Config
	if _, err := toml.DecodeFile(path, &loaded); err != nil {
		t.Fatal(err)
	}
	highlight := loaded.Consumers.Web.Highlight
	if !highlight.Enabled || highlight.History != 3 || len(highlight.Rules) != 1 {
		t.Fatalf("unexpected highlight config: %+v", highlight)
	}
	rule := highlight.Rules[0]
	if rule.ID != "gift" || rule.Kind != "gift" || rule.MinAmount != 10 || rule.MaxAmount != 100 {
		t.Fatalf("unexpected highlight rule: %+v", rule)
	}
}

func TestOSCScopesRoundTrip(t *testing.T) {
	cfg := Default()
	cfg.Consumers.OSC.Rules = []OSCRule{{
		ID: "multi", Name: "multi", Param: "Gift", ValueType: "bool", Value: "true",
		Platforms: []string{"bilibili", "kuaishou"}, Kind: "gift",
	}}
	normalize(&cfg)
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	var loaded Config
	if _, err := toml.DecodeFile(path, &loaded); err != nil {
		t.Fatal(err)
	}
	rule := loaded.Consumers.OSC.Rules[0]
	if len(rule.Platforms) != 2 || rule.Platforms[0] != "bilibili" || rule.Platforms[1] != "kuaishou" {
		t.Fatalf("unexpected platforms after round trip: %#v", rule.Platforms)
	}
	if rule.Kind != "gift" {
		t.Fatalf("unexpected kind after round trip: %q", rule.Kind)
	}
}

func TestWebhookRoundTrip(t *testing.T) {
	cfg := Default()
	cfg.Consumers.Webhook = WebhookConfig{
		Enabled: true, TimeoutMS: 3000,
		Rules: []WebhookRule{{
			ID: "hook", Name: "gift push", Enabled: true,
			Platforms: []string{"bilibili", "kuaishou"}, Kind: "gift",
			MappingID: "mapping-gift", MinAmount: 10, MaxAmount: 100,
			URL: "https://example.com/hook?token=secret",
		}},
	}
	normalize(&cfg)
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	var loaded Config
	if _, err := toml.DecodeFile(path, &loaded); err != nil {
		t.Fatal(err)
	}
	hook := loaded.Consumers.Webhook
	if !hook.Enabled || hook.TimeoutMS != 3000 || len(hook.Rules) != 1 {
		t.Fatalf("unexpected webhook config: %+v", hook)
	}
	rule := hook.Rules[0]
	if rule.URL != "https://example.com/hook?token=secret" || rule.Kind != "gift" || len(rule.Platforms) != 2 {
		t.Fatalf("unexpected webhook rule: %+v", rule)
	}

	redacted := cfg.Redacted()
	if redacted.Consumers.Webhook.Rules[0].URL != "configured" {
		t.Fatalf("webhook url was not redacted: %+v", redacted.Consumers.Webhook.Rules[0])
	}
	if cfg.Consumers.Webhook.Rules[0].URL != "https://example.com/hook?token=secret" {
		t.Fatal("redaction must not mutate the original config")
	}
}

func TestDGLabRoundTrip(t *testing.T) {
	cfg := Default()
	cfg.Consumers.DGLab = DGLabConfig{
		Enabled: true, MaxIntensity: 60,
		CustomWaveforms: []string{testPulseText, "", ""},
		Rules: []DGLabRule{{
			ID: "shock", Name: "gift shock", Enabled: true,
			Platforms: []string{"bilibili"}, Kind: "gift", DeviceSlots: []string{"slot-a"}, Channel: "b",
			Intensity: 25, DurationMS: 2500, Waveform: "custom1",
		}},
	}
	normalize(&cfg)
	if rule := cfg.Consumers.DGLab.Rules[0]; rule.Channel != "B" {
		t.Fatalf("channel was not normalized: %q", rule.Channel)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	var loaded Config
	if _, err := toml.DecodeFile(path, &loaded); err != nil {
		t.Fatal(err)
	}
	dglab := loaded.Consumers.DGLab
	if !dglab.Enabled || dglab.MaxIntensity != 60 || len(dglab.Rules) != 1 {
		t.Fatalf("unexpected dglab config: %+v", dglab)
	}
	if got := dglab.CustomWaveform(0); got != testPulseText {
		t.Fatalf("custom waveform = %q, want %q", got, testPulseText)
	}
	rule := dglab.Rules[0]
	if len(rule.DeviceSlots) != 1 || rule.DeviceSlots[0] != "slot-a" || rule.Channel != "B" || rule.Intensity != 25 || rule.DurationMS != 2500 || rule.Waveform != "custom1" {
		t.Fatalf("unexpected dglab rule: %+v", rule)
	}
	if err := loaded.Validate(); err != nil {
		t.Fatalf("loaded dglab config should be valid: %v", err)
	}
}

func TestDGLabCustomWaveformValidation(t *testing.T) {
	cfg := Default()
	cfg.Consumers.DGLab.CustomWaveforms = []string{testPulseText, "", ""}
	cfg.Consumers.DGLab.Rules = []DGLabRule{{
		ID: "x", Name: "x", Kind: "gift", Channel: "A", Intensity: 10, DurationMS: 1000, Waveform: "custom1",
	}}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid custom waveform rejected: %v", err)
	}
	if !cfg.Consumers.DGLab.WaveformValid("custom1") || cfg.Consumers.DGLab.WaveformValid("custom2") {
		t.Fatal("custom waveform availability is wrong")
	}
	if cfg.Consumers.DGLab.WaveformValid("custom4") || cfg.Consumers.DGLab.WaveformValid("steady") != true {
		t.Fatal("waveform validation must accept built-ins and reject unknown slots")
	}
}

func TestServerValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"log level", func(c *Config) { c.App.LogLevel = "verbose" }, "log level"},
		{"trusted proxy", func(c *Config) { c.Server.TrustedProxies = "127.0.0.1, nope" }, "trusted reverse proxy"},
		{"https without certificate", func(c *Config) { c.Server.HTTPS = true }, "before enabling HTTPS"},
		{"certificate without key", func(c *Config) { c.Server.TLSCertPEM = "cert" }, "import the certificate and private key together"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := Default()
			test.mutate(&cfg)
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected error containing %q, got %v", test.want, err)
			}
		})
	}
}

func TestHTTPSConfig(t *testing.T) {
	certPEM, keyPEM := testCertificate(t, "example.com")
	cfg := Default()
	cfg.Server.HTTPS = true
	cfg.Server.TLSCertPEM = certPEM
	cfg.Server.TLSKeyPEM = keyPEM
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid certificate should pass: %v", err)
	}
	if got := cfg.BaseURL(); !strings.HasPrefix(got, "https://127.0.0.1:") {
		t.Fatalf("unexpected HTTPS base URL: %q", got)
	}
	domains := CertificateDomains(certPEM)
	if len(domains) != 2 || domains[0] != "example.com" || domains[1] != "www.example.com" {
		t.Fatalf("unexpected certificate domains: %#v", domains)
	}
	redacted := cfg.Redacted()
	if redacted.Server.TLSCertPEM != "configured" || redacted.Server.TLSKeyPEM != "configured" {
		t.Fatalf("certificate material was not redacted: %+v", redacted.Server)
	}
}

func TestMismatchedKeyIsRejected(t *testing.T) {
	certPEM, _ := testCertificate(t, "example.com")
	_, otherKey := testCertificate(t, "other.example.com")
	cfg := Default()
	cfg.Server.HTTPS = true
	cfg.Server.TLSCertPEM = certPEM
	cfg.Server.TLSKeyPEM = otherKey
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "do not match") {
		t.Fatalf("expected mismatched key error, got %v", err)
	}
}

func TestHTTPSFiles(t *testing.T) {
	certPEM, keyPEM := testCertificate(t, "files.example.com")
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, []byte(certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte(keyPEM), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := Default()
	cfg.Server.HTTPS = true
	cfg.Server.TLSCertFile = certPath
	cfg.Server.TLSKeyFile = keyPath
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid certificate files should pass: %v", err)
	}
	materialCert, materialKey, err := cfg.TLSMaterial()
	if err != nil || string(materialCert) != certPEM || string(materialKey) != keyPEM {
		t.Fatalf("unexpected tls material: %v", err)
	}

	configPath := filepath.Join(dir, "config.toml")
	if err := Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "tls_cert_file") || strings.Contains(string(data), certPath) {
		t.Fatalf("certificate file path must not be written to config:\n%s", data)
	}
}

func TestTLSFileValidation(t *testing.T) {
	certPEM, _ := testCertificate(t, "example.com")
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	if err := os.WriteFile(certPath, []byte(certPEM), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := Default()
	cfg.Server.HTTPS = true
	cfg.Server.TLSCertFile = certPath
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "files together") {
		t.Fatalf("expected missing key file error, got %v", err)
	}

	cfg.Server.TLSKeyFile = filepath.Join(dir, "missing.pem")
	err = cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "cannot read private key file") {
		t.Fatalf("expected unreadable key file error, got %v", err)
	}
}

func TestLoadTLSFileOverrides(t *testing.T) {
	certPEM, keyPEM := testCertificate(t, "example.com")
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, []byte(certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte(keyPEM), 0o600); err != nil {
		t.Fatal(err)
	}

	enabled := true
	tests := []struct {
		name      string
		env       map[string]string
		overrides Overrides
	}{
		{
			name: "environment",
			env: map[string]string{
				"LIVE_RECHAT_HTTPS":    "true",
				"LIVE_RECHAT_TLS_CERT": certPath,
				"LIVE_RECHAT_TLS_KEY":  keyPath,
			},
		},
		{
			name:      "command line",
			overrides: Overrides{HTTPS: &enabled, TLSCertFile: certPath, TLSKeyFile: keyPath},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for key, value := range test.env {
				t.Setenv(key, value)
			}
			workDir := t.TempDir()
			configPath := filepath.Join(workDir, "config.toml")
			overrides := test.overrides
			overrides.ConfigPath = configPath
			overrides.DataDir = filepath.Join(workDir, "data")
			cfg, rt, err := Load(overrides)
			if err != nil {
				t.Fatal(err)
			}
			if !cfg.Server.HTTPS || cfg.Server.TLSCertFile != certPath || cfg.Server.TLSKeyFile != keyPath {
				t.Fatalf("tls file overrides not applied: %+v", cfg.Server)
			}
			found := false
			for _, item := range rt.Overrides {
				if strings.Contains(item, "server.tls_cert_file") {
					found = true
				}
			}
			if !found {
				t.Fatalf("tls file override not recorded: %#v", rt.Overrides)
			}
			data, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "tls_cert_file") {
				t.Fatalf("certificate file path must not be written to config:\n%s", data)
			}
		})
	}
}

func testCertificate(t *testing.T, commonName string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: commonName},
		DNSNames:     []string{commonName, "www." + commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return string(certPEM), string(keyPEM)
}

func TestLogLevelTOMLName(t *testing.T) {
	cfg := Default()
	cfg.App.LogLevel = "warn"
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	var saved Config
	meta, err := toml.DecodeFile(path, &saved)
	if err != nil {
		t.Fatal(err)
	}
	if !meta.IsDefined("app", "loglevel") || saved.App.LogLevel != "warn" {
		t.Fatalf("expected app.loglevel = warn, got %q", saved.App.LogLevel)
	}
}

func TestYouTubeAndTwitchConfig(t *testing.T) {
	cfg := Default()
	cfg.Sources.YouTube.Enabled = true
	cfg.Sources.YouTube.Method = "official"
	cfg.Sources.YouTube.Target = "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	cfg.Sources.YouTube.APIKey = "key"
	cfg.Sources.Twitch.Enabled = true
	cfg.Sources.Twitch.Method = "eventsub"
	cfg.Sources.Twitch.Channel = "somebody"
	cfg.Sources.Twitch.ClientID = "client"
	cfg.Sources.Twitch.AccessToken = "token"
	normalize(&cfg)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("youtube and twitch config should be valid: %v", err)
	}
	if cfg.Sources.YouTube.PollIntervalMS != 5000 {
		t.Fatalf("poll interval = %d", cfg.Sources.YouTube.PollIntervalMS)
	}
}

func TestYouTubeAndTwitchValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"youtube method", func(c *Config) {
			c.Sources.YouTube.Enabled = true
			c.Sources.YouTube.Method = "invalid"
			c.Sources.YouTube.Target = "dQw4w9WgXcQ"
		}, "YouTube method"},
		{"youtube target", func(c *Config) {
			c.Sources.YouTube.Enabled = true
			c.Sources.YouTube.Method = "web"
			c.Sources.YouTube.Target = ""
		}, "enter a YouTube video"},
		{"youtube key", func(c *Config) {
			c.Sources.YouTube.Enabled = true
			c.Sources.YouTube.Method = "official"
			c.Sources.YouTube.Target = "dQw4w9WgXcQ"
			c.Sources.YouTube.APIKey = ""
		}, "YouTube Data API key"},
		{"twitch method", func(c *Config) {
			c.Sources.Twitch.Enabled = true
			c.Sources.Twitch.Method = "invalid"
			c.Sources.Twitch.Channel = "somebody"
			c.Sources.Twitch.AccessToken = "token"
		}, "Twitch method"},
		{"twitch channel", func(c *Config) {
			c.Sources.Twitch.Enabled = true
			c.Sources.Twitch.Method = "irc"
			c.Sources.Twitch.Channel = ""
			c.Sources.Twitch.AccessToken = "token"
		}, "Twitch channel"},
		{"twitch token", func(c *Config) {
			c.Sources.Twitch.Enabled = true
			c.Sources.Twitch.Method = "irc"
			c.Sources.Twitch.Channel = "somebody"
		}, "Twitch access token"},
		{"twitch client id", func(c *Config) {
			c.Sources.Twitch.Enabled = true
			c.Sources.Twitch.Method = "eventsub"
			c.Sources.Twitch.Channel = "somebody"
			c.Sources.Twitch.AccessToken = "token"
		}, "application client ID"},
	}
	for _, test := range tests {
		cfg := Default()
		test.mutate(&cfg)
		normalize(&cfg)
		err := cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error = %v, want containing %q", test.name, err, test.want)
		}
	}
}

func TestRedactedHidesAllCredentials(t *testing.T) {
	const secret = "credential-secret"
	cases := []struct {
		name string
		set  func(*Config)
		get  func(Config) string
	}{
		{
			name: "bilibili cookie",
			set:  func(c *Config) { c.Sources.Bilibili.Cookie = secret },
			get:  func(c Config) string { return c.Sources.Bilibili.Cookie },
		},
		{
			name: "bilibili identity code",
			set:  func(c *Config) { c.Sources.Bilibili.IdentityCode = secret },
			get:  func(c Config) string { return c.Sources.Bilibili.IdentityCode },
		},
		{
			name: "kuaishou cookie",
			set:  func(c *Config) { c.Sources.Kuaishou.Cookie = secret },
			get:  func(c Config) string { return c.Sources.Kuaishou.Cookie },
		},
		{
			name: "kuaishou relay token",
			set:  func(c *Config) { c.Sources.Kuaishou.RelayToken = secret },
			get:  func(c Config) string { return c.Sources.Kuaishou.RelayToken },
		},
		{
			name: "acfun cookie",
			set:  func(c *Config) { c.Sources.AcFun.Cookie = secret },
			get:  func(c Config) string { return c.Sources.AcFun.Cookie },
		},
		{
			name: "youtube api key",
			set:  func(c *Config) { c.Sources.YouTube.APIKey = secret },
			get:  func(c Config) string { return c.Sources.YouTube.APIKey },
		},
		{
			name: "twitch client secret",
			set:  func(c *Config) { c.Sources.Twitch.ClientSecret = secret },
			get:  func(c Config) string { return c.Sources.Twitch.ClientSecret },
		},
		{
			name: "twitch access token",
			set:  func(c *Config) { c.Sources.Twitch.AccessToken = secret },
			get:  func(c Config) string { return c.Sources.Twitch.AccessToken },
		},
		{
			name: "twitch refresh token",
			set:  func(c *Config) { c.Sources.Twitch.RefreshToken = secret },
			get:  func(c Config) string { return c.Sources.Twitch.RefreshToken },
		},
		{
			name: "tls certificate",
			set:  func(c *Config) { c.Server.TLSCertPEM = secret },
			get:  func(c Config) string { return c.Server.TLSCertPEM },
		},
		{
			name: "tls private key",
			set:  func(c *Config) { c.Server.TLSKeyPEM = secret },
			get:  func(c Config) string { return c.Server.TLSKeyPEM },
		},
		{
			name: "webhook url",
			set: func(c *Config) {
				c.Consumers.Webhook.Rules = []WebhookRule{{ID: "gift", Name: "gift", URL: secret}}
			},
			get: func(c Config) string { return c.Consumers.Webhook.Rules[0].URL },
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			cfg := Default()
			test.set(&cfg)
			redacted := cfg.Redacted()
			if got := test.get(redacted); got != "configured" {
				t.Fatalf("redacted value = %q, want configured", got)
			}
			if got := test.get(cfg); got != secret {
				t.Fatalf("Redacted changed the original value to %q", got)
			}
		})
	}
}

func TestLanguageDefaultsAndPersistence(t *testing.T) {
	configPath := isolatedConfigPath(t)
	const body = "[app]\nlanguage = ''\n[server]\nhost = 'localhost'\nport = 12345\n"
	if err := os.WriteFile(configPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIVE_RECHAT_HOST", "127.0.0.1")
	cfg, _, err := Load(Overrides{ConfigPath: configPath, PortSet: true, Port: 23456})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Host != "127.0.0.1" || cfg.Server.Port != 23456 {
		t.Fatalf("startup overrides not applied: %s:%d", cfg.Server.Host, cfg.Server.Port)
	}
	if !i18n.Supported(cfg.App.Language) {
		t.Fatalf("empty language should resolve to a supported language, got %q", cfg.App.Language)
	}
	var persisted Config
	if _, err := toml.DecodeFile(configPath, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.App.Language != cfg.App.Language {
		t.Fatalf("resolved language must be written back: file %q, runtime %q", persisted.App.Language, cfg.App.Language)
	}
	if persisted.Server.Host != "localhost" || persisted.Server.Port != 12345 {
		t.Fatalf("resolving language overwrote the saved listener: %s:%d", persisted.Server.Host, persisted.Server.Port)
	}
}

func TestLanguageAliases(t *testing.T) {
	tests := map[string]string{
		"zh-Hans": "zh-Hans",
		"zh_CN":   "zh-Hans",
		"zh-TW":   "zh-Hant",
		"ja-JP":   "ja",
		"en-US":   "en",
	}
	for input, want := range tests {
		cfg := Default()
		cfg.App.Language = input
		cfg.ResolveLanguage()
		if cfg.App.Language != want {
			t.Errorf("ResolveLanguage(%q) = %q; want %q", input, cfg.App.Language, want)
		}
		if err := cfg.Validate(); err != nil {
			t.Errorf("ResolveLanguage(%q) should validate: %v", input, err)
		}
	}
	cfg := Default()
	cfg.App.Language = "fr"
	cfg.ResolveLanguage()
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "app language") {
		t.Fatalf("unsupported language should be reported, got %v", err)
	}
}

func TestOSCParamNameAcceptsNonASCII(t *testing.T) {
	cfg := Default()
	cfg.Consumers.OSC.Enabled = true
	cfg.Consumers.OSC.Rules = []OSCRule{{
		ID: "x", Name: "x", Kind: "gift", Param: "测试开关", ValueType: "bool", Value: "true",
	}}
	normalize(&cfg)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("non-ASCII parameter name should be valid: %v", err)
	}

	cfg.Consumers.OSC.Rules[0].Param = "测试 开关"
	if err := cfg.Validate(); err == nil {
		t.Fatal("a parameter name with a space should be rejected")
	}
}

func TestRuleNameLengthLimitAppliesToEveryRuleType(t *testing.T) {
	tests := []struct {
		name  string
		owner string
		set   func(*Config, string)
	}{
		{
			name: "highlight", owner: "highlight",
			set: func(c *Config, name string) {
				c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{
					ID: "x", Name: name, Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
				}}
			},
		},
		{
			name: "OSC", owner: "OSC rule",
			set: func(c *Config, name string) {
				c.Consumers.OSC.Rules = []OSCRule{{
					ID: "x", Name: name, Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
					Param: "GiftTrigger", ValueType: "bool", Value: "true",
				}}
			},
		},
		{
			name: "VTube Studio", owner: "VTube Studio rule",
			set: func(c *Config, name string) {
				c.Consumers.VTS.Rules = []VTSRule{{
					ID: "x", Name: name, Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
					Action: "hotkey", HotkeyID: "wave",
				}}
			},
		},
		{
			name: "webhook", owner: "webhook rule",
			set: func(c *Config, name string) {
				c.Consumers.Webhook.Rules = []WebhookRule{{
					ID: "x", Name: name, Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
					URL: "https://example.com/hook",
				}}
			},
		},
		{
			name: "DG-LAB", owner: "dglab rule",
			set: func(c *Config, name string) {
				c.Consumers.DGLab.Rules = []DGLabRule{{
					ID: "x", Name: name, Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
					Channel: "A", Intensity: 10, DurationMS: 1000, Waveform: "breathe",
				}}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, name := range []string{
				strings.Repeat("🎁", RuleNameMaxRunes),
				"  " + strings.Repeat("名", RuleNameMaxRunes-1) + "  ",
			} {
				cfg := Default()
				test.set(&cfg, name)
				if err := cfg.Validate(); err != nil {
					t.Fatalf("a %d-character rule name was rejected: %v", utf8.RuneCountInString(strings.TrimSpace(name)), err)
				}
			}
			cfg := Default()
			test.set(&cfg, strings.Repeat("名", RuleNameMaxRunes+1))
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), test.owner) ||
				!strings.Contains(err.Error(), "name must be at most 100 characters") {
				t.Fatalf("overlong %s rule name returned %v", test.owner, err)
			}
		})
	}
}

func TestRuleNameLengthLimitRejectsConfigFile(t *testing.T) {
	path := isolatedConfigPath(t)
	cfg := Default()
	cfg.Consumers.OSC.Rules = []OSCRule{{
		ID: "x", Name: strings.Repeat("n", RuleNameMaxRunes+1), Enabled: true, Kind: "gift",
		Param: "GiftTrigger", ValueType: "bool", Value: "true",
	}}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(Overrides{ConfigPath: path}); err == nil ||
		!strings.Contains(err.Error(), "OSC rule") ||
		!strings.Contains(err.Error(), "name must be at most 100 characters") {
		t.Fatalf("config file with an overlong rule name returned %v", err)
	}
}

type consumerRuleCountCase struct {
	name     string
	consumer string
	set      func(*Config, int)
}

func consumerRuleCountCases() []consumerRuleCountCase {
	return []consumerRuleCountCase{
		{
			name: "web highlight", consumer: "web highlight",
			set: func(cfg *Config, count int) {
				rules := make([]WebHighlightRule, count)
				for i := range rules {
					rules[i] = WebHighlightRule{
						ID: "highlight-rule", Name: "highlight", Enabled: true,
						Platforms: []string{"bilibili"}, Kind: "gift",
					}
				}
				cfg.Consumers.Web.Highlight.Rules = rules
			},
		},
		{
			name: "OSC", consumer: "OSC",
			set: func(cfg *Config, count int) {
				rules := make([]OSCRule, count)
				for i := range rules {
					rules[i] = OSCRule{
						ID: "osc-rule", Name: "osc", Enabled: true,
						Platforms: []string{"bilibili"}, Kind: "gift",
						Param: "GiftTrigger", ValueType: "bool", Value: "true",
					}
				}
				cfg.Consumers.OSC.Rules = rules
			},
		},
		{
			name: "VTS", consumer: "VTube Studio",
			set: func(cfg *Config, count int) {
				rules := make([]VTSRule, count)
				for i := range rules {
					rules[i] = VTSRule{
						ID: "vts-rule", Name: "vts", Enabled: true,
						Platforms: []string{"bilibili"}, Kind: "gift",
						Action: "hotkey", HotkeyID: "hk-1",
					}
				}
				cfg.Consumers.VTS.Rules = rules
			},
		},
		{
			name: "DG-LAB", consumer: "DG-LAB",
			set: func(cfg *Config, count int) {
				rules := make([]DGLabRule, count)
				for i := range rules {
					rules[i] = DGLabRule{
						ID: "dglab-rule", Name: "dglab", Enabled: true,
						Platforms: []string{"bilibili"}, Kind: "gift",
						Channel: "A", Intensity: 10, DurationMS: 1000, Waveform: "breathe",
					}
				}
				cfg.Consumers.DGLab.Rules = rules
			},
		},
		{
			name: "webhook", consumer: "webhook",
			set: func(cfg *Config, count int) {
				rules := make([]WebhookRule, count)
				for i := range rules {
					rules[i] = WebhookRule{
						ID: "webhook-rule", Name: "webhook", Enabled: true,
						Platforms: []string{"bilibili"}, Kind: "gift",
						URL: "https://example.com/hook",
					}
				}
				cfg.Consumers.Webhook.Rules = rules
			},
		},
	}
}

func TestRuleCountLimitPerConsumer(t *testing.T) {
	for _, test := range consumerRuleCountCases() {
		t.Run(test.name, func(t *testing.T) {
			cfg := Default()
			test.set(&cfg, MaxRulesPerConsumer)
			if err := cfg.Validate(); err != nil {
				t.Fatalf("%d rules should be accepted: %v", MaxRulesPerConsumer, err)
			}

			cfg = Default()
			test.set(&cfg, MaxRulesPerConsumer+1)
			err := cfg.Validate()
			want := fmt.Sprintf("at most %d rules", MaxRulesPerConsumer)
			if err == nil || !strings.Contains(err.Error(), test.consumer) || !strings.Contains(err.Error(), want) {
				t.Fatalf("%d rules returned %v, want %s limit error", MaxRulesPerConsumer+1, err, test.consumer)
			}
		})
	}
}

func TestRuleCountLimitRejectsConfigFile(t *testing.T) {
	for _, test := range consumerRuleCountCases() {
		t.Run(test.name, func(t *testing.T) {
			path := isolatedConfigPath(t)
			cfg := Default()
			test.set(&cfg, MaxRulesPerConsumer+1)
			if err := Save(path, cfg); err != nil {
				t.Fatal(err)
			}
			_, _, err := Load(Overrides{ConfigPath: path})
			want := fmt.Sprintf("at most %d rules", MaxRulesPerConsumer)
			if err == nil || !strings.Contains(err.Error(), test.consumer) || !strings.Contains(err.Error(), want) {
				t.Fatalf("config file with %d rules returned %v, want %s limit error", MaxRulesPerConsumer+1, err, test.consumer)
			}
		})
	}
}
