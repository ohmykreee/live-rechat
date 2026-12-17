package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
)

type genRequest struct {
	Mode           string  `json:"mode"` // max, rate, presence_fill
	Rate           float64 `json:"rate,omitempty"`
	DurationMS     int64   `json:"duration_ms,omitempty"`
	Count          int64   `json:"count,omitempty"`
	VirtualSpanMS  int64   `json:"virtual_span_ms,omitempty"`
	Profile        string  `json:"profile"`
	UniquePresence bool    `json:"unique_presence,omitempty"`
	ChatOnly       bool    `json:"chat_only,omitempty"`
	Seed           uint64  `json:"seed,omitempty"`
	PoolSize       int     `json:"pool_size,omitempty"`
}

type genResult struct {
	Request    genRequest `json:"request"`
	Offered    uint64     `json:"offered"`
	Accepted   uint64     `json:"accepted"`
	ElapsedMS  int64      `json:"elapsed_ms"`
	FinishedAt time.Time  `json:"finished_at"`
}

type runSpec struct {
	Name string `json:"name"`

	WorkDir       string `json:"work_dir"`
	DBPath        string `json:"db_path"`
	WebPort       int    `json:"web_port"`
	ControlPort   int    `json:"control_port"`
	OSCPort       int    `json:"osc_port"`
	WebhookURL    string `json:"webhook_url"`
	MappingsTotal int    `json:"mappings_total"`

	Profile      string `json:"profile"`
	MaxConfig    bool   `json:"max_config"`
	FilterAll    bool   `json:"filter_all"`
	PersistQueue bool   `json:"persist_queue"`
	GoMaxProcs   int    `json:"gomaxprocs"`

	HistorySize         int `json:"history_size"`
	MaxMessages         int `json:"max_messages"`
	PresentTTLSeconds   int `json:"present_ttl_seconds"`
	PresentLimit        int `json:"present_limit"`
	WSClientLimit       int `json:"ws_client_limit"`
	ReorderWindowMS     int `json:"reorder_window_ms"`
	AvatarConcurrency   int `json:"avatar_concurrency"`
	HighlightHistory    int `json:"highlight_history"`
	PersistQueueFsyncMS int `json:"persist_queue_fsync_ms"`

	PrefillPresence int        `json:"prefill_presence"`
	Generation      genRequest `json:"generation"`
	WSClients       int        `json:"ws_clients"`
	SampleMS        int        `json:"sample_ms"`
}

func makeSpec(name, workRoot string) (runSpec, error) {
	spec := runSpec{
		Name:                name,
		WorkDir:             workRoot,
		DBPath:              filepath.Join(workRoot, "live-rechat.db"),
		Profile:             "max",
		MaxConfig:           true,
		FilterAll:           true,
		HistorySize:         50000,
		MaxMessages:         1000,
		PresentTTLSeconds:   86400,
		PresentLimit:        1000,
		WSClientLimit:       1024,
		ReorderWindowMS:     0,
		AvatarConcurrency:   64,
		HighlightHistory:    50,
		MappingsTotal:       4096,
		PrefillPresence:     100000,
		WSClients:           1,
		GoMaxProcs:          2,
		SampleMS:            500,
		PersistQueueFsyncMS: 1000,
	}
	spec.Generation = genRequest{Mode: "max", Profile: "max", Seed: 7}
	switch name {
	case "normal3_300":
		spec.Profile = "normal"
		spec.MaxConfig = false
		spec.FilterAll = false
		spec.HistorySize = 200
		spec.MaxMessages = 60
		spec.PresentTTLSeconds = 900
		spec.PresentLimit = 50
		spec.WSClientLimit = 32
		spec.ReorderWindowMS = 30
		spec.AvatarConcurrency = 8
		spec.HighlightHistory = 5
		spec.MappingsTotal = 0
		spec.PrefillPresence = 20000
		spec.SampleMS = 1000
		spec.Generation = genRequest{Mode: "rate", Rate: 300, DurationMS: 60000, Profile: "normal", Seed: 11}
	case "normal3_1000":
		spec.Profile = "normal"
		spec.MaxConfig = false
		spec.FilterAll = false
		spec.HistorySize = 200
		spec.MaxMessages = 60
		spec.PresentTTLSeconds = 900
		spec.PresentLimit = 50
		spec.WSClientLimit = 32
		spec.ReorderWindowMS = 30
		spec.AvatarConcurrency = 8
		spec.HighlightHistory = 5
		spec.MappingsTotal = 0
		spec.PrefillPresence = 20000
		spec.SampleMS = 1000
		spec.Generation = genRequest{Mode: "rate", Rate: 1000, DurationMS: 60000, Profile: "normal", Seed: 13}
	case "max_cal":
		spec.Generation = genRequest{Mode: "max", DurationMS: 15000, Profile: "max", UniquePresence: true, Seed: 17}
		spec.SampleMS = 500
	case "max_60":
		spec.Generation = genRequest{Mode: "max", DurationMS: 60000, Profile: "max", UniquePresence: true, Seed: 19}
		spec.SampleMS = 500
	case "peak_history200":
		// All observable caches/buffers are populated and every consumer is
		// active, but the two visible history rings keep their default depth.
		// This separates the throughput ceiling from the O(history) cost of a
		// completely full 50,000-entry ring.
		spec.HistorySize = 200
		spec.MaxMessages = 200
		spec.Generation = genRequest{
			Mode: "rate", Rate: 15000, DurationMS: 60000, Profile: "max",
			Seed: 43, ChatOnly: true, PoolSize: 100000,
		}
		spec.SampleMS = 500
	case "max_persist_30":
		spec.PersistQueue = true
		spec.Generation = genRequest{Mode: "max", DurationMS: 30000, Profile: "max", UniquePresence: true, Seed: 23}
		spec.SampleMS = 500
	case "max_persist_300":
		spec.PersistQueue = true
		spec.Generation = genRequest{Mode: "max", DurationMS: 300000, Profile: "max", UniquePresence: true, Seed: 23}
		spec.SampleMS = 1000
	case "max_ws32":
		spec.WSClients = 32
		spec.Generation = genRequest{Mode: "max", DurationMS: 30000, Profile: "max", UniquePresence: true, Seed: 29}
		spec.SampleMS = 500
	case "max_ws1024":
		spec.WSClients = 1024
		spec.Generation = genRequest{Mode: "max", DurationMS: 30000, Profile: "max", UniquePresence: true, Seed: 31}
		spec.SampleMS = 1000
	case "long_30d":
		spec.Generation = genRequest{
			Mode: "max", DurationMS: 300000, Profile: "max", UniquePresence: true,
			VirtualSpanMS: int64((30 * 24 * time.Hour) / time.Millisecond), Seed: 37,
		}
		spec.SampleMS = 1000
	default:
		return runSpec{}, fmt.Errorf("unknown scenario %q", name)
	}
	return spec, nil
}

