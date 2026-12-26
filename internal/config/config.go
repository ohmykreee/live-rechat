package config

import (
	"crypto/tls"
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"github.com/ohmykreee/live-rechat/internal/consumer/dglab"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/i18n"
)

const (
	DefaultConfigName = "config.toml"
	DefaultPort       = 8420

	// schemaVersion belongs to the configuration layout alone. The database
	// keeps its own schema version; the two are maintained independently.
	schemaVersion = 1

	// MaxRulesPerConsumer caps every consumer rule list. Backend validation
	// applies the same limit to saved config files and config API updates.
	MaxRulesPerConsumer = 500

	// RuleNameMaxRunes bounds names in every rule list so diagnostics and the
	// console stay readable.
	RuleNameMaxRunes = 100

	webHighlightHistoryDefault = 5
	webHighlightHistoryMax     = 50

	// avatarConcurrencyDefault covers a few overlay tabs and browser sources.
	// avatarConcurrencyMax still bounds the transient memory and outbound
	// sockets of the avatar proxy for a busy local setup.
	avatarConcurrencyDefault = 8
	avatarConcurrencyMax     = 64

	// wsClientLimitDefault covers several OBS sources, browser tabs and scene
	// transitions. wsClientLimitMax keeps the per-connection buffers bounded
	// without rejecting unusually large local setups.
	wsClientLimitDefault = 32
	wsClientLimitMax     = 1024

	webhookTimeoutDefault = 5000
	webhookTimeoutMin     = 100
	webhookTimeoutMax     = 60000

	// DGLab bounds live with the consumer. These aliases keep config callers on
	// the configuration package while preserving one definition.
	DGLabMaxIntensityDefault = dglab.MaxIntensityDefault
	DGLabMaxIntensityMax     = dglab.MaxIntensityMax
	DGLabIntensityMax        = dglab.IntensityMax
	DGLabDurationDefaultMS   = dglab.DurationDefaultMS
	DGLabDurationMinMS       = dglab.DurationMinMS
	DGLabDurationMaxMS       = dglab.DurationMaxMS

	// VTube Studio caps custom parameters at 100 per plugin. Rule lists use
	// MaxRulesPerConsumer, and rule names share the configuration-wide length
	// limit.
	VTSDefaultPort         = 8001
	VTSMaxParameters       = 100
	VTSExplanationMaxRunes = 255
	VTSHotkeyIDMaxBytes    = 256
	VTSValueLimit          = 1000000

	// PersistQueueFsyncDefaultMS caps how long a queued entry may stay in the
	// operating system cache before it is flushed to disk.
	PersistQueueFsyncDefaultMS = 1000
	PersistQueueFsyncMaxMS     = 60000

	// Integer setting bounds. They reject typos and keep the millisecond or
	// second values they feed from overflowing time.Duration, and keep queue
	// sizes from reserving unreasonable amounts of memory.
	reorderWindowMSMax     = 5000
	historySizeMax         = 50000
	maxMessagesMax         = 1000
	presenceTTLSecondsMax  = 86400
	presentLimitMax        = 1000
	fontSizeMax            = 64
	demoIntervalSecondsMax = 3600
	resetAfterMSMax        = 3600000
	loginTimeoutMSMax      = 3600000
)

// Config is the complete on-disk and runtime configuration.
type Config struct {
	SchemaVersion int              `toml:"schema_version" json:"schema_version"`
	App           AppConfig        `toml:"app" json:"app"`
	Server        ServerConfig     `toml:"server" json:"server"`
	Storage       StorageConfig    `toml:"storage" json:"storage"`
	Sources       SourcesConfig    `toml:"sources" json:"sources"`
	Middleware    MiddlewareConfig `toml:"middleware" json:"middleware"`
	Consumers     ConsumersConfig  `toml:"consumers" json:"consumers"`
	Browser       BrowserConfig    `toml:"browser" json:"browser"`
}

type AppConfig struct {
	Theme string `toml:"theme" json:"theme"` // auto | light | dark
	// Language is the console and mapping language: zh-Hans | zh-Hant | ja | en.
	// An empty value is replaced at startup with the detected system language.
	Language  string `toml:"language" json:"language"`
	LogLevel  string `toml:"loglevel" json:"loglevel"`
	LogOutput string `toml:"log_output" json:"log_output"` // stdout | file
	LogDir    string `toml:"log_dir" json:"log_dir"`
	LogMaxMB  int    `toml:"log_max_mb" json:"log_max_mb"`
}

type ServerConfig struct {
	// Host is the socket bind address (an IP or localhost), not an access
	// allowlist. 0.0.0.0 and :: bind every interface.
	Host string `toml:"host" json:"host"`
	Port int    `toml:"port" json:"port"`
	// HTTPS serves the UI and /overlay/ws over TLS. The certificate and private
	// key are either stored inline by the settings page or read from files
	// supplied by a startup flag or environment variable.
	HTTPS      bool   `toml:"https" json:"https"`
	TLSCertPEM string `toml:"tls_cert_pem" json:"tls_cert_pem"`
	TLSKeyPEM  string `toml:"tls_key_pem" json:"tls_key_pem"`
	// TLSCertFile and TLSKeyFile are startup-only overrides. They are never
	// written to config.toml or exposed by the config API, and take precedence
	// over the inline PEM values so external files stay outside the app folder.
	TLSCertFile string `toml:"-" json:"-"`
	TLSKeyFile  string `toml:"-" json:"-"`
	// TrustedProxies is a comma-separated IP/CIDR list. It only enables reading
	// forwarded headers for access logging; it never grants or denies access.
	TrustedProxies string `toml:"trusted_proxies" json:"trusted_proxies"`
	// AvatarConcurrency caps concurrent outbound avatar fetches. It is read
	// only from config.toml at startup: there is no console field, environment
	// variable or startup flag.
	AvatarConcurrency int `toml:"avatar_concurrency" json:"avatar_concurrency"`
}

// StorageConfig keeps the data locations exactly as written in the config file.
// The program never writes resolved absolute paths or startup overrides back
// into these fields, so a portable folder can be copied to another machine
// without carrying old locations. Empty values mean the default next to
// config.toml.
type StorageConfig struct {
	DataDir      string `toml:"data_dir" json:"data_dir"`
	DatabasePath string `toml:"database_path" json:"database_path"`
}

type SourcesConfig struct {
	Bilibili BilibiliConfig `toml:"bilibili" json:"bilibili"`
	Kuaishou KuaishouConfig `toml:"kuaishou" json:"kuaishou"`
	AcFun    AcFunConfig    `toml:"acfun" json:"acfun"`
	YouTube  YouTubeConfig  `toml:"youtube" json:"youtube"`
	Twitch   TwitchConfig   `toml:"twitch" json:"twitch"`
	Demo     DemoConfig     `toml:"demo" json:"demo"`
}

type BilibiliConfig struct {
	Enabled      bool   `toml:"enabled" json:"enabled"`
	Method       string `toml:"method" json:"method"` // web | official
	RoomID       string `toml:"room_id" json:"room_id"`
	Cookie       string `toml:"cookie" json:"cookie"`
	IdentityCode string `toml:"identity_code" json:"identity_code"`
	// AppID and SignURL override the built-in open platform application and
	// identity-code signing service. Empty values use the built-in defaults.
	AppID     string `toml:"app_id,omitempty" json:"app_id"`
	SignURL   string `toml:"sign_url,omitempty" json:"sign_url"`
	UserAgent string `toml:"user_agent,omitempty" json:"user_agent"`
}

type KuaishouConfig struct {
	Enabled    bool   `toml:"enabled" json:"enabled"`
	Method     string `toml:"method" json:"method"` // web | companion | relay
	Executable string `toml:"executable" json:"executable"`
	Inject     bool   `toml:"inject" json:"inject"`
	Room       string `toml:"room" json:"room"`
	Cookie     string `toml:"cookie" json:"cookie"`
	RelayURL   string `toml:"relay_url" json:"relay_url"`
	RelayToken string `toml:"relay_token" json:"relay_token"`
}

// AcFunConfig holds one AcFun live connection method. Both methods read the
// same room feed; they differ in the identity used to obtain the room ticket.
type AcFunConfig struct {
	Enabled bool   `toml:"enabled" json:"enabled"`
	Method  string `toml:"method" json:"method"` // anonymous | login
	// Room accepts a live room link or a room number.
	Room string `toml:"room" json:"room"`
	// Cookie is only read in login mode and holds the AcFun web session.
	Cookie string `toml:"cookie" json:"cookie"`
}

// YouTubeConfig holds one YouTube connection method. Official uses the Data API
// live chat endpoint; web reads the same chat through YouTube's web client.
type YouTubeConfig struct {
	Enabled        bool   `toml:"enabled" json:"enabled"`
	Method         string `toml:"method" json:"method"` // official | web
	Target         string `toml:"target" json:"target"`
	APIKey         string `toml:"api_key" json:"api_key"`
	PollIntervalMS int    `toml:"poll_interval_ms" json:"poll_interval_ms"`
}

// TwitchConfig holds one Twitch connection method. Both methods read chat as
// the account that owns the access token.
type TwitchConfig struct {
	Enabled      bool   `toml:"enabled" json:"enabled"`
	Method       string `toml:"method" json:"method"` // eventsub | irc
	Channel      string `toml:"channel" json:"channel"`
	ClientID     string `toml:"client_id" json:"client_id"`
	ClientSecret string `toml:"client_secret" json:"client_secret"`
	AccessToken  string `toml:"access_token" json:"access_token"`
	RefreshToken string `toml:"refresh_token" json:"refresh_token"`
}

type DemoConfig struct {
	Enabled         bool `toml:"enabled" json:"enabled"`
	IntervalSeconds int  `toml:"interval_seconds" json:"interval_seconds"`
}

type MiddlewareConfig struct {
	ReorderWindowMS int `toml:"reorder_window_ms" json:"reorder_window_ms"`
	HistorySize     int `toml:"history_size" json:"history_size"`
	// PersistQueue keeps the matched message queue in a folder next to the
	// database so the overlay survives a crash or restart. It has no console
	// switch: enable it in the config file, or with LIVE_RECHAT_PERSIST_QUEUE
	// or --persist-queue (command line wins over the environment).
	PersistQueue bool `toml:"persist_queue" json:"persist_queue"`
	// PersistQueueFsyncMS is the longest a queued entry may stay unflushed.
	// 0 lets the operating system decide; the default bounds the loss to about
	// one second.
	PersistQueueFsyncMS int `toml:"persist_queue_fsync_ms" json:"persist_queue_fsync_ms"`
}

type ConsumersConfig struct {
	Web     WebConfig     `toml:"web" json:"web"`
	OSC     OSCConfig     `toml:"osc" json:"osc"`
	VTS     VTSConfig     `toml:"vts" json:"vts"`
	DGLab   DGLabConfig   `toml:"dglab" json:"dglab"`
	Webhook WebhookConfig `toml:"webhook" json:"webhook"`
}

