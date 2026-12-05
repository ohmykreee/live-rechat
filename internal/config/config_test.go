package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestDefaultConfigIsValid(t *testing.T) {
	cfg := Default()
	normalize(&cfg)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config should be valid: %v", err)
	}
	if cfg.Consumers.Webhook.TimeoutMS != webhookTimeoutDefault || cfg.Consumers.Webhook.Rules == nil {
		t.Fatalf("webhook defaults not normalized: %+v", cfg.Consumers.Webhook)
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
		{"port", func(c *Config) { c.Server.Port = 0 }, "网页端口"},
		{"app theme", func(c *Config) { c.App.Theme = "sepia" }, "应用主题"},
		{"web theme", func(c *Config) { c.Consumers.Web.Theme = "sepia" }, "弹幕层主题"},
		{"bilibili room", func(c *Config) { c.Sources.Bilibili.Enabled = true; c.Sources.Bilibili.Method = "web" }, "直播间号"},
		{"bilibili method", func(c *Config) { c.Sources.Bilibili.Enabled = true; c.Sources.Bilibili.Method = "invalid" }, "B 站采集方式"},
		{"kuaishou relay", func(c *Config) {
			c.Sources.Kuaishou.Enabled = true
			c.Sources.Kuaishou.Method = "relay"
			c.Sources.Kuaishou.RelayURL = "http://example.com"
		}, "快手转发地址"},
		{"osc value", func(c *Config) {
			c.Consumers.OSC.Enabled = true
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Param: "Gift", ValueType: "int", Value: "abc"}}
		}, "触发值与类型不匹配"},
		{"osc param", func(c *Config) {
			c.Consumers.OSC.Enabled = true
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Param: "Gift Trigger", ValueType: "bool", Value: "true"}}
		}, "参数名"},
		{"osc amount", func(c *Config) {
			c.Consumers.OSC.Enabled = true
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Param: "Gift", ValueType: "bool", Value: "true", MinAmount: 9, MaxAmount: 2}}
		}, "最低金额"},
		{"osc message regex required", func(c *Config) {
			c.Consumers.OSC.Enabled = true
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Kind: "message", Param: "Chat", ValueType: "bool", Value: "true"}}
		}, "普通弹幕需要填写正则"},
		{"osc invalid regex", func(c *Config) {
			c.Consumers.OSC.Enabled = true
			c.Consumers.OSC.Rules = []OSCRule{{ID: "x", Name: "x", Kind: "paid_top", ContentRegex: "(", Param: "SC", ValueType: "bool", Value: "true"}}
		}, "正则表达式无效"},
		{"highlight history", func(c *Config) { c.Consumers.Web.Highlight.History = 0 }, "醒目消息保留条数"},
		{"highlight platform", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Kind: "gift"}}
		}, "至少选择一个平台"},
		{"highlight kind", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Platforms: []string{"bilibili"}}}
		}, "消息类型无效"},
		{"highlight message regex", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Platforms: []string{"bilibili"}, Kind: "message"}}
		}, "普通弹幕需要填写正则"},
		{"highlight invalid regex", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Platforms: []string{"bilibili"}, Kind: "paid_top", ContentRegex: "("}}
		}, "醒目消息“x”的正则表达式无效"},
		{"highlight amount", func(c *Config) {
			c.Consumers.Web.Highlight.Rules = []WebHighlightRule{{ID: "x", Name: "x", Platforms: []string{"bilibili"}, Kind: "gift", MinAmount: 9, MaxAmount: 2}}
		}, "最低金额不能大于最高金额"},
		{"webhook timeout", func(c *Config) { c.Consumers.Webhook.TimeoutMS = 10 }, "Webhook 超时时间"},
		{"webhook url missing", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "gift"}}
		}, "缺少推送地址"},
		{"webhook url scheme", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "gift", URL: "ftp://example.com/hook"}}
		}, "http:// 或 https://"},
		{"webhook message regex", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "message", URL: "https://example.com/hook"}}
		}, "普通弹幕需要填写正则表达式"},
		{"webhook invalid regex", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "paid_top", ContentRegex: "(", URL: "https://example.com/hook"}}
		}, "正则表达式无效"},
		{"webhook platform", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "gift", Platforms: []string{"douyu"}, URL: "https://example.com/hook"}}
		}, "平台无效"},
		{"webhook amount", func(c *Config) {
			c.Consumers.Webhook.Rules = []WebhookRule{{ID: "x", Name: "x", Kind: "gift", MinAmount: 9, MaxAmount: 2, URL: "https://example.com/hook"}}
		}, "最低金额不能大于最高金额"},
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
	for _, want := range []string{"无法识别的配置项", "app.keep_history", "consumers.osc.rules.nonsense"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error should mention %q, got %v", want, err)
		}
	}
}

func TestHighlightRoundTrip(t *testing.T) {
	cfg := Default()
	cfg.Consumers.Web.Highlight = WebHighlightConfig{
		Enabled: true, History: 3,
		Rules: []WebHighlightRule{{
			ID: "gift", Name: "高额礼物", Enabled: true,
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
			ID: "hook", Name: "礼物推送", Enabled: true,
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
	if redacted.Consumers.Webhook.Rules[0].URL != "已配置" {
		t.Fatalf("webhook url was not redacted: %+v", redacted.Consumers.Webhook.Rules[0])
	}
	if cfg.Consumers.Webhook.Rules[0].URL != "https://example.com/hook?token=secret" {
		t.Fatal("redaction must not mutate the original config")
	}
}

func TestServerValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"log level", func(c *Config) { c.App.LogLevel = "verbose" }, "日志级别"},
		{"trusted proxy", func(c *Config) { c.Server.TrustedProxies = "127.0.0.1, nope" }, "可信反向代理"},
		{"https without certificate", func(c *Config) { c.Server.HTTPS = true }, "启用 HTTPS 前"},
		{"certificate without key", func(c *Config) { c.Server.TLSCertPEM = "cert" }, "同时导入"},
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
	if redacted.Server.TLSCertPEM != "已配置" || redacted.Server.TLSKeyPEM != "已配置" {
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
	if err == nil || !strings.Contains(err.Error(), "无法配对") {
		t.Fatalf("expected mismatched key error, got %v", err)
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
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `loglevel = "warn"`) {
		t.Fatalf("loglevel was not written:\n%s", data)
	}
	if strings.Contains(string(data), "log_level") || strings.Contains(string(data), "debug =") {
		t.Fatalf("legacy log fields were written:\n%s", data)
	}
}