func buildConfig(spec runSpec) config.Config {
	cfg := config.Default()
	cfg.App.Language = "zh-Hans"
	cfg.App.LogLevel = "error"
	cfg.App.LogOutput = "stdout"
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = spec.WebPort
	cfg.Server.AvatarConcurrency = spec.AvatarConcurrency
	cfg.Middleware.HistorySize = spec.HistorySize
	cfg.Middleware.ReorderWindowMS = spec.ReorderWindowMS
	cfg.Middleware.PersistQueue = spec.PersistQueue
	cfg.Middleware.PersistQueueFsyncMS = spec.PersistQueueFsyncMS

	cfg.Consumers.Web.Enabled = true
	cfg.Consumers.Web.MaxMessages = spec.MaxMessages
	cfg.Consumers.Web.PresentTTLSeconds = spec.PresentTTLSeconds
	cfg.Consumers.Web.PresentLimit = spec.PresentLimit
	cfg.Consumers.Web.WSClientLimit = spec.WSClientLimit
	cfg.Consumers.Web.Highlight.Enabled = true
	cfg.Consumers.Web.Highlight.History = spec.HighlightHistory
	allExternalPlatforms := []string{"bilibili", "kuaishou", "acfun", "youtube", "twitch"}
	for _, kind := range []string{"message", "paid_top", "gift", "interaction", "membership", "enter"} {
		rule := config.WebHighlightRule{
			ID: "bench-highlight-" + kind, Name: "bench highlight " + kind, Enabled: true,
			Platforms: allExternalPlatforms, Kind: kind,
		}
		if kind == "message" || kind == "paid_top" {
			rule.ContentRegex = ".*"
		}
		cfg.Consumers.Web.Highlight.Rules = append(cfg.Consumers.Web.Highlight.Rules, rule)
	}
	if spec.FilterAll {
		filters := map[string]map[string]bool{}
		for _, platform := range []string{
			"bilibili", "kuaishou", "acfun", "youtube", "twitch",
		} {
			filters[platform] = map[string]bool{}
			for _, kind := range []string{"message", "paid_top", "gift", "interaction", "membership", "enter"} {
				filters[platform][kind] = true
			}
		}
		cfg.Consumers.Web.Filters = filters
	}

	cfg.Consumers.OSC = config.OSCConfig{
		Enabled:       true,
		Host:          "127.0.0.1",
		Port:          spec.OSCPort,
		AddressPrefix: "/avatar/parameters/",
		Rules: []config.OSCRule{{
			ID: "bench-all", Name: "bench all", Enabled: true,
			Param: "BenchTrigger", ValueType: "int", Value: "1",
		}},
	}
	cfg.Consumers.DGLab = config.DGLabConfig{
		Enabled:         true,
		MaxIntensity:    100,
		CustomWaveforms: make([]string, 3),
		Rules: []config.DGLabRule{{
			ID: "bench-all", Name: "bench all", Enabled: true,
			Channel: "A", Intensity: 10, DurationMS: 1000, Waveform: config.DGLabWaveformSteady,
		}},
	}
	cfg.Consumers.Webhook = config.WebhookConfig{
		Enabled:   true,
		TimeoutMS: 5000,
		Rules: []config.WebhookRule{{
			ID: "bench-all", Name: "bench all", Enabled: true, URL: spec.WebhookURL,
		}},
	}
	// No live network source is started. The benchmark injects normalized
	// events for the same five external platforms these sources would emit.
	cfg.Sources.Bilibili.Enabled = false
	cfg.Sources.Kuaishou.Enabled = false
	cfg.Sources.AcFun.Enabled = false
	cfg.Sources.YouTube.Enabled = false
	cfg.Sources.Twitch.Enabled = false
	cfg.Sources.Demo.Enabled = false
	return cfg
}

func ensureEmptyDir(path string) error {
	if err := os.RemoveAll(path); err != nil {
		return err
	}
	return os.MkdirAll(path, 0o755)
}