type WebConfig struct {
	Enabled           bool   `toml:"enabled" json:"enabled"`
	Theme             string `toml:"theme" json:"theme"` // auto | light | dark
	MaxMessages       int    `toml:"max_messages" json:"max_messages"`
	ShowPresent       bool   `toml:"show_present" json:"show_present"`
	PresentTTLSeconds int    `toml:"present_ttl_seconds" json:"present_ttl_seconds"`
	PresentLimit      int    `toml:"present_limit" json:"present_limit"`
	// WSClientLimit caps connected overlay WebSocket clients. Like
	// AvatarConcurrency it is config-file-only and requires a restart to take
	// effect.
	WSClientLimit int                        `toml:"ws_client_limit" json:"ws_client_limit"`
	FontSize      int                        `toml:"font_size" json:"font_size"`
	Animation     bool                       `toml:"animation" json:"animation"`
	Compact       bool                       `toml:"compact" json:"compact"`
	Filters       map[string]map[string]bool `toml:"filters" json:"filters"`
	Highlight     WebHighlightConfig         `toml:"highlight" json:"highlight"`
	// CSSOverride is a stylesheet extension for the overlay. An empty value
	// disables the feature.
	CSSOverride string `toml:"css_override" json:"css_override"`
}

// WebHighlightConfig controls the persistent right-hand highlight panel.
type WebHighlightConfig struct {
	Enabled bool               `toml:"enabled" json:"enabled"`
	History int                `toml:"history" json:"history"`
	Rules   []WebHighlightRule `toml:"rules" json:"rules"`
}

// WebHighlightRule mirrors the matching fields of an OSC rule without the OSC
// output action.
type WebHighlightRule struct {
	ID           string   `toml:"id" json:"id"`
	Name         string   `toml:"name" json:"name"`
	Enabled      bool     `toml:"enabled" json:"enabled"`
	Platforms    []string `toml:"platforms,omitempty" json:"platforms"`
	Kind         string   `toml:"kind,omitempty" json:"kind"`
	MappingID    string   `toml:"mapping_id" json:"mapping_id"`
	MappingName  string   `toml:"mapping_name,omitempty" json:"mapping_name"`
	ContentRegex string   `toml:"content_regex,omitempty" json:"content_regex"`
	MinAmount    float64  `toml:"min_amount" json:"min_amount"`
	MaxAmount    float64  `toml:"max_amount" json:"max_amount"`
}

type OSCConfig struct {
	Enabled       bool      `toml:"enabled" json:"enabled"`
	Host          string    `toml:"host" json:"host"`
	Port          int       `toml:"port" json:"port"`
	AddressPrefix string    `toml:"address_prefix" json:"address_prefix"`
	Rules         []OSCRule `toml:"rules" json:"rules"`
}

type OSCRule struct {
	ID           string   `toml:"id" json:"id"`
	Name         string   `toml:"name" json:"name"`
	Enabled      bool     `toml:"enabled" json:"enabled"`
	Platforms    []string `toml:"platforms,omitempty" json:"platforms"`
	Kind         string   `toml:"kind,omitempty" json:"kind"`
	ContentRegex string   `toml:"content_regex,omitempty" json:"content_regex"`
	MappingID    string   `toml:"mapping_id" json:"mapping_id"`
	MappingName  string   `toml:"mapping_name,omitempty" json:"mapping_name"`
	Param        string   `toml:"param" json:"param"`
	ValueType    string   `toml:"value_type" json:"value_type"` // bool | int | float
	Value        string   `toml:"value" json:"value"`
	MinAmount    float64  `toml:"min_amount" json:"min_amount"`
	MaxAmount    float64  `toml:"max_amount" json:"max_amount"`
	ResetAfterMS int      `toml:"reset_after_ms" json:"reset_after_ms"`
	ResetValue   string   `toml:"reset_value" json:"reset_value"`
}

// VTSConfig controls one verified VTube Studio instance. The authentication
// token is scoped to the saved host and port; changing the instance requires
// forgetting the current verification first.
type VTSConfig struct {
	Enabled             bool           `toml:"enabled" json:"enabled"`
	Host                string         `toml:"host" json:"host"`
	Port                int            `toml:"port" json:"port"`
	AuthenticationToken string         `toml:"authentication_token" json:"authentication_token"`
	Parameters          []VTSParameter `toml:"parameters" json:"parameters"`
	Rules               []VTSRule      `toml:"rules" json:"rules"`
}

// VTSParameter is a custom tracking parameter created by this plugin.
type VTSParameter struct {
	Name         string  `toml:"name" json:"name"`
	Explanation  string  `toml:"explanation" json:"explanation"`
	Min          float64 `toml:"min" json:"min"`
	Max          float64 `toml:"max" json:"max"`
	DefaultValue float64 `toml:"default_value" json:"default_value"`
}

// VTSRule matches a mapped message and either triggers a hotkey or injects a
// parameter value. The first matching rule owns the message.
type VTSRule struct {
	ID            string   `toml:"id" json:"id"`
	Name          string   `toml:"name" json:"name"`
	Enabled       bool     `toml:"enabled" json:"enabled"`
	Platforms     []string `toml:"platforms,omitempty" json:"platforms"`
	Kind          string   `toml:"kind,omitempty" json:"kind"`
	ContentRegex  string   `toml:"content_regex,omitempty" json:"content_regex"`
	MappingID     string   `toml:"mapping_id" json:"mapping_id"`
	MappingName   string   `toml:"mapping_name,omitempty" json:"mapping_name"`
	MinAmount     float64  `toml:"min_amount" json:"min_amount"`
	MaxAmount     float64  `toml:"max_amount" json:"max_amount"`
	Action        string   `toml:"action" json:"action"` // hotkey | parameter
	HotkeyID      string   `toml:"hotkey_id,omitempty" json:"hotkey_id"`
	ParameterName string   `toml:"parameter_name,omitempty" json:"parameter_name"`
	Value         float64  `toml:"value,omitempty" json:"value"`
	ResetAfterMS  int      `toml:"reset_after_ms" json:"reset_after_ms"`
	ResetValue    float64  `toml:"reset_value" json:"reset_value"`
}

// WebhookConfig pushes matched messages as JSON to remote HTTP endpoints.
type WebhookConfig struct {
	Enabled   bool          `toml:"enabled" json:"enabled"`
	TimeoutMS int           `toml:"timeout_ms" json:"timeout_ms"`
	Rules     []WebhookRule `toml:"rules" json:"rules"`
}

// WebhookRule mirrors the matching fields of an OSC rule and adds the target
// URL. The first matching rule owns the message, like OSC.
type WebhookRule struct {
	ID           string   `toml:"id" json:"id"`
	Name         string   `toml:"name" json:"name"`
	Enabled      bool     `toml:"enabled" json:"enabled"`
	Platforms    []string `toml:"platforms,omitempty" json:"platforms"`
	Kind         string   `toml:"kind,omitempty" json:"kind"`
	ContentRegex string   `toml:"content_regex,omitempty" json:"content_regex"`
	MappingID    string   `toml:"mapping_id" json:"mapping_id"`
	MappingName  string   `toml:"mapping_name,omitempty" json:"mapping_name"`
	MinAmount    float64  `toml:"min_amount" json:"min_amount"`
	MaxAmount    float64  `toml:"max_amount" json:"max_amount"`
	URL          string   `toml:"url" json:"url"`
}

// DGLabCustomWaveformCount is the number of uploadable custom waveform slots.
const DGLabCustomWaveformCount = dglab.SlotCount

// DGLabConfig and DGLabRule are aliases of the consumer-owned configuration
// types, which keep the TOML and JSON tags used by the root configuration.
type (
	DGLabConfig = dglab.Config
	DGLabRule   = dglab.Rule
)

// normalizeCustomWaveforms pads or trims the configured slots to the fixed
// count so the page always shows three entries.
func normalizeCustomWaveforms(values []string) []string {
	out := make([]string, DGLabCustomWaveformCount)
	for i := range out {
		if i < len(values) {
			out[i] = strings.TrimSpace(values[i])
		}
	}
	return out
}

type BrowserConfig struct {
	Executable     string `toml:"executable" json:"executable"`
	LoginTimeoutMS int    `toml:"login_timeout_ms" json:"login_timeout_ms"`
	DebugPort      int    `toml:"debug_port" json:"debug_port"`
}

// Runtime describes resolved locations and values that are not always stored in TOML.
type Runtime struct {
	ConfigPath     string `json:"config_path"`
	ConfigDir      string `json:"config_dir"`
	DataDir        string `json:"data_dir"`
	DatabasePath   string `json:"database_path"`
	ExecutablePath string `json:"executable_path"`
	CreatedConfig  bool   `json:"created_config"`
	ExeDir         string `json:"exe_dir"`
	// Environment/CLI overrides are kept so diagnostics can show why values differ
	// from the file.
	Overrides []string `json:"overrides"`
}

// Overrides contains command-line values. Zero values mean "read config/env".
type Overrides struct {
	ConfigPath   string
	DataDir      string
	DatabasePath string
	Host         string
	Port         int
	PortSet      bool
	LogLevel     string
	Debug        *bool
	Browser      string
	Log          string
	LogMaxMB     int
	LogMaxMBSet  bool
	HTTPS        *bool
	TLSCertFile  string
	TLSKeyFile   string
	// PersistQueue overrides middleware.persist_queue for this run only.
	PersistQueue *bool
}

