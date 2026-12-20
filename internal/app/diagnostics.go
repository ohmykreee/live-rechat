package app

import (
	"context"
	"os"
	"runtime"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/consumer/dglab"
	"github.com/ohmykreee/live-rechat/internal/consumer/osc"
	"github.com/ohmykreee/live-rechat/internal/consumer/vts"
	webconsumer "github.com/ohmykreee/live-rechat/internal/consumer/web"
	"github.com/ohmykreee/live-rechat/internal/consumer/webhook"
	"github.com/ohmykreee/live-rechat/internal/pipeline"
	"github.com/ohmykreee/live-rechat/internal/source"
	"github.com/ohmykreee/live-rechat/internal/version"
)

type Diagnostics struct {
	Version         string             `json:"version"`
	VersionDisplay  string             `json:"version_display"`
	Channel         string             `json:"channel"`
	Commit          string             `json:"commit"`
	BuildTime       string             `json:"build_time"`
	GoVersion       string             `json:"go_version"`
	OS              string             `json:"os"`
	Arch            string             `json:"arch"`
	UptimeSeconds   int64              `json:"uptime_seconds"`
	StartedAt       time.Time          `json:"started_at"`
	ConfigPath      string             `json:"config_path"`
	DataDir         string             `json:"data_dir"`
	DatabasePath    string             `json:"database_path"`
	Executable      string             `json:"executable"`
	Overrides       []string           `json:"overrides"`
	Host            string             `json:"host"`
	Port            int                `json:"port"`
	LogLevel        string             `json:"loglevel"`
	Config          config.Config      `json:"config"`
	Sources         []source.Status    `json:"sources"`
	Engine          pipeline.Stats     `json:"engine"`
	WebConsumer     webconsumer.Status `json:"web_consumer"`
	OSCConsumer     osc.Status         `json:"osc_consumer"`
	VTSConsumer     vts.Status         `json:"vts_consumer"`
	DGLabConsumer   dglab.Status       `json:"dglab_consumer"`
	WebhookConsumer webhook.Status     `json:"webhook_consumer"`
	MappingCounts   map[string]int     `json:"mapping_counts"`
	MappingTotal    int                `json:"mapping_total"`
	DatabaseBytes   int64              `json:"database_bytes"`
	Goroutines      int                `json:"goroutines"`
	MemoryAlloc     uint64             `json:"memory_alloc"`
	SourceCount     int                `json:"source_count"`
}

func (a *App) Diagnostics() Diagnostics {
	cfg := a.Config()
	rt := a.RuntimeInfo()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	counts, total, _ := a.repo.Stats(context.Background())
	size := int64(0)
	if info, err := os.Stat(rt.DatabasePath); err == nil {
		size = info.Size()
	}
	sources := a.SourceStatuses()
	active := 0
	for _, status := range sources {
		if status.State == "online" {
			active++
		}
	}
	return Diagnostics{
		Version: version.Version, VersionDisplay: version.Display(), Channel: version.Channel,
		Commit: version.Commit, BuildTime: version.BuildTime,
		GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		UptimeSeconds: int64(a.Uptime().Seconds()), StartedAt: a.StartedAt(),
		ConfigPath: rt.ConfigPath, DataDir: rt.DataDir, DatabasePath: rt.DatabasePath,
		Executable: rt.ExecutablePath, Overrides: rt.Overrides,
		Host: cfg.Server.Host, Port: cfg.Server.Port, LogLevel: cfg.App.LogLevel,
		Config:  cfg.Redacted(),
		Sources: sources, Engine: a.engine.Stats(), WebConsumer: a.web.Status(), OSCConsumer: a.osc.Snapshot(),
		VTSConsumer: a.vts.Snapshot(), DGLabConsumer: a.dglab.Snapshot(), WebhookConsumer: a.webhook.Snapshot(),
		MappingCounts: counts, MappingTotal: total, DatabaseBytes: size,
		Goroutines: runtime.NumGoroutine(), MemoryAlloc: mem.Alloc, SourceCount: active,
	}
}