func Default() Config {
	return Config{
		SchemaVersion: schemaVersion,
		App:           AppConfig{Theme: "auto", LogLevel: "info", LogOutput: "file", LogMaxMB: 20},
		Server: ServerConfig{
			Host:              "127.0.0.1",
			Port:              DefaultPort,
			AvatarConcurrency: avatarConcurrencyDefault,
		},
		Storage: StorageConfig{},
		Sources: SourcesConfig{
			Bilibili: BilibiliConfig{
				Method: "official",
			},
			Kuaishou: KuaishouConfig{
				Method:   "companion",
				RelayURL: "ws://127.0.0.1:8888",
			},
			AcFun: AcFunConfig{
				Method: "anonymous",
			},
			YouTube: YouTubeConfig{
				Method:         "official",
				PollIntervalMS: 5000,
			},
			Twitch: TwitchConfig{
				Method: "eventsub",
			},
			Demo: DemoConfig{IntervalSeconds: 5},
		},
		Middleware: MiddlewareConfig{
			ReorderWindowMS:     30,
			HistorySize:         200,
			PersistQueueFsyncMS: PersistQueueFsyncDefaultMS,
		},
		Consumers: ConsumersConfig{
			Web: WebConfig{
				Enabled:           true,
				Theme:             "auto",
				MaxMessages:       60,
				ShowPresent:       true,
				PresentTTLSeconds: 900,
				PresentLimit:      50,
				WSClientLimit:     wsClientLimitDefault,
				FontSize:          18,
				Animation:         true,
				Filters:           defaultFilters(),
				Highlight: WebHighlightConfig{
					History: webHighlightHistoryDefault,
					Rules: []WebHighlightRule{{
						ID:        "highlight-gift",
						Name:      "礼物",
						Enabled:   false,
						Platforms: []string{"bilibili", "kuaishou"},
						Kind:      "gift",
					}},
				},
			},
			OSC: OSCConfig{
				Host:          "127.0.0.1",
				Port:          9000,
				AddressPrefix: "/avatar/parameters/",
				Rules: []OSCRule{{
					ID:           "rule-gift-trigger",
					Name:         "礼物触发",
					Enabled:      false,
					Platforms:    []string{"bilibili", "kuaishou"},
					Kind:         "gift",
					Param:        "GiftTrigger",
					ValueType:    "bool",
					Value:        "true",
					ResetAfterMS: 1000,
					ResetValue:   "false",
				}},
			},
			VTS: VTSConfig{
				Host:       "127.0.0.1",
				Port:       VTSDefaultPort,
				Parameters: []VTSParameter{},
				Rules: []VTSRule{{
					ID:            "vts-gift",
					Name:          "礼物触发 VTS",
					Enabled:       false,
					Platforms:     []string{"bilibili", "kuaishou"},
					Kind:          "gift",
					Action:        "parameter",
					ParameterName: "FaceAngleX",
					Value:         0.5,
					ResetAfterMS:  1000,
				}},
			},
			DGLab: DGLabConfig{
				MaxIntensity:    DGLabMaxIntensityDefault,
				CustomWaveforms: make([]string, DGLabCustomWaveformCount),
				Rules: []DGLabRule{{
					ID:          "dglab-gift",
					Name:        "礼物触发",
					Enabled:     false,
					Platforms:   []string{"bilibili", "kuaishou"},
					Kind:        "gift",
					MinAmount:   10,
					DeviceSlots: []string{},
					Channel:     "A",
					Intensity:   20,
					DurationMS:  3000,
					Waveform:    "breathe",
				}},
			},
			Webhook: WebhookConfig{
				TimeoutMS: webhookTimeoutDefault,
				Rules: []WebhookRule{{
					ID:        "webhook-gift",
					Name:      "礼物推送",
					Enabled:   false,
					Platforms: []string{"bilibili", "kuaishou"},
					Kind:      "gift",
					MinAmount: 10,
					URL:       "https://example.com/live-rechat/webhook",
				}},
			},
		},
		Browser: BrowserConfig{
			LoginTimeoutMS: 120000,
			DebugPort:      9333,
		},
	}
}

func defaultFilters() map[string]map[string]bool {
	filters := map[string]map[string]bool{}
	for _, platform := range domain.AllPlatforms {
		filters[platform] = map[string]bool{}
		for _, kind := range domain.AllKinds {
			enabled := true
			if kind == domain.KindInteraction {
				enabled = false
			}
			filters[platform][string(kind)] = enabled
		}
	}
	return filters
}

// Load resolves paths, reads or creates the config, then applies env and CLI
// overrides in that order.
func Load(overrides Overrides) (Config, Runtime, error) {
	var rt Runtime
	exePath, err := os.Executable()
	if err != nil {
		return Config{}, rt, fmt.Errorf("cannot determine executable location: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	exeDir := filepath.Dir(exePath)
	cwd, _ := os.Getwd()
	rt.ExecutablePath = exePath
	rt.ExeDir = exeDir

	configPath := resolveConfigPath(overrides.ConfigPath, os.Getenv("LIVE_RECHAT_CONFIG"), exeDir, cwd, &rt.Overrides)
	rt.ConfigPath = configPath
	rt.ConfigDir = filepath.Dir(configPath)

	cfg := Default()
	created := false
	var rewriteSnapshot *Config
	if _, statErr := os.Stat(configPath); statErr == nil {
		meta, err := toml.DecodeFile(configPath, &cfg)
		if err != nil {
			return Config{}, rt, fmt.Errorf("cannot read config file %s: %w", configPath, err)
		}
		// A file without a version predates config schema tracking and belongs
		// to the original layout, matching how the database treats its own
		// missing version entry.
		if !meta.IsDefined("schema_version") {
			cfg.SchemaVersion = 1
		}
		migrated, err := migrateConfig(&cfg)
		if err != nil {
			return Config{}, rt, fmt.Errorf("config file %s: %w", configPath, err)
		}
		if err := unknownKeysError(configPath, meta); err != nil {
			return Config{}, rt, err
		}
		// Resolve the language in memory and keep a snapshot taken before env
		// and CLI overrides. The snapshot is written back only after validation
		// succeeds, so a rejected configuration is never rewritten. A successful
		// schema migration is persisted through the same snapshot.
		previousLanguage := cfg.App.Language
		cfg.ResolveLanguage()
		if migrated || cfg.App.Language != previousLanguage {
			snapshot := cloneConfig(cfg)
			rewriteSnapshot = &snapshot
		}
	} else if errors.Is(statErr, os.ErrNotExist) {
		created = true
		cfg.ResolveLanguage()
		if err := os.MkdirAll(rt.ConfigDir, 0o755); err != nil {
			return Config{}, rt, fmt.Errorf("cannot create config directory %s: %w", rt.ConfigDir, err)
		}
		if err := Save(configPath, cfg); err != nil {
			return Config{}, rt, fmt.Errorf("cannot write default config %s: %w", configPath, err)
		}
	} else {
		return Config{}, rt, fmt.Errorf("cannot access config file %s: %w", configPath, statErr)
	}
	rt.CreatedConfig = created

	applyEnvironment(&cfg, &rt)
	applyOverrides(&cfg, overrides, &rt)
	resolveTLSFilePaths(&cfg)
	normalize(&cfg)

	// Resolve the data locations for this run only. cfg.Storage keeps the values
	// from the file so a later Save never pins resolved absolute paths or
	// startup overrides into config.toml.
	dataDir, err := resolveDataDir(cfg.Storage.DataDir, overrides.DataDir, rt.ConfigDir, &rt.Overrides)
	if err != nil {
		return Config{}, rt, err
	}
	rt.DataDir = dataDir
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return Config{}, rt, fmt.Errorf("cannot create data directory %s: %w", dataDir, err)
	}

	dbPath := cfg.Storage.DatabasePath
	if envDB := strings.TrimSpace(os.Getenv("LIVE_RECHAT_DB_PATH")); envDB != "" {
		dbPath = envDB
		rt.Overrides = append(rt.Overrides, "database_path (env)")
	}
	if overrides.DatabasePath != "" {
		dbPath = overrides.DatabasePath
		rt.Overrides = append(rt.Overrides, "database_path (cli)")
	}
	if dbPath == "" {
		dbPath = filepath.Join(dataDir, "live-rechat.db")
	} else if !filepath.IsAbs(dbPath) {
		dbPath = filepath.Join(dataDir, dbPath)
	}
	dbPath, err = filepath.Abs(dbPath)
	if err != nil {
		return Config{}, rt, fmt.Errorf("invalid database path: %w", err)
	}
	rt.DatabasePath = dbPath
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return Config{}, rt, fmt.Errorf("cannot create database directory %s: %w", filepath.Dir(dbPath), err)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, rt, err
	}
	// Persist the detected or canonical language and any migrated layout once
	// from the pre-override snapshot, so startup overrides are never pinned to
	// the file. A read-only config keeps these values in memory for this run.
	if rewriteSnapshot != nil {
		_ = Save(configPath, *rewriteSnapshot)
	}
	return cfg, rt, nil
}

// migrateConfig upgrades a decoded configuration in place to schemaVersion.
// It reports whether a migration ran so the caller can persist the result
// after validation succeeds. A schema change that cannot be applied in place
// must add a versioned migration here before schemaVersion is increased.
func migrateConfig(cfg *Config) (bool, error) {
	if cfg.SchemaVersion < 1 {
		return false, fmt.Errorf("invalid schema_version %d, this build requires %d; fix or restore a compatible config file and restart", cfg.SchemaVersion, schemaVersion)
	}
	if cfg.SchemaVersion > schemaVersion {
		return false, fmt.Errorf("schema_version %d is newer than this build supports (%d); upgrade the program or restore a compatible config file", cfg.SchemaVersion, schemaVersion)
	}
	migrated := false
	for cfg.SchemaVersion < schemaVersion {
		switch cfg.SchemaVersion {
		// Add a case for each historical version before increasing
		// schemaVersion. Every migration must update cfg.SchemaVersion.
		default:
			return false, fmt.Errorf("schema_version %d has no migration to %d in this build; restore a compatible config file or upgrade the program", cfg.SchemaVersion, schemaVersion)
		}
	}
	return migrated, nil
}

// cloneConfig deep-copies the collection fields so a snapshot taken before
// normalization keeps the values that were decoded from the file.
func cloneConfig(cfg Config) Config {
	out := cfg
	if cfg.Consumers.Web.Filters != nil {
		out.Consumers.Web.Filters = make(map[string]map[string]bool, len(cfg.Consumers.Web.Filters))
		for platform, kinds := range cfg.Consumers.Web.Filters {
			copied := make(map[string]bool, len(kinds))
			for kind, enabled := range kinds {
				copied[kind] = enabled
			}
			out.Consumers.Web.Filters[platform] = copied
		}
	}
	out.Consumers.Web.Highlight.Rules = slices.Clone(cfg.Consumers.Web.Highlight.Rules)
	for i := range out.Consumers.Web.Highlight.Rules {
		out.Consumers.Web.Highlight.Rules[i].Platforms = slices.Clone(cfg.Consumers.Web.Highlight.Rules[i].Platforms)
	}
	out.Consumers.OSC.Rules = slices.Clone(cfg.Consumers.OSC.Rules)
	for i := range out.Consumers.OSC.Rules {
		out.Consumers.OSC.Rules[i].Platforms = slices.Clone(cfg.Consumers.OSC.Rules[i].Platforms)
	}
	out.Consumers.VTS.Parameters = slices.Clone(cfg.Consumers.VTS.Parameters)
	out.Consumers.VTS.Rules = slices.Clone(cfg.Consumers.VTS.Rules)
	for i := range out.Consumers.VTS.Rules {
		out.Consumers.VTS.Rules[i].Platforms = slices.Clone(cfg.Consumers.VTS.Rules[i].Platforms)
	}
	out.Consumers.Webhook.Rules = slices.Clone(cfg.Consumers.Webhook.Rules)
	for i := range out.Consumers.Webhook.Rules {
		out.Consumers.Webhook.Rules[i].Platforms = slices.Clone(cfg.Consumers.Webhook.Rules[i].Platforms)
	}
	out.Consumers.DGLab.CustomWaveforms = slices.Clone(cfg.Consumers.DGLab.CustomWaveforms)
	out.Consumers.DGLab.Rules = slices.Clone(cfg.Consumers.DGLab.Rules)
	for i := range out.Consumers.DGLab.Rules {
		out.Consumers.DGLab.Rules[i].Platforms = slices.Clone(cfg.Consumers.DGLab.Rules[i].Platforms)
		out.Consumers.DGLab.Rules[i].DeviceSlots = slices.Clone(cfg.Consumers.DGLab.Rules[i].DeviceSlots)
	}
	return out
}

// PreviewLanguage returns the language configured for --help without creating
// or modifying any file. Missing, empty or unreadable configurations fall back
// to the detected system language.
func PreviewLanguage(overrides Overrides) string {
	exePath, err := os.Executable()
	if err != nil {
		return i18n.DetectLanguage()
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	cwd, _ := os.Getwd()
	var ignored []string
	path := resolveConfigPath(overrides.ConfigPath, os.Getenv("LIVE_RECHAT_CONFIG"), filepath.Dir(exePath), cwd, &ignored)
	var probe struct {
		App struct {
			Language string `toml:"language"`
		} `toml:"app"`
	}
	if _, err := toml.DecodeFile(path, &probe); err == nil {
		if language, ok := i18n.Parse(probe.App.Language); ok {
			return language
		}
	}
	return i18n.DetectLanguage()
}

// unknownKeysError reports keys that no longer exist instead of ignoring them.
// A mistyped or removed option would otherwise fall back to a default silently.
func unknownKeysError(path string, meta toml.MetaData) error {
	keys := meta.Undecoded()
	if len(keys) == 0 {
		return nil
	}
	names := make([]string, 0, len(keys))
	for _, key := range keys {
		names = append(names, key.String())
	}
	sort.Strings(names)
	return fmt.Errorf("config file %s contains unknown keys: %s; remove or fix them and restart", path, strings.Join(names, ", "))
}

func resolveConfigPath(flagPath, envPath, exeDir, cwd string, overrides *[]string) string {
	if flagPath != "" {
		abs, _ := filepath.Abs(flagPath)
		*overrides = append(*overrides, "config_path (cli)")
		return abs
	}
	if envPath != "" {
		abs, _ := filepath.Abs(envPath)
		*overrides = append(*overrides, "config_path (env)")
		return abs
	}
	exeConfig := filepath.Join(exeDir, DefaultConfigName)
	if _, err := os.Stat(exeConfig); err == nil {
		return exeConfig
	}
	if cwd != "" && !samePath(cwd, exeDir) {
		cwdConfig := filepath.Join(cwd, DefaultConfigName)
		if _, err := os.Stat(cwdConfig); err == nil {
			return cwdConfig
		}
	}
	return exeConfig
}

func resolveDataDir(configDataDir, flagDataDir, configDir string, overrides *[]string) (string, error) {
	dir := configDataDir
	if dir == "" {
		dir = filepath.Join(configDir, "data")
	}
	if envDir := strings.TrimSpace(os.Getenv("LIVE_RECHAT_DATA_DIR")); envDir != "" {
		dir = envDir
		*overrides = append(*overrides, "data_dir (env)")
	}
	if flagDataDir != "" {
		dir = flagDataDir
		*overrides = append(*overrides, "data_dir (cli)")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(configDir, dir)
	}
	return filepath.Abs(dir)
}

// resolveTLSFilePaths makes relative certificate paths independent of the
// working directory later in the process lifecycle.
func resolveTLSFilePaths(cfg *Config) {
	cfg.Server.TLSCertFile = absoluteIfSet(cfg.Server.TLSCertFile)
	cfg.Server.TLSKeyFile = absoluteIfSet(cfg.Server.TLSKeyFile)
}

func absoluteIfSet(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func applyEnvironment(cfg *Config, rt *Runtime) {
	if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_HTTPS")); v != "" {
		if enabled, err := strconv.ParseBool(v); err == nil {
			cfg.Server.HTTPS = enabled
			rt.Overrides = append(rt.Overrides, "server.https (env)")
		}
	}
	if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_TLS_CERT")); v != "" {
		cfg.Server.TLSCertFile = v
		rt.Overrides = append(rt.Overrides, "server.tls_cert_file (env)")
	}
	if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_TLS_KEY")); v != "" {
		cfg.Server.TLSKeyFile = v
		rt.Overrides = append(rt.Overrides, "server.tls_key_file (env)")
	}
	if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_HOST")); v != "" {
		cfg.Server.Host = v
		rt.Overrides = append(rt.Overrides, "server.host (env)")
	}
	if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_PORT")); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.Server.Port = p
			rt.Overrides = append(rt.Overrides, "server.port (env)")
		}
	}
	if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_LOGLEVEL")); v != "" {
		cfg.App.LogLevel = v
		rt.Overrides = append(rt.Overrides, "app.loglevel (env)")
	} else if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_DEBUG")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil && b {
			cfg.App.LogLevel = "debug"
			rt.Overrides = append(rt.Overrides, "app.loglevel (env)")
		}
	}
	if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_LOG")); v != "" {
		applyLogTarget(cfg, v)
		rt.Overrides = append(rt.Overrides, "app.log_output (env)")
	}
	if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_LOG_MAX_MB")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.App.LogMaxMB = n
			rt.Overrides = append(rt.Overrides, "app.log_max_mb (env)")
		}
	}
	if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_BROWSER")); v != "" {
		cfg.Browser.Executable = v
		rt.Overrides = append(rt.Overrides, "browser.executable (env)")
	}
	if v := strings.TrimSpace(os.Getenv("LIVE_RECHAT_PERSIST_QUEUE")); v != "" {
		if enabled, err := strconv.ParseBool(v); err == nil {
			cfg.Middleware.PersistQueue = enabled
			rt.Overrides = append(rt.Overrides, "middleware.persist_queue (env)")
		}
	}
}

func applyOverrides(cfg *Config, overrides Overrides, rt *Runtime) {
	if overrides.HTTPS != nil {
		cfg.Server.HTTPS = *overrides.HTTPS
		rt.Overrides = append(rt.Overrides, "server.https (cli)")
	}
	if overrides.TLSCertFile != "" {
		cfg.Server.TLSCertFile = overrides.TLSCertFile
		rt.Overrides = append(rt.Overrides, "server.tls_cert_file (cli)")
	}
	if overrides.TLSKeyFile != "" {
		cfg.Server.TLSKeyFile = overrides.TLSKeyFile
		rt.Overrides = append(rt.Overrides, "server.tls_key_file (cli)")
	}
	if overrides.Host != "" {
		cfg.Server.Host = overrides.Host
		rt.Overrides = append(rt.Overrides, "server.host (cli)")
	}
	if overrides.PortSet {
		cfg.Server.Port = overrides.Port
		rt.Overrides = append(rt.Overrides, "server.port (cli)")
	}
	if overrides.LogLevel != "" {
		cfg.App.LogLevel = overrides.LogLevel
		rt.Overrides = append(rt.Overrides, "app.loglevel (cli)")
	} else if overrides.Debug != nil && *overrides.Debug {
		cfg.App.LogLevel = "debug"
		rt.Overrides = append(rt.Overrides, "app.loglevel (cli)")
	}
	if overrides.Log != "" {
		applyLogTarget(cfg, overrides.Log)
		rt.Overrides = append(rt.Overrides, "app.log_output (cli)")
	}
	if overrides.LogMaxMBSet {
		cfg.App.LogMaxMB = overrides.LogMaxMB
		rt.Overrides = append(rt.Overrides, "app.log_max_mb (cli)")
	}
	if overrides.Browser != "" {
		cfg.Browser.Executable = overrides.Browser
		rt.Overrides = append(rt.Overrides, "browser.executable (cli)")
	}
	if overrides.PersistQueue != nil {
		cfg.Middleware.PersistQueue = *overrides.PersistQueue
		rt.Overrides = append(rt.Overrides, "middleware.persist_queue (cli)")
	}
}

func applyLogTarget(cfg *Config, value string) {
	value = strings.TrimSpace(value)
	if strings.EqualFold(value, "stdout") {
		cfg.App.LogOutput = "stdout"
		cfg.App.LogDir = ""
		return
	}
	cfg.App.LogOutput = "file"
	cfg.App.LogDir = value
}

// normalizePlatforms trims and deduplicates the selected platforms.
func normalizePlatforms(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

// ResolveLanguage replaces an empty language with the detected system language
// and maps locale aliases (for example zh_CN or en-US) to a supported tag.
// Unsupported values are left unchanged so Validate can report them.
func (c *Config) ResolveLanguage() {
	value := strings.TrimSpace(c.App.Language)
	if value == "" {
		c.App.Language = i18n.DetectLanguage()
		return
	}
	if language, ok := i18n.Parse(value); ok {
		c.App.Language = language
	}
}

// normalizeCollections fills missing filter defaults and makes empty rule and
// parameter lists non-nil, so an explicit empty list also stays empty across a
// save and reload instead of inheriting a default from the next load.
func normalizeCollections(cfg *Config) {
	if cfg.Consumers.Web.Filters == nil {
		cfg.Consumers.Web.Filters = defaultFilters()
	}
	if cfg.Consumers.Web.Highlight.Rules == nil {
		cfg.Consumers.Web.Highlight.Rules = []WebHighlightRule{}
	}
	if cfg.Consumers.OSC.Rules == nil {
		cfg.Consumers.OSC.Rules = []OSCRule{}
	}
	if cfg.Consumers.VTS.Parameters == nil {
		cfg.Consumers.VTS.Parameters = []VTSParameter{}
	}
	if cfg.Consumers.VTS.Rules == nil {
		cfg.Consumers.VTS.Rules = []VTSRule{}
	}
	if cfg.Consumers.Webhook.Rules == nil {
		cfg.Consumers.Webhook.Rules = []WebhookRule{}
	}
	if cfg.Consumers.DGLab.Rules == nil {
		cfg.Consumers.DGLab.Rules = []DGLabRule{}
	}
}

// normalize fills semantic defaults for empty fields. Numeric settings are
// already populated from Default before decoding, so explicit out-of-range
// values are left for Validate to report instead of being silently replaced.
func normalize(cfg *Config) {
	normalizeCollections(cfg)
	defaults := defaultFilters()
	for _, platform := range domain.AllPlatforms {
		if cfg.Consumers.Web.Filters[platform] == nil {
			cfg.Consumers.Web.Filters[platform] = defaults[platform]
			continue
		}
		for _, kind := range domain.AllKinds {
			if _, exists := cfg.Consumers.Web.Filters[platform][string(kind)]; !exists {
				cfg.Consumers.Web.Filters[platform][string(kind)] = defaults[platform][string(kind)]
			}
		}
	}
	if cfg.App.Theme == "" {
		cfg.App.Theme = "auto"
	}
	cfg.ResolveLanguage()
	if cfg.Consumers.Web.Theme == "" {
		cfg.Consumers.Web.Theme = "auto"
	}
	if cfg.App.LogLevel == "" {
		cfg.App.LogLevel = "info"
	}
	cfg.App.LogLevel = strings.ToLower(strings.TrimSpace(cfg.App.LogLevel))
	if cfg.App.LogLevel == "warning" {
		cfg.App.LogLevel = "warn"
	}
	cfg.Server.TrustedProxies = strings.TrimSpace(cfg.Server.TrustedProxies)
	if cfg.App.LogOutput == "" {
		cfg.App.LogOutput = "file"
	}
	if cfg.Server.Host == "" {
		cfg.Server.Host = "127.0.0.1"
	}
	if cfg.Sources.Bilibili.Method == "" {
		cfg.Sources.Bilibili.Method = "official"
	}
	cfg.Sources.Bilibili.AppID = strings.TrimSpace(cfg.Sources.Bilibili.AppID)
	cfg.Sources.Bilibili.SignURL = strings.TrimSpace(cfg.Sources.Bilibili.SignURL)
	if cfg.Sources.Kuaishou.Method == "" {
		cfg.Sources.Kuaishou.Method = "companion"
	}
	cfg.Sources.Kuaishou.Executable = strings.TrimSpace(cfg.Sources.Kuaishou.Executable)
	if cfg.Sources.Kuaishou.RelayURL == "" {
		cfg.Sources.Kuaishou.RelayURL = "ws://127.0.0.1:8888"
	}
	if cfg.Sources.AcFun.Method == "" {
		cfg.Sources.AcFun.Method = "anonymous"
	}
	cfg.Sources.AcFun.Room = strings.TrimSpace(cfg.Sources.AcFun.Room)
	cfg.Sources.AcFun.Cookie = strings.TrimSpace(cfg.Sources.AcFun.Cookie)
	if cfg.Sources.YouTube.Method == "" {
		cfg.Sources.YouTube.Method = "official"
	}
	cfg.Sources.YouTube.Target = strings.TrimSpace(cfg.Sources.YouTube.Target)
	cfg.Sources.YouTube.APIKey = strings.TrimSpace(cfg.Sources.YouTube.APIKey)
	if cfg.Sources.Twitch.Method == "" {
		cfg.Sources.Twitch.Method = "eventsub"
	}
	cfg.Sources.Twitch.Channel = strings.TrimSpace(cfg.Sources.Twitch.Channel)
	cfg.Sources.Twitch.ClientID = strings.TrimSpace(cfg.Sources.Twitch.ClientID)
	cfg.Sources.Twitch.ClientSecret = strings.TrimSpace(cfg.Sources.Twitch.ClientSecret)
	cfg.Sources.Twitch.AccessToken = strings.TrimSpace(cfg.Sources.Twitch.AccessToken)
	cfg.Sources.Twitch.RefreshToken = strings.TrimSpace(cfg.Sources.Twitch.RefreshToken)
	cfg.Consumers.Web.CSSOverride = SanitizeCSSOverride(cfg.Consumers.Web.CSSOverride)
	for i := range cfg.Consumers.Web.Highlight.Rules {
		rule := &cfg.Consumers.Web.Highlight.Rules[i]
		if rule.ID == "" {
			rule.ID = fmt.Sprintf("highlight-%d", i+1)
		}
		rule.Platforms = normalizePlatforms(rule.Platforms)
		rule.Kind = strings.TrimSpace(rule.Kind)
		rule.MappingName = strings.TrimSpace(rule.MappingName)
	}
	if cfg.Consumers.OSC.Host == "" {
		cfg.Consumers.OSC.Host = "127.0.0.1"
	}
	if cfg.Consumers.OSC.AddressPrefix == "" {
		cfg.Consumers.OSC.AddressPrefix = "/avatar/parameters/"
	}
	for i := range cfg.Consumers.OSC.Rules {
		rule := &cfg.Consumers.OSC.Rules[i]
		if rule.ID == "" {
			rule.ID = fmt.Sprintf("rule-%d", i+1)
		}
		rule.Platforms = normalizePlatforms(rule.Platforms)
		rule.Kind = strings.TrimSpace(rule.Kind)
		rule.MappingName = strings.TrimSpace(rule.MappingName)
		if rule.ValueType == "" {
			rule.ValueType = "bool"
		}
		if rule.Param == "" {
			rule.Param = "LiveEvent"
		}
	}
	vts := &cfg.Consumers.VTS
	vts.Host = strings.Trim(strings.TrimSpace(vts.Host), "[]")
	if vts.Host == "" {
		vts.Host = "127.0.0.1"
	}
	vts.AuthenticationToken = strings.TrimSpace(vts.AuthenticationToken)
	for i := range vts.Parameters {
		parameter := &vts.Parameters[i]
		parameter.Name = strings.TrimSpace(parameter.Name)
		parameter.Explanation = strings.TrimSpace(parameter.Explanation)
	}
	for i := range vts.Rules {
		rule := &vts.Rules[i]
		if rule.ID == "" {
			rule.ID = fmt.Sprintf("vts-%d", i+1)
		}
		rule.Platforms = normalizePlatforms(rule.Platforms)
		rule.Kind = strings.TrimSpace(rule.Kind)
		rule.MappingName = strings.TrimSpace(rule.MappingName)
		rule.Action = strings.ToLower(strings.TrimSpace(rule.Action))
		if rule.Action == "" {
			rule.Action = "hotkey"
		}
		rule.HotkeyID = strings.TrimSpace(rule.HotkeyID)
		rule.ParameterName = strings.TrimSpace(rule.ParameterName)
	}
	for i := range cfg.Consumers.Webhook.Rules {
		rule := &cfg.Consumers.Webhook.Rules[i]
		if rule.ID == "" {
			rule.ID = fmt.Sprintf("webhook-%d", i+1)
		}
		rule.Platforms = normalizePlatforms(rule.Platforms)
		rule.Kind = strings.TrimSpace(rule.Kind)
		rule.MappingName = strings.TrimSpace(rule.MappingName)
		rule.URL = strings.TrimSpace(rule.URL)
	}
	cfg.Consumers.DGLab.CustomWaveforms = normalizeCustomWaveforms(cfg.Consumers.DGLab.CustomWaveforms)
	for i := range cfg.Consumers.DGLab.Rules {
		rule := &cfg.Consumers.DGLab.Rules[i]
		if rule.ID == "" {
			rule.ID = fmt.Sprintf("dglab-%d", i+1)
		}
		rule.Platforms = normalizePlatforms(rule.Platforms)
		rule.Kind = strings.TrimSpace(rule.Kind)
		rule.MappingName = strings.TrimSpace(rule.MappingName)
		rule.DeviceSlots = normalizePlatforms(rule.DeviceSlots)
		rule.Channel = strings.ToUpper(strings.TrimSpace(rule.Channel))
		if rule.Channel == "" {
			rule.Channel = "A"
		}
		rule.Waveform = strings.ToLower(strings.TrimSpace(rule.Waveform))
		if rule.DurationMS == 0 {
			rule.DurationMS = DGLabDurationDefaultMS
		}
	}
	if !cfg.Consumers.Web.ShowPresent && cfg.Consumers.Web.Enabled {
		// Keep the explicitly stored false value; this branch documents intent.
	}
}

// Save writes TOML atomically.
func Save(path string, cfg Config) error {
	data, err := toml.Marshal(cfg)
	if err != nil {
		return err
	}
	header := []byte("# live-rechat 配置\n# 可通过本地网页保存，或直接编辑后重启。\n\n")
	body := append(header, data...)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func validRuleName(name string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(name)) <= RuleNameMaxRunes
}

func appendRuleCountProblem(problems []string, consumer string, count int) []string {
	if count > MaxRulesPerConsumer {
		problems = append(problems, fmt.Sprintf("%s accepts at most %d rules, remove some rules and try again", consumer, MaxRulesPerConsumer))
	}
	return problems
}

// ValidOSCParamName accepts ASCII identifiers and printable non-ASCII
// characters. VRChat escapes the latter into \uXXXX sequences when it builds
// the OSC address, so a Chinese parameter name is usable but still one token.
func ValidOSCParamName(name string) bool {
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 64 {
		return false
	}
	for _, r := range name {
		if r < utf8.RuneSelf {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '.' {
				continue
			}
			return false
		}
		if !unicode.IsPrint(r) || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// validateWebhookURL returns a sentence suffix that follows the rule label.
func validateWebhookURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("is missing a push URL")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return errors.New("has an invalid push URL, check it and try again")
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("must have a push URL starting with http:// or https://")
	}
	return nil
}

func validRuleValue(valueType, raw string) bool {
	raw = strings.TrimSpace(raw)
	switch valueType {
	case "bool":
		return raw == "" || strings.EqualFold(raw, "true") || strings.EqualFold(raw, "false") || raw == "0" || raw == "1"
	case "int":
		n, err := strconv.ParseInt(raw, 10, 32)
		return err == nil && n >= -2147483648 && n <= 2147483647
	case "float":
		f, err := strconv.ParseFloat(raw, 64)
		return err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	default:
		return false
	}
}

// validVTSParameterName follows the VTube Studio public API: 4-32 ASCII
// alphanumeric characters, with no spaces or punctuation.
func validVTSParameterName(name string) bool {
	if len(name) < 4 || len(name) > 32 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

func validVTSHost(host string) bool {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if host == "" || len(host) > 253 {
		return false
	}
	if host == "localhost" || net.ParseIP(host) != nil {
		return true
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' {
				continue
			}
			return false
		}
	}
	return true
}

func validVTSHotkeyID(id string) bool {
	return id != "" && len(id) <= VTSHotkeyIDMaxBytes && utf8.ValidString(id) && strings.IndexFunc(id, unicode.IsControl) < 0
}

func validVTSValue(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= -VTSValueLimit && value <= VTSValueLimit
}

// finiteAmounts reports whether every amount is a regular number. TOML accepts
// nan and inf, which pass the range checks while making a rule never match.
func finiteAmounts(values ...float64) bool {
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return false
		}
	}
	return true
}

// Validate returns actionable configuration errors.
func (c Config) Validate() error {
	var problems []string
	if c.SchemaVersion != schemaVersion {
		problems = append(problems, fmt.Sprintf("schema_version must be %d, got %d; reload the page and try again", schemaVersion, c.SchemaVersion))
	}
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		problems = append(problems, "server port must be between 1 and 65535")
	}
	if strings.TrimSpace(c.Server.Host) == "" {
		problems = append(problems, "server listen address must not be empty")
	}
	if c.App.LogOutput != "file" && c.App.LogOutput != "stdout" {
		problems = append(problems, "log output must be stdout or file")
	}
	switch c.App.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		problems = append(problems, "log level must be debug, info, warn or error")
	}
	if c.App.LogMaxMB < 1 || c.App.LogMaxMB > 1024 {
		problems = append(problems, "log size limit must be between 1 and 1024 MB")
	}
	if c.App.Theme != "auto" && c.App.Theme != "light" && c.App.Theme != "dark" {
		problems = append(problems, "app theme must be auto, light or dark")
	}
	// An empty language means "detect at startup"; other unsupported values are
	// configuration mistakes.
	if c.App.Language != "" && !i18n.Supported(c.App.Language) {
		problems = append(problems, "app language must be zh-Hans, zh-Hant, ja or en")
	}
	if c.Consumers.Web.Theme != "auto" && c.Consumers.Web.Theme != "light" && c.Consumers.Web.Theme != "dark" {
		problems = append(problems, "overlay theme must be auto, light or dark")
	}
	if css := c.Consumers.Web.CSSOverride; strings.TrimSpace(css) != "" {
		if len(css) > CSSOverrideMaxBytes {
			problems = append(problems, "CSS override exceeds 64 KB, shorten it and try again")
		} else if SanitizeCSSOverride(css) != normalizeCSSNewlines(css) {
			problems = append(problems, "CSS override contains unsupported syntax (style/script tags, @import, javascript:), remove it and save again")
		}
	}
	if net.ParseIP(c.Server.Host) == nil && strings.TrimSpace(c.Server.Host) != "localhost" {
		if strings.ContainsAny(c.Server.Host, " /:") {
			problems = append(problems, "listen address format is invalid, use 127.0.0.1 or 0.0.0.0")
		}
	}
	if _, err := ParseIPRanges(c.Server.TrustedProxies); err != nil {
		problems = append(problems, "invalid trusted reverse proxy address: "+err.Error())
	}
	if c.Server.AvatarConcurrency < 1 || c.Server.AvatarConcurrency > avatarConcurrencyMax {
		problems = append(problems, fmt.Sprintf("avatar_concurrency must be between 1 and %d", avatarConcurrencyMax))
	}
	if c.Middleware.PersistQueueFsyncMS < 0 || c.Middleware.PersistQueueFsyncMS > PersistQueueFsyncMaxMS {
		problems = append(problems, fmt.Sprintf("persist_queue_fsync_ms must be between 0 and %d", PersistQueueFsyncMaxMS))
	}
	if c.Middleware.ReorderWindowMS < 0 || c.Middleware.ReorderWindowMS > reorderWindowMSMax {
		problems = append(problems, fmt.Sprintf("reorder_window_ms must be between 0 and %d", reorderWindowMSMax))
	}
	if c.Middleware.HistorySize < 1 || c.Middleware.HistorySize > historySizeMax {
		problems = append(problems, fmt.Sprintf("history_size must be between 1 and %d", historySizeMax))
	}
	if c.Consumers.Web.MaxMessages < 1 || c.Consumers.Web.MaxMessages > maxMessagesMax {
		problems = append(problems, fmt.Sprintf("max_messages must be between 1 and %d", maxMessagesMax))
	}
	if c.Consumers.Web.MaxMessages > c.Middleware.HistorySize {
		problems = append(problems, fmt.Sprintf("max_messages must not exceed history_size (%d)", c.Middleware.HistorySize))
	}
	if c.Consumers.Web.PresentTTLSeconds < 1 || c.Consumers.Web.PresentTTLSeconds > presenceTTLSecondsMax {
		problems = append(problems, fmt.Sprintf("present_ttl_seconds must be between 1 and %d", presenceTTLSecondsMax))
	}
	if c.Consumers.Web.PresentLimit < 1 || c.Consumers.Web.PresentLimit > presentLimitMax {
		problems = append(problems, fmt.Sprintf("present_limit must be between 1 and %d", presentLimitMax))
	}
	if c.Consumers.Web.WSClientLimit < 1 || c.Consumers.Web.WSClientLimit > wsClientLimitMax {
		problems = append(problems, fmt.Sprintf("ws_client_limit must be between 1 and %d", wsClientLimitMax))
	}
	if c.Consumers.Web.FontSize < 1 || c.Consumers.Web.FontSize > fontSizeMax {
		problems = append(problems, fmt.Sprintf("font_size must be between 1 and %d", fontSizeMax))
	}
	for platform, kinds := range c.Consumers.Web.Filters {
		if !slices.Contains(domain.AllPlatforms, platform) {
			problems = append(problems, fmt.Sprintf("overlay filters contain an unknown platform %q", platform))
			continue
		}
		for kind := range kinds {
			if !slices.Contains(domain.AllKinds, domain.Kind(kind)) {
				problems = append(problems, fmt.Sprintf("overlay filters contain an unknown message kind %q", kind))
			}
		}
	}
	if c.Sources.Demo.IntervalSeconds < 1 || c.Sources.Demo.IntervalSeconds > demoIntervalSecondsMax {
		problems = append(problems, fmt.Sprintf("demo interval must be between 1 and %d seconds", demoIntervalSecondsMax))
	}
	if c.Browser.LoginTimeoutMS < 1 || c.Browser.LoginTimeoutMS > loginTimeoutMSMax {
		problems = append(problems, fmt.Sprintf("login_timeout_ms must be between 1 and %d", loginTimeoutMSMax))
	}
	if c.Browser.DebugPort < 1 || c.Browser.DebugPort > 65535 {
		problems = append(problems, "browser debug_port must be between 1 and 65535")
	}
	certFileSet := strings.TrimSpace(c.Server.TLSCertFile) != ""
	keyFileSet := strings.TrimSpace(c.Server.TLSKeyFile) != ""
	certPEMSet := strings.TrimSpace(c.Server.TLSCertPEM) != ""
	keyPEMSet := strings.TrimSpace(c.Server.TLSKeyPEM) != ""
	if c.Server.HTTPS && !certFileSet && !keyFileSet && (!certPEMSet || !keyPEMSet) {
		problems = append(problems, "provide a certificate and private key before enabling HTTPS")
	}
	if certFileSet || keyFileSet {
		if certFileSet != keyFileSet {
			problems = append(problems, "provide the certificate and private key files together")
		} else if certPEM, keyPEM, err := c.TLSMaterial(); err != nil {
			problems = append(problems, err.Error())
		} else if _, err := tls.X509KeyPair(certPEM, keyPEM); err != nil {
			problems = append(problems, "certificate and private key files do not match, check both files")
		}
	} else if certPEMSet != keyPEMSet {
		problems = append(problems, "import the certificate and private key together")
	} else if certPEMSet {
		if _, err := tls.X509KeyPair([]byte(c.Server.TLSCertPEM), []byte(c.Server.TLSKeyPEM)); err != nil {
			problems = append(problems, "certificate and private key do not match, import an unencrypted PEM certificate and key again")
		}
	}
	bili := c.Sources.Bilibili
	if bili.Method != "web" && bili.Method != "official" {
		problems = append(problems, "set the Bilibili method to web or official")
	}
	if bili.Enabled {
		if bili.Method == "web" && strings.TrimSpace(bili.RoomID) == "" {
			problems = append(problems, "enter a room id before enabling Bilibili web mode")
		}
		if bili.Method == "official" && strings.TrimSpace(bili.IdentityCode) == "" {
			problems = append(problems, "enter the streamer identity code before enabling Bilibili official mode")
		}
		if bili.Method == "official" {
			if signURL := strings.TrimSpace(bili.SignURL); signURL != "" {
				if _, err := url.ParseRequestURI(signURL); err != nil {
					problems = append(problems, "the Bilibili identity code signing service URL is invalid")
				}
			}
		}
	}
	kuaishou := c.Sources.Kuaishou
	if kuaishou.Method != "web" && kuaishou.Method != "companion" && kuaishou.Method != "relay" {
		problems = append(problems, "set the Kuaishou method to web, companion or relay")
	}
	if kuaishou.Enabled {
		if kuaishou.Method == "web" && strings.TrimSpace(kuaishou.Room) == "" {
			problems = append(problems, "enter a room URL or Kuaishou ID before enabling Kuaishou web mode")
		}
		if kuaishou.Method == "relay" {
			u, err := url.Parse(kuaishou.RelayURL)
			if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Host == "" {
				problems = append(problems, "the Kuaishou relay URL must start with ws:// or wss://")
			}
		}
	}
	acfun := c.Sources.AcFun
	if acfun.Method != "anonymous" && acfun.Method != "login" {
		problems = append(problems, "set the AcFun method to anonymous or login")
	}
	if acfun.Enabled {
		if strings.TrimSpace(acfun.Room) == "" {
			problems = append(problems, "enter a room link or room number before enabling AcFun")
		}
		if acfun.Method == "login" && strings.TrimSpace(acfun.Cookie) == "" {
			problems = append(problems, "log in to AcFun before enabling the login method")
		}
	}
	youtube := c.Sources.YouTube
	if youtube.PollIntervalMS < 1000 || youtube.PollIntervalMS > 60000 {
		problems = append(problems, "the YouTube polling interval must be between 1000 and 60000 ms")
	}
	if youtube.Method != "official" && youtube.Method != "web" {
		problems = append(problems, "set the YouTube method to official or web")
	}
	if youtube.Enabled {
		if strings.TrimSpace(youtube.Target) == "" {
			problems = append(problems, "enter a YouTube video, live URL or channel before enabling YouTube")
		}
		if youtube.Method == "official" && strings.TrimSpace(youtube.APIKey) == "" {
			problems = append(problems, "enter a YouTube Data API key before enabling the official YouTube method")
		}
	}
	twitch := c.Sources.Twitch
	if twitch.Method != "eventsub" && twitch.Method != "irc" {
		problems = append(problems, "set the Twitch method to eventsub or irc")
	}
	if twitch.Enabled {
		if strings.TrimSpace(twitch.Channel) == "" {
			problems = append(problems, "enter a Twitch channel before enabling Twitch")
		}
		if strings.TrimSpace(twitch.AccessToken) == "" {
			problems = append(problems, "enter a Twitch access token before enabling Twitch")
		}
		if twitch.Method == "eventsub" && strings.TrimSpace(twitch.ClientID) == "" {
			problems = append(problems, "enter the Twitch application client ID before enabling EventSub")
		}
	}
	highlight := c.Consumers.Web.Highlight
	if highlight.History < 1 || highlight.History > webHighlightHistoryMax {
		problems = append(problems, fmt.Sprintf("highlight history must be between 1 and %d", webHighlightHistoryMax))
	}
	problems = appendRuleCountProblem(problems, "web highlight", len(highlight.Rules))
	for i, rule := range highlight.Rules {
		label := strings.TrimSpace(rule.Name)
		if label == "" {
			label = fmt.Sprintf("rule %d", i+1)
		}
		if !validRuleName(rule.Name) {
			problems = append(problems, fmt.Sprintf("highlight \"%s\" name must be at most %d characters", label, RuleNameMaxRunes))
		}
		if len(rule.Platforms) == 0 {
			problems = append(problems, fmt.Sprintf("highlight \"%s\" must select at least one platform", label))
		}
		for _, platform := range rule.Platforms {
			valid := false
			for _, p := range domain.AllPlatforms {
				if p == platform {
					valid = true
					break
				}
			}
			if !valid {
				problems = append(problems, fmt.Sprintf("highlight \"%s\" has an invalid platform", label))
				break
			}
		}
		if !domain.Kind(rule.Kind).Valid() {
			problems = append(problems, fmt.Sprintf("highlight \"%s\" has an invalid message kind", label))
		}
		if !finiteAmounts(rule.MinAmount, rule.MaxAmount) {
			problems = append(problems, fmt.Sprintf("highlight \"%s\" amount must be a finite number", label))
		}
		if rule.MinAmount < 0 || rule.MaxAmount < 0 {
			problems = append(problems, fmt.Sprintf("highlight \"%s\" amount must not be negative", label))
		}
		if rule.MaxAmount > 0 && rule.MinAmount > rule.MaxAmount {
			problems = append(problems, fmt.Sprintf("highlight \"%s\" minimum amount must not exceed maximum amount", label))
		}
		if pattern := strings.TrimSpace(rule.ContentRegex); pattern != "" {
			if _, err := regexp.Compile(pattern); err != nil {
				problems = append(problems, fmt.Sprintf("highlight \"%s\" has an invalid regular expression", label))
			}
		} else if rule.Kind == string(domain.KindMessage) {
			problems = append(problems, fmt.Sprintf("highlight \"%s\" chat messages require a regular expression", label))
		}
	}
	osc := c.Consumers.OSC
	if osc.Port < 1 || osc.Port > 65535 {
		problems = append(problems, "OSC port must be between 1 and 65535")
	}
	if osc.Enabled {
		if strings.TrimSpace(osc.Host) == "" {
			problems = append(problems, "OSC host must not be empty")
		}
		if !strings.HasPrefix(osc.AddressPrefix, "/") {
			problems = append(problems, "OSC address prefix must start with /")
		}
		if strings.IndexFunc(osc.AddressPrefix, unicode.IsSpace) >= 0 {
			problems = append(problems, "OSC address prefix must not contain spaces")
		}
	}
	problems = appendRuleCountProblem(problems, "OSC", len(osc.Rules))
	for i, rule := range osc.Rules {
		label := strings.TrimSpace(rule.Name)
		if label == "" {
			label = fmt.Sprintf("rule %d", i+1)
		}
		if !validRuleName(rule.Name) {
			problems = append(problems, fmt.Sprintf("OSC rule \"%s\" name must be at most %d characters", label, RuleNameMaxRunes))
		}
		param := strings.TrimSpace(rule.Param)
		if param == "" {
			problems = append(problems, fmt.Sprintf("OSC rule \"%s\" is missing a parameter name", label))
		} else if !ValidOSCParamName(param) {
			problems = append(problems, fmt.Sprintf("OSC rule \"%s\" parameter name may only contain letters, digits, underscores, dots and non-ASCII characters", label))
		}
		if rule.ValueType != "bool" && rule.ValueType != "int" && rule.ValueType != "float" {
			problems = append(problems, fmt.Sprintf("OSC rule \"%s\" has an invalid value type", label))
		} else {
			if !validRuleValue(rule.ValueType, rule.Value) {
				problems = append(problems, fmt.Sprintf("OSC rule \"%s\" trigger value does not match the value type", label))
			}
			if strings.TrimSpace(rule.ResetValue) != "" && !validRuleValue(rule.ValueType, rule.ResetValue) {
				problems = append(problems, fmt.Sprintf("OSC rule \"%s\" reset value does not match the value type", label))
			}
		}
		if !finiteAmounts(rule.MinAmount, rule.MaxAmount) {
			problems = append(problems, fmt.Sprintf("OSC rule \"%s\" amount must be a finite number", label))
		}
		if rule.MinAmount < 0 || rule.MaxAmount < 0 {
			problems = append(problems, fmt.Sprintf("OSC rule \"%s\" amount must not be negative", label))
		}
		if rule.MaxAmount > 0 && rule.MinAmount > rule.MaxAmount {
			problems = append(problems, fmt.Sprintf("OSC rule \"%s\" minimum amount must not exceed maximum amount", label))
		}
		if rule.ResetAfterMS < 0 || rule.ResetAfterMS > resetAfterMSMax {
			problems = append(problems, fmt.Sprintf("OSC rule \"%s\" reset timeout must be between 0 and %d ms", label, resetAfterMSMax))
		}
		for _, platform := range rule.Platforms {
			valid := false
			for _, p := range domain.AllPlatforms {
				if p == platform {
					valid = true
					break
				}
			}
			if !valid {
				problems = append(problems, fmt.Sprintf("OSC rule \"%s\" has an invalid platform", label))
				break
			}
		}
		if !domain.Kind(rule.Kind).Valid() {
			problems = append(problems, fmt.Sprintf("OSC rule \"%s\" has an invalid message kind", label))
		}
		if strings.TrimSpace(rule.ContentRegex) != "" {
			if _, err := regexp.Compile(rule.ContentRegex); err != nil {
				problems = append(problems, fmt.Sprintf("OSC rule \"%s\" has an invalid regular expression", label))
			}
		} else if rule.Kind == string(domain.KindMessage) {
			problems = append(problems, fmt.Sprintf("OSC rule \"%s\" chat messages require a regular expression", label))
		}
	}
	problems = append(problems, validateVTS(c.Consumers.VTS)...)
	webhook := c.Consumers.Webhook
	if webhook.TimeoutMS < webhookTimeoutMin || webhook.TimeoutMS > webhookTimeoutMax {
		problems = append(problems, fmt.Sprintf("webhook timeout must be between %d and %d ms", webhookTimeoutMin, webhookTimeoutMax))
	}
	problems = appendRuleCountProblem(problems, "webhook", len(webhook.Rules))
	for i, rule := range webhook.Rules {
		label := strings.TrimSpace(rule.Name)
		if label == "" {
			label = fmt.Sprintf("rule %d", i+1)
		}
		if !validRuleName(rule.Name) {
			problems = append(problems, fmt.Sprintf("webhook rule \"%s\" name must be at most %d characters", label, RuleNameMaxRunes))
		}
		if err := validateWebhookURL(rule.URL); err != nil {
			problems = append(problems, fmt.Sprintf("webhook rule \"%s\" %s", label, err.Error()))
		}
		if !finiteAmounts(rule.MinAmount, rule.MaxAmount) {
			problems = append(problems, fmt.Sprintf("webhook rule \"%s\" amount must be a finite number", label))
		}
		if rule.MinAmount < 0 || rule.MaxAmount < 0 {
			problems = append(problems, fmt.Sprintf("webhook rule \"%s\" amount must not be negative", label))
		}
		if rule.MaxAmount > 0 && rule.MinAmount > rule.MaxAmount {
			problems = append(problems, fmt.Sprintf("webhook rule \"%s\" minimum amount must not exceed maximum amount", label))
		}
		for _, platform := range rule.Platforms {
			valid := false
			for _, p := range domain.AllPlatforms {
				if p == platform {
					valid = true
					break
				}
			}
			if !valid {
				problems = append(problems, fmt.Sprintf("webhook rule \"%s\" has an invalid platform", label))
				break
			}
		}
		if !domain.Kind(rule.Kind).Valid() {
			problems = append(problems, fmt.Sprintf("webhook rule \"%s\" has an invalid message kind", label))
		}
		if strings.TrimSpace(rule.ContentRegex) != "" {
			if _, err := regexp.Compile(rule.ContentRegex); err != nil {
				problems = append(problems, fmt.Sprintf("webhook rule \"%s\" has an invalid regular expression", label))
			}
		} else if rule.Kind == string(domain.KindMessage) {
			problems = append(problems, fmt.Sprintf("webhook rule \"%s\" chat messages require a regular expression", label))
		}
	}
	dglabCfg := c.Consumers.DGLab
	if dglabCfg.MaxIntensity < 1 || dglabCfg.MaxIntensity > DGLabMaxIntensityMax {
		problems = append(problems, fmt.Sprintf("dglab maximum intensity must be between 1 and %d", DGLabMaxIntensityMax))
	}
	if len(dglabCfg.CustomWaveforms) > DGLabCustomWaveformCount {
		problems = append(problems, fmt.Sprintf("dglab accepts at most %d custom waveforms", DGLabCustomWaveformCount))
	}
	for index := 0; index < len(dglabCfg.CustomWaveforms) && index < DGLabCustomWaveformCount; index++ {
		text := strings.TrimSpace(dglabCfg.CustomWaveforms[index])
		if text == "" {
			continue
		}
		if _, err := dglab.ParseWaveform(text); err != nil {
			problems = append(problems, fmt.Sprintf("dglab custom waveform %d is invalid: %v", index+1, err))
		}
	}
	problems = appendRuleCountProblem(problems, "DG-LAB", len(dglabCfg.Rules))
	for i, rule := range dglabCfg.Rules {
		label := strings.TrimSpace(rule.Name)
		if label == "" {
			label = fmt.Sprintf("rule %d", i+1)
		}
		if !validRuleName(rule.Name) {
			problems = append(problems, fmt.Sprintf("dglab rule \"%s\" name must be at most %d characters", label, RuleNameMaxRunes))
		}
		if rule.Channel != "A" && rule.Channel != "B" {
			problems = append(problems, fmt.Sprintf("dglab rule \"%s\" channel must be A or B", label))
		}
		if rule.Intensity < 0 || rule.Intensity > DGLabIntensityMax {
			problems = append(problems, fmt.Sprintf("dglab rule \"%s\" intensity must be between 0 and %d", label, DGLabIntensityMax))
		}
		if rule.DurationMS < DGLabDurationMinMS || rule.DurationMS > DGLabDurationMaxMS {
			problems = append(problems, fmt.Sprintf("dglab rule \"%s\" duration must be between %d and %d ms", label, DGLabDurationMinMS, DGLabDurationMaxMS))
		}
		if rule.Waveform != "" && !dglabCfg.WaveformValid(rule.Waveform) {
			if _, custom := dglab.SlotIndex(rule.Waveform); custom {
				problems = append(problems, fmt.Sprintf("dglab rule \"%s\" uses custom waveform %q, but that slot is empty", label, rule.Waveform))
			} else {
				problems = append(problems, fmt.Sprintf("dglab rule \"%s\" has an unknown waveform preset", label))
			}
		}
		if rule.Intensity == 0 && rule.Waveform == "" {
			problems = append(problems, fmt.Sprintf("dglab rule \"%s\" must set a waveform or an intensity", label))
		}
		if !finiteAmounts(rule.MinAmount, rule.MaxAmount) {
			problems = append(problems, fmt.Sprintf("dglab rule \"%s\" amount must be a finite number", label))
		}
		if rule.MinAmount < 0 || rule.MaxAmount < 0 {
			problems = append(problems, fmt.Sprintf("dglab rule \"%s\" amount must not be negative", label))
		}
		if rule.MaxAmount > 0 && rule.MinAmount > rule.MaxAmount {
			problems = append(problems, fmt.Sprintf("dglab rule \"%s\" minimum amount must not exceed maximum amount", label))
		}
		for _, platform := range rule.Platforms {
			valid := false
			for _, p := range domain.AllPlatforms {
				if p == platform {
					valid = true
					break
				}
			}
			if !valid {
				problems = append(problems, fmt.Sprintf("dglab rule \"%s\" has an invalid platform", label))
				break
			}
		}
		if !domain.Kind(rule.Kind).Valid() {
			problems = append(problems, fmt.Sprintf("dglab rule \"%s\" has an invalid message kind", label))
		}
		if strings.TrimSpace(rule.ContentRegex) != "" {
			if _, err := regexp.Compile(rule.ContentRegex); err != nil {
				problems = append(problems, fmt.Sprintf("dglab rule \"%s\" has an invalid regular expression", label))
			}
		} else if rule.Kind == string(domain.KindMessage) {
			problems = append(problems, fmt.Sprintf("dglab rule \"%s\" chat messages require a regular expression", label))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func validateVTS(vts VTSConfig) []string {
	var problems []string
	if !validVTSHost(vts.Host) {
		problems = append(problems, "VTube Studio host must be localhost, an IP address or a hostname without a scheme or path")
	}
	if vts.Port < 1 || vts.Port > 65535 {
		problems = append(problems, "VTube Studio port must be between 1 and 65535")
	}
	if vts.AuthenticationToken != "" {
		valid := len(vts.AuthenticationToken) <= 64
		for i := 0; valid && i < len(vts.AuthenticationToken); i++ {
			valid = vts.AuthenticationToken[i] >= 0x21 && vts.AuthenticationToken[i] <= 0x7e
		}
		if !valid {
			problems = append(problems, "VTube Studio authentication token is invalid, forget the verification and connect again")
		}
	}
	if len(vts.Parameters) > VTSMaxParameters {
		problems = append(problems, fmt.Sprintf("VTube Studio accepts at most %d custom parameters per plugin", VTSMaxParameters))
	}
	seenParameters := make(map[string]bool, len(vts.Parameters))
	for index, parameter := range vts.Parameters {
		label := parameter.Name
		if label == "" {
			label = fmt.Sprintf("parameter %d", index+1)
		}
		if !validVTSParameterName(parameter.Name) {
			problems = append(problems, fmt.Sprintf("VTube Studio parameter \"%s\" name must be 4-32 ASCII letters or digits", label))
		} else if seenParameters[strings.ToLower(parameter.Name)] {
			problems = append(problems, fmt.Sprintf("VTube Studio parameter \"%s\" is defined more than once", label))
		}
		seenParameters[strings.ToLower(parameter.Name)] = true
		if utf8.RuneCountInString(parameter.Explanation) > VTSExplanationMaxRunes {
			problems = append(problems, fmt.Sprintf("VTube Studio parameter \"%s\" explanation must be at most %d characters", label, VTSExplanationMaxRunes))
		}
		if !validVTSValue(parameter.Min) || !validVTSValue(parameter.Max) || !validVTSValue(parameter.DefaultValue) {
			problems = append(problems, fmt.Sprintf("VTube Studio parameter \"%s\" values must be finite numbers between -%d and %d", label, VTSValueLimit, VTSValueLimit))
		} else {
			if parameter.Min > parameter.Max {
				problems = append(problems, fmt.Sprintf("VTube Studio parameter \"%s\" minimum must not exceed maximum", label))
			}
			if parameter.DefaultValue < parameter.Min || parameter.DefaultValue > parameter.Max {
				problems = append(problems, fmt.Sprintf("VTube Studio parameter \"%s\" default value must be between minimum and maximum", label))
			}
		}
	}
	problems = appendRuleCountProblem(problems, "VTube Studio", len(vts.Rules))
	for i, rule := range vts.Rules {
		label := strings.TrimSpace(rule.Name)
		if label == "" {
			label = fmt.Sprintf("rule %d", i+1)
		}
		if !validRuleName(rule.Name) {
			problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" name must be at most %d characters", label, RuleNameMaxRunes))
		}
		switch rule.Action {
		case "hotkey":
			if !validVTSHotkeyID(strings.TrimSpace(rule.HotkeyID)) {
				problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" must select an available hotkey", label))
			}
		case "parameter":
			if !validVTSParameterName(strings.TrimSpace(rule.ParameterName)) {
				problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" must select a valid parameter name", label))
			}
			if !validVTSValue(rule.Value) {
				problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" value must be a finite number between -%d and %d", label, VTSValueLimit, VTSValueLimit))
			}
			if !validVTSValue(rule.ResetValue) {
				problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" reset value must be a finite number between -%d and %d", label, VTSValueLimit, VTSValueLimit))
			}
		default:
			problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" action must be hotkey or parameter", label))
		}
		// Values unused by a hotkey rule are still exposed by the config API,
		// where JSON cannot represent NaN or infinities.
		if rule.Action != "parameter" && !finiteAmounts(rule.Value, rule.ResetValue) {
			problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" values must be finite numbers between -%d and %d", label, VTSValueLimit, VTSValueLimit))
		}
		if rule.ResetAfterMS < 0 || rule.ResetAfterMS > resetAfterMSMax {
			problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" reset timeout must be between 0 and %d ms", label, resetAfterMSMax))
		}
		if !finiteAmounts(rule.MinAmount, rule.MaxAmount) {
			problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" amount must be a finite number", label))
		}
		if rule.MinAmount < 0 || rule.MaxAmount < 0 {
			problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" amount must not be negative", label))
		}
		if rule.MaxAmount > 0 && rule.MinAmount > rule.MaxAmount {
			problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" minimum amount must not exceed maximum amount", label))
		}
		for _, platform := range rule.Platforms {
			if !slices.Contains(domain.AllPlatforms, platform) {
				problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" has an invalid platform", label))
				break
			}
		}
		if !domain.Kind(rule.Kind).Valid() {
			problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" has an invalid message kind", label))
		}
		if strings.TrimSpace(rule.ContentRegex) != "" {
			if _, err := regexp.Compile(rule.ContentRegex); err != nil {
				problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" has an invalid regular expression", label))
			}
		} else if rule.Kind == string(domain.KindMessage) {
			problems = append(problems, fmt.Sprintf("VTube Studio rule \"%s\" chat messages require a regular expression", label))
		}
	}
	return problems
}

// BaseURL is the URL the local UI and browser use.
func (c Config) BaseURL() string {
	host := c.Server.Host
	if host == "0.0.0.0" || host == "::" || host == "" {
		host = "127.0.0.1"
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	scheme := "http"
	if c.Server.HTTPS {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s:%d", scheme, host, c.Server.Port)
}

// FiltersFor reports whether the web consumer may display platform/kind.
func (c Config) FiltersFor(platform string, kind domain.Kind) bool {
	fallback := kind != domain.KindInteraction
	if c.Consumers.Web.Filters == nil {
		return fallback
	}
	byKind, ok := c.Consumers.Web.Filters[platform]
	if !ok {
		return fallback
	}
	value, ok := byKind[string(kind)]
	if !ok {
		return fallback
	}
	return value
}

// SecretMarker replaces a stored credential in browser-facing configuration
// responses. The browser can tell whether a value is saved without receiving it.
const SecretMarker = "configured"

// MaskSecrets returns a copy with credentials replaced by their presence marker.
// The configuration API uses this for responses sent to the browser.
func (c Config) MaskSecrets() Config {
	copy := c
	mask := func(value *string) {
		if *value != "" {
			*value = SecretMarker
		}
	}
	mask(&copy.Sources.Bilibili.Cookie)
	mask(&copy.Sources.Bilibili.IdentityCode)
	mask(&copy.Sources.Kuaishou.Cookie)
	mask(&copy.Sources.Kuaishou.RelayToken)
	mask(&copy.Sources.AcFun.Cookie)
	mask(&copy.Sources.YouTube.APIKey)
	mask(&copy.Sources.Twitch.ClientSecret)
	mask(&copy.Sources.Twitch.AccessToken)
	mask(&copy.Sources.Twitch.RefreshToken)
	mask(&copy.Server.TLSCertPEM)
	mask(&copy.Server.TLSKeyPEM)
	mask(&copy.Consumers.VTS.AuthenticationToken)
	return copy
}

// PreserveMaskedSecrets restores the previous value wherever a masked
// configuration response was sent back unchanged. An empty value still clears
// the credential, and a real replacement value still replaces it.
func (c *Config) PreserveMaskedSecrets(previous Config) {
	restore := func(value *string, previous string) {
		if *value == SecretMarker {
			*value = previous
		}
	}
	restore(&c.Sources.Bilibili.Cookie, previous.Sources.Bilibili.Cookie)
	restore(&c.Sources.Bilibili.IdentityCode, previous.Sources.Bilibili.IdentityCode)
	restore(&c.Sources.Kuaishou.Cookie, previous.Sources.Kuaishou.Cookie)
	restore(&c.Sources.Kuaishou.RelayToken, previous.Sources.Kuaishou.RelayToken)
	restore(&c.Sources.AcFun.Cookie, previous.Sources.AcFun.Cookie)
	restore(&c.Sources.YouTube.APIKey, previous.Sources.YouTube.APIKey)
	restore(&c.Sources.Twitch.ClientSecret, previous.Sources.Twitch.ClientSecret)
	restore(&c.Sources.Twitch.AccessToken, previous.Sources.Twitch.AccessToken)
	restore(&c.Sources.Twitch.RefreshToken, previous.Sources.Twitch.RefreshToken)
	restore(&c.Server.TLSCertPEM, previous.Server.TLSCertPEM)
	restore(&c.Server.TLSKeyPEM, previous.Server.TLSKeyPEM)
	restore(&c.Consumers.VTS.AuthenticationToken, previous.Consumers.VTS.AuthenticationToken)
}

// Redacted returns a copy safe for diagnostics. It also hides Webhook addresses
// that the configuration API returns for editing.
func (c Config) Redacted() Config {
	copy := c.MaskSecrets()
	if len(copy.Consumers.Webhook.Rules) > 0 {
		rules := append([]WebhookRule(nil), copy.Consumers.Webhook.Rules...)
		for i := range rules {
			if rules[i].URL != "" {
				rules[i].URL = SecretMarker
			}
		}
		copy.Consumers.Webhook.Rules = rules
	}
	return copy
}

// PlatformInfo is used by diagnostics.
type PlatformInfo struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}

func HostIsLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
