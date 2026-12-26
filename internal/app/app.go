// Package app wires all three layers together.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/consumer/dglab"
	"github.com/ohmykreee/live-rechat/internal/consumer/osc"
	"github.com/ohmykreee/live-rechat/internal/consumer/vts"
	webconsumer "github.com/ohmykreee/live-rechat/internal/consumer/web"
	"github.com/ohmykreee/live-rechat/internal/consumer/webhook"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/firewall"
	"github.com/ohmykreee/live-rechat/internal/logging"
	"github.com/ohmykreee/live-rechat/internal/pipeline"
	"github.com/ohmykreee/live-rechat/internal/source"
	"github.com/ohmykreee/live-rechat/internal/source/acfun"
	"github.com/ohmykreee/live-rechat/internal/source/bilibili"
	"github.com/ohmykreee/live-rechat/internal/source/demo"
	"github.com/ohmykreee/live-rechat/internal/source/kuaishou"
	"github.com/ohmykreee/live-rechat/internal/source/twitch"
	"github.com/ohmykreee/live-rechat/internal/source/youtube"
	"github.com/ohmykreee/live-rechat/internal/store"
	"github.com/ohmykreee/live-rechat/internal/update"
	"github.com/ohmykreee/live-rechat/internal/version"
)

type App struct {
	mu      sync.RWMutex
	cfg     config.Config
	runtime config.Runtime
	logger  *slog.Logger

	repo    *store.Store
	engine  *pipeline.Engine
	web     *webconsumer.Consumer
	osc     *osc.Consumer
	vts     *vts.Consumer
	dglab   *dglab.Consumer
	webhook *webhook.Consumer
	sources *source.Manager
	undo    *undoManager

	ctx     context.Context
	cancel  context.CancelFunc
	started bool
	startAt time.Time
	stopMu  sync.Mutex

	catalogMu      sync.Mutex
	catalogRefresh map[string]bool
	companionMu    sync.Mutex
	firewallMu     sync.Mutex
	firewallActive bool
	firewallPort   int
	vtsOpMu        sync.Mutex

	updateCheckMu sync.Mutex
	updateMu      sync.RWMutex
	updateChecker *update.Checker
	updateStatus  *update.Status
}

func New(cfg config.Config, rt config.Runtime, logger *slog.Logger) (*App, error) {
	if logger == nil {
		logger = slog.Default()
	}
	repo, err := store.Open(rt.DatabasePath)
	if err != nil {
		return nil, err
	}
	if err := pipeline.SeedBuiltins(context.Background(), repo, logger, cfg.App.Language); err != nil {
		logger.Warn("builtin mappings incomplete", "error", err)
	}
	web := webconsumer.New(cfg.Consumers.Web, logger)
	web.SetLanguage(cfg.App.Language)
	engine := pipeline.NewEngine(repo, cfg.App.Language, cfg.Middleware.HistorySize, time.Duration(cfg.Middleware.ReorderWindowMS)*time.Millisecond, logger)
	oscConsumer := osc.New(cfg.Consumers.OSC, logger)
	vtsConsumer := vts.New(cfg.Consumers.VTS, logger)
	dglabConsumer := dglab.New(cfg.Consumers.DGLab, logger)
	webhookConsumer := webhook.New(cfg.Consumers.Webhook, logger)
	engine.AddSink("web", web)
	engine.AddSink("osc", oscConsumer)
	engine.AddSink("vts", vtsConsumer)
	engine.AddSink("dglab", dglabConsumer)
	engine.AddSink("webhook", webhookConsumer)
	if cfg.Middleware.PersistQueue {
		// The disk queue lives next to the database so a portable folder keeps a
		// single data location.
		dir := filepath.Join(filepath.Dir(rt.DatabasePath), "persist")
		fsync := time.Duration(cfg.Middleware.PersistQueueFsyncMS) * time.Millisecond
		if restored, err := engine.EnableQueuePersistence(dir, fsync); err != nil {
			logger.Warn("middleware queue persistence unavailable, matching stays in memory", "path", dir, "error", err)
		} else {
			logger.Info("middleware queue persistence enabled", "path", dir, "restored", restored, "fsync_ms", cfg.Middleware.PersistQueueFsyncMS)
		}
		restoredMessages := engine.Snapshot()
		byID := make(map[string]domain.Message, len(restoredMessages))
		for _, message := range restoredMessages {
			byID[message.ID] = message
		}
		lookup := func(id string) (domain.Message, bool) {
			message, ok := byID[id]
			return message, ok
		}
		if restored, err := web.EnableQueuePersistence(dir, fsync, lookup); err != nil {
			logger.Warn("overlay queue persistence unavailable, history stays in memory", "path", dir, "error", err)
		} else {
			logger.Info("overlay queue persistence enabled", "path", dir, "restored", restored, "fsync_ms", cfg.Middleware.PersistQueueFsyncMS)
		}
		if restored, err := webhookConsumer.EnableQueuePersistence(dir, fsync); err != nil {
			logger.Warn("webhook queue persistence unavailable, pending deliveries stay in memory", "path", dir, "error", err)
		} else {
			logger.Info("webhook queue persistence enabled", "path", dir, "restored", restored, "fsync_ms", cfg.Middleware.PersistQueueFsyncMS)
		}
	}
	a := &App{
		cfg: cfg, runtime: rt, logger: logger,
		repo: repo, engine: engine, web: web, osc: oscConsumer, vts: vtsConsumer, dglab: dglabConsumer, webhook: webhookConsumer,
		startAt: time.Now(), catalogRefresh: map[string]bool{},
		updateChecker: update.NewChecker(),
	}
	a.undo = newUndoManager(repo, undoWindow, a.invalidateMappingChange)
	a.sources = source.NewManager(engine.Emit, source.CatalogHooks{
		Cached:       a.cachedGiftCatalog,
		NeedsRefresh: a.takeGiftCatalogRefresh,
		Save:         a.saveGiftCatalog,
	}, a.saveCredentials, logger, nil)
	return a, nil
}

func (a *App) Start(parent context.Context) {
	a.mu.Lock()
	if a.started {
		a.mu.Unlock()
		return
	}
	a.ctx, a.cancel = context.WithCancel(parent)
	a.started = true
	cfg := a.cfg
	a.mu.Unlock()
	a.engine.Start(a.ctx)
	a.prepareGiftCatalogRefresh(catalogPlatforms(cfg))
	a.sources.Apply(a.sourceSpecs(cfg))
	a.logger.Info("layers started", "web_consumer", cfg.Consumers.Web.Enabled, "osc_consumer", cfg.Consumers.OSC.Enabled, "vts_consumer", cfg.Consumers.VTS.Enabled, "dglab_consumer", cfg.Consumers.DGLab.Enabled, "webhook_consumer", cfg.Consumers.Webhook.Enabled)
}

// Stop releases every resource, including one created by New that never
// started. Calling it more than once is safe.
func (a *App) Stop() {
	a.stopMu.Lock()
	defer a.stopMu.Unlock()
	a.mu.Lock()
	started := a.started
	cancel := a.cancel
	a.started = false
	a.mu.Unlock()
	if started && cancel != nil {
		cancel()
	}
	if started {
		a.sources.StopAll()
	}
	a.engine.Stop()
	a.web.Stop()
	a.osc.Stop()
	a.vts.Stop()
	a.dglab.Stop()
	a.webhook.Stop()
	a.undo.stop()
	if err := a.repo.Close(); err != nil {
		a.logger.Warn("database close failed", "error", err)
	}
}

// giftCatalogMaxAge controls the automatic catalog refresh when a catalog
// platform is enabled, including at process startup.
const giftCatalogMaxAge = 24 * time.Hour

func catalogPlatforms(cfg config.Config) []string {
	out := []string{}
	if cfg.Sources.Bilibili.Enabled {
		out = append(out, domain.PlatformBilibili)
	}
	if cfg.Sources.Kuaishou.Enabled && (cfg.Sources.Kuaishou.Method == "web" || cfg.Sources.Kuaishou.Method == "companion") {
		out = append(out, domain.PlatformKuaishou)
	}
	if cfg.Sources.AcFun.Enabled {
		out = append(out, domain.PlatformAcFun)
	}
	return out
}

// newlyEnabledCatalogPlatforms lists the catalog platforms that become
// available with after. Enabling a platform, or switching Kuaishou from relay
// to a catalog-capable method, runs the same catalog check as process startup.
func newlyEnabledCatalogPlatforms(before, after config.Config) []string {
	active := make(map[string]bool, 2)
	for _, platform := range catalogPlatforms(before) {
		active[platform] = true
	}
	added := make([]string, 0, 2)
	for _, platform := range catalogPlatforms(after) {
		if !active[platform] {
			added = append(added, platform)
		}
	}
	return added
}

// prepareGiftCatalogRefresh arms one fetch for each platform whose persisted
// catalog is missing, too old, or has no gift mappings. Sources consume the
// flag when they connect.
func (a *App) prepareGiftCatalogRefresh(platforms []string) {
	for _, platform := range platforms {
		needs, err := a.repo.GiftCatalogNeedsRefresh(a.ctx, platform, giftCatalogMaxAge)
		if err != nil {
			a.logger.Warn("gift catalog age check failed, fetching", "platform", platform, "error", err)
			needs = true
		}
		a.catalogMu.Lock()
		a.catalogRefresh[platform] = needs
		a.catalogMu.Unlock()
	}
}

func (a *App) takeGiftCatalogRefresh(platform string) bool {
	a.catalogMu.Lock()
	defer a.catalogMu.Unlock()
	needs := a.catalogRefresh[platform]
	delete(a.catalogRefresh, platform)
	return needs
}

func (a *App) cachedGiftCatalog(platform string) []domain.GiftItem {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	items, _, err := a.repo.GiftCatalog(ctx, platform)
	if err != nil {
		a.logger.Warn("gift catalog cache read failed", "platform", platform, "error", err)
		return nil
	}
	return items
}

func (a *App) saveGiftCatalog(platform string, items []domain.GiftItem) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := a.repo.SaveGiftCatalog(ctx, platform, items); err != nil {
		return err
	}
	if err := a.engine.SeedGiftCatalog(ctx, platform, items); err != nil {
		_ = a.repo.InvalidateGiftCatalog(ctx, platform)
		return err
	}
	return nil
}

const giftCatalogRefreshTimeout = 30 * time.Second

// GiftCatalogRefreshFailure describes one enabled platform whose catalog could
// not be refreshed. The other platforms can still have updated successfully.
type GiftCatalogRefreshFailure struct {
	Platform string `json:"platform"`
	Message  string `json:"message"`
}

// GiftCatalogRefreshResult lists the platforms whose catalogs were refreshed
// and the ones that failed.
type GiftCatalogRefreshResult struct {
	Platforms []string                    `json:"platforms"`
	Failures  []GiftCatalogRefreshFailure `json:"failures"`
}

// RefreshGiftCatalog forces a manual catalog fetch for every enabled platform
// that provides one. Each source fetches beside its live connection, so an
// active platform connection is kept.
func (a *App) RefreshGiftCatalog(ctx context.Context) (GiftCatalogRefreshResult, error) {
	platforms := catalogPlatforms(a.Config())
	if len(platforms) == 0 {
		return GiftCatalogRefreshResult{}, errors.New("enable and save a platform that provides a gift catalog first")
	}

	outcomes := make([]error, len(platforms))
	var wg sync.WaitGroup
	for index, platform := range platforms {
		wg.Add(1)
		go func(index int, platform string) {
			defer wg.Done()
			fetchCtx, cancel := context.WithTimeout(ctx, giftCatalogRefreshTimeout)
			defer cancel()
			outcomes[index] = a.sources.RefreshGiftCatalog(fetchCtx, platform)
		}(index, platform)
	}
	wg.Wait()

	result := GiftCatalogRefreshResult{
		Platforms: []string{},
		Failures:  []GiftCatalogRefreshFailure{},
	}
	for index, platform := range platforms {
		if err := outcomes[index]; err != nil {
			a.logger.Warn("gift catalog refresh failed", "platform", platform, "error", err)
			result.Failures = append(result.Failures, GiftCatalogRefreshFailure{
				Platform: platform,
				Message:  err.Error(),
			})
			continue
		}
		result.Platforms = append(result.Platforms, platform)
	}
	return result, nil
}

// OpenKuaishouCompanion starts the installed live companion, or reports that
// it is already running. The companion source reads its log or injection frames.
func (a *App) OpenKuaishouCompanion() (string, bool, error) {
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()
	a.companionMu.Lock()
	defer a.companionMu.Unlock()
	executable, started, err := kuaishou.OpenCompanion(cfg.Sources.Kuaishou.Executable, cfg.Sources.Kuaishou.Inject)
	if err != nil {
		return executable, started, err
	}
	if cfg.Sources.Kuaishou.Enabled && cfg.Sources.Kuaishou.Method == "companion" {
		a.RestartSource("kuaishou")
	}
	return executable, started, nil
}

// OpenFirewallPort opens port for inbound TCP traffic through a temporary,
// session-scoped firewall rule. The rule disappears when this process exits or
// the operating system restarts. A second request for the same port is a no-op.
func (a *App) OpenFirewallPort(ctx context.Context, port int) (firewall.Result, error) {
	a.firewallMu.Lock()
	defer a.firewallMu.Unlock()
	if a.firewallActive {
		if a.firewallPort == port {
			return firewall.Result{Port: port}, nil
		}
		return firewall.Result{}, fmt.Errorf("a temporary firewall rule is already active for port %d; restart the program before opening another port", a.firewallPort)
	}
	result, err := firewall.Fix(ctx, port)
	if err != nil {
		return firewall.Result{}, err
	}
	a.firewallActive = true
	a.firewallPort = port
	a.logger.Info("temporary firewall rule active", "port", port)
	return result, nil
}

// UpdateConfig validates, persists, then applies live-settable options. It
// returns the settings that require a restart.
func (a *App) UpdateConfig(next config.Config) ([]string, error) {
	_, restart, err := a.UpdateConfigWithSnapshot(next)
	return restart, err
}

// UpdateConfigWithSnapshot validates, persists, then applies live-settable
// options. Storage paths keep the values loaded from the file; resolved paths
// and CLI/env overrides stay in Runtime so saving never pins them into
// config.toml. It also returns the configuration this call applied, so a later
// save cannot change the snapshot a caller reports.
func (a *App) UpdateConfigWithSnapshot(next config.Config) (config.Config, []string, error) {
	a.vtsOpMu.Lock()
	defer a.vtsOpMu.Unlock()
	return a.updateConfigWithSnapshotLocked(next)
}

// PatchConfig merges a JSON Merge Patch with the latest configuration under the
// config locks, so omitted fields keep changes saved by other requests.
func (a *App) PatchConfig(patch []byte) (config.Config, []string, error) {
	a.vtsOpMu.Lock()
	defer a.vtsOpMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	next, err := config.PatchConfig(a.cfg, patch)
	if err != nil {
		return config.Config{}, nil, err
	}
	return a.updateConfigWithSnapshotUnlocked(next)
}

// ConnectVTS verifies a new VTube Studio instance when no token is saved.
// With an existing verification it simply reconnects to that same target.
func (a *App) ConnectVTS(ctx context.Context) (config.Config, error) {
	a.vtsOpMu.Lock()
	defer a.vtsOpMu.Unlock()
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()
	if !cfg.Consumers.VTS.Enabled {
		return config.Config{}, errors.New("VTube Studio interaction is not enabled, enable and save it first")
	}
	if cfg.Consumers.VTS.AuthenticationToken != "" {
		if err := a.vts.Reconnect(); err != nil {
			return config.Config{}, err
		}
		return cfg, nil
	}
	token, err := a.vts.Verify(ctx)
	if err != nil {
		return config.Config{}, err
	}
	// The approval prompt can stay open long enough for an input source to
	// rotate its credentials. Save the new token onto the current config rather
	// than the snapshot taken before verification.
	a.mu.Lock()
	current := a.cfg
	current.Consumers.VTS.AuthenticationToken = token
	updated, _, err := a.updateConfigWithSnapshotUnlocked(current)
	a.mu.Unlock()
	if err != nil {
		return config.Config{}, err
	}
	a.logger.Info("vts verification saved", "target", current.Consumers.VTS.Host+":"+fmt.Sprint(current.Consumers.VTS.Port))
	return updated, nil
}

// ForgetVTSVerification removes the token, closes the active connection, and
// leaves the address editable for verifying another instance.
func (a *App) ForgetVTSVerification() (config.Config, error) {
	a.vtsOpMu.Lock()
	defer a.vtsOpMu.Unlock()
	a.mu.Lock()
	cfg := a.cfg
	if cfg.Consumers.VTS.AuthenticationToken == "" {
		a.mu.Unlock()
		return cfg, nil
	}
	cfg.Consumers.VTS.AuthenticationToken = ""
	updated, _, err := a.updateConfigWithSnapshotUnlocked(cfg)
	a.mu.Unlock()
	if err != nil {
		return config.Config{}, err
	}
	a.logger.Info("vts verification forgotten", "target", cfg.Consumers.VTS.Host+":"+fmt.Sprint(cfg.Consumers.VTS.Port))
	return updated, nil
}

// updateConfigWithSnapshotLocked applies and persists a configuration while
// the VTS operation lock is held. That lock keeps a first-time verification
// from racing a target change or a second verification prompt.
func (a *App) updateConfigWithSnapshotLocked(next config.Config) (config.Config, []string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.updateConfigWithSnapshotUnlocked(next)
}

// updateConfigWithSnapshotUnlocked applies and persists a configuration while
// the caller holds a.mu and the VTS operation lock.
func (a *App) updateConfigWithSnapshotUnlocked(next config.Config) (config.Config, []string, error) {
	// Certificate file overrides come from startup options rather than the
	// config API. Keep their running values so a full-config save cannot clear
	// them.
	next.Server.TLSCertFile = a.cfg.Server.TLSCertFile
	next.Server.TLSKeyFile = a.cfg.Server.TLSKeyFile
	// Configuration responses only expose credential presence. Preserve the
	// stored values when a client sends the masked fields back unchanged.
	next.PreserveMaskedSecrets(a.cfg)
	next.ResolveLanguage()
	if err := next.Validate(); err != nil {
		return config.Config{}, nil, err
	}
	currentVTS := a.cfg.Consumers.VTS
	nextVTS := next.Consumers.VTS
	if currentVTS.AuthenticationToken != "" && nextVTS.AuthenticationToken != "" &&
		(strings.TrimSpace(currentVTS.Host) != strings.TrimSpace(nextVTS.Host) || currentVTS.Port != nextVTS.Port) {
		return config.Config{}, nil, errors.New("forget the current VTube Studio verification before connecting another instance")
	}
	if err := config.Save(a.runtime.ConfigPath, next); err != nil {
		return config.Config{}, nil, fmt.Errorf("cannot save config file: %w", err)
	}
	restart := []string{}
	if next.Server.Host != a.cfg.Server.Host {
		restart = append(restart, "server.host")
	}
	if next.Server.Port != a.cfg.Server.Port {
		restart = append(restart, "server.port")
	}
	if next.Server.HTTPS != a.cfg.Server.HTTPS ||
		next.Server.TLSCertPEM != a.cfg.Server.TLSCertPEM || next.Server.TLSKeyPEM != a.cfg.Server.TLSKeyPEM ||
		next.Server.TLSCertFile != a.cfg.Server.TLSCertFile || next.Server.TLSKeyFile != a.cfg.Server.TLSKeyFile {
		restart = append(restart, "server.https")
	}
	if next.Server.TrustedProxies != a.cfg.Server.TrustedProxies {
		restart = append(restart, "server.trusted_proxies")
	}
	if next.Server.AvatarConcurrency != a.cfg.Server.AvatarConcurrency {
		restart = append(restart, "server.avatar_concurrency")
	}
	if next.Storage.DataDir != a.cfg.Storage.DataDir {
		restart = append(restart, "storage.data_dir")
	}
	if next.Storage.DatabasePath != a.cfg.Storage.DatabasePath {
		restart = append(restart, "storage.database_path")
	}
	if next.App.LogOutput != a.cfg.App.LogOutput || next.App.LogDir != a.cfg.App.LogDir || next.App.LogMaxMB != a.cfg.App.LogMaxMB {
		restart = append(restart, "app.log")
	}
	if next.Middleware.PersistQueue != a.cfg.Middleware.PersistQueue ||
		next.Middleware.PersistQueueFsyncMS != a.cfg.Middleware.PersistQueueFsyncMS {
		restart = append(restart, "middleware.persist_queue")
	}
	if next.Consumers.Web.WSClientLimit != a.cfg.Consumers.Web.WSClientLimit {
		restart = append(restart, "consumers.web.ws_client_limit")
	}
	previous := a.cfg
	a.cfg = next
	logging.Configure(next.App.LogLevel)
	a.engine.SetConfig(time.Duration(next.Middleware.ReorderWindowMS)*time.Millisecond, next.Middleware.HistorySize, next.App.Language)
	a.web.SetLanguage(next.App.Language)
	a.web.Apply(next.Consumers.Web)
	if err := a.osc.Apply(next.Consumers.OSC); err != nil {
		a.logger.Warn("osc config apply failed", "error", err)
	}
	if err := a.vts.Apply(next.Consumers.VTS); err != nil {
		a.logger.Warn("vts config apply failed", "error", err)
	}
	if err := a.dglab.Apply(next.Consumers.DGLab); err != nil {
		a.logger.Warn("dglab config apply failed", "error", err)
	}
	if err := a.webhook.Apply(next.Consumers.Webhook); err != nil {
		a.logger.Warn("webhook config apply failed", "error", err)
	}
	a.prepareGiftCatalogRefresh(newlyEnabledCatalogPlatforms(previous, next))
	a.sources.Apply(a.sourceSpecs(next))
	a.logger.Info("config applied", "restart_required", restart)
	return next, restart, nil
}

func (a *App) sourceSpecs(cfg config.Config) []source.Spec {
	specs := []source.Spec{}
	if cfg.Sources.Bilibili.Enabled {
		biliCfg := bilibili.Config{
			Method:       cfg.Sources.Bilibili.Method,
			RoomID:       cfg.Sources.Bilibili.RoomID,
			Cookie:       cfg.Sources.Bilibili.Cookie,
			IdentityCode: cfg.Sources.Bilibili.IdentityCode,
			AppID:        cfg.Sources.Bilibili.AppID,
			SignURL:      cfg.Sources.Bilibili.SignURL,
			UserAgent:    cfg.Sources.Bilibili.UserAgent,
		}
		specs = append(specs, source.Spec{
			ID:          "bilibili",
			Fingerprint: fingerprint(biliCfg, cfg.Sources.Bilibili.Enabled),
			Build: func() (source.Source, error) {
				return bilibili.New(biliCfg, a.logger), nil
			},
		})
	}
	if cfg.Sources.Kuaishou.Enabled {
		ksCfg := kuaishou.Config{
			Method:     cfg.Sources.Kuaishou.Method,
			Executable: cfg.Sources.Kuaishou.Executable,
			Inject:     cfg.Sources.Kuaishou.Inject,
			Room:       cfg.Sources.Kuaishou.Room,
			Cookie:     cfg.Sources.Kuaishou.Cookie,
			RelayURL:   cfg.Sources.Kuaishou.RelayURL,
			RelayToken: cfg.Sources.Kuaishou.RelayToken,
		}
		specs = append(specs, source.Spec{
			ID:          "kuaishou",
			Fingerprint: fingerprint(ksCfg, cfg.Sources.Kuaishou.Enabled),
			Build: func() (source.Source, error) {
				return kuaishou.New(ksCfg, a.logger), nil
			},
		})
	}
	if cfg.Sources.AcFun.Enabled {
		acCfg := acfun.Config{
			Method: cfg.Sources.AcFun.Method,
			Room:   cfg.Sources.AcFun.Room,
			Cookie: cfg.Sources.AcFun.Cookie,
		}
		specs = append(specs, source.Spec{
			ID:          "acfun",
			Fingerprint: fingerprint(acCfg, cfg.Sources.AcFun.Enabled),
			Build: func() (source.Source, error) {
				return acfun.New(acCfg, a.logger), nil
			},
		})
	}
	if cfg.Sources.YouTube.Enabled {
		youtubeCfg := youtube.Config{
			Method:         cfg.Sources.YouTube.Method,
			Target:         cfg.Sources.YouTube.Target,
			APIKey:         cfg.Sources.YouTube.APIKey,
			PollIntervalMS: cfg.Sources.YouTube.PollIntervalMS,
		}
		specs = append(specs, source.Spec{
			ID:          "youtube",
			Fingerprint: fingerprint(youtubeCfg, cfg.Sources.YouTube.Enabled),
			Build: func() (source.Source, error) {
				return youtube.New(youtubeCfg, a.logger), nil
			},
		})
	}
	if cfg.Sources.Twitch.Enabled {
		twitchCfg := twitch.Config{
			Method:       cfg.Sources.Twitch.Method,
			Channel:      cfg.Sources.Twitch.Channel,
			ClientID:     cfg.Sources.Twitch.ClientID,
			ClientSecret: cfg.Sources.Twitch.ClientSecret,
			AccessToken:  cfg.Sources.Twitch.AccessToken,
			RefreshToken: cfg.Sources.Twitch.RefreshToken,
		}
		specs = append(specs, source.Spec{
			ID:          "twitch",
			Fingerprint: fingerprint(twitchCfg, cfg.Sources.Twitch.Enabled),
			Build: func() (source.Source, error) {
				return twitch.New(twitchCfg, a.logger), nil
			},
		})
	}
	if cfg.Sources.Demo.Enabled {
		interval := time.Duration(cfg.Sources.Demo.IntervalSeconds) * time.Second
		specs = append(specs, source.Spec{
			ID:          "demo",
			Fingerprint: fmt.Sprintf("demo:%s", interval),
			Build: func() (source.Source, error) {
				return demo.New(interval, a.logger), nil
			},
		})
	}
	return specs
}

// saveCredentials persists OAuth values rotated by a source. It only updates
// the matching platform fields and does not restart the source.
func (a *App) saveCredentials(platform string, values map[string]string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	changed := false
	switch platform {
	case domain.PlatformTwitch:
		if value, ok := values["access_token"]; ok && value != "" && value != a.cfg.Sources.Twitch.AccessToken {
			a.cfg.Sources.Twitch.AccessToken = value
			changed = true
		}
		if value, ok := values["refresh_token"]; ok && value != "" && value != a.cfg.Sources.Twitch.RefreshToken {
			a.cfg.Sources.Twitch.RefreshToken = value
			changed = true
		}
	}
	if !changed {
		return
	}
	if err := config.Save(a.runtime.ConfigPath, a.cfg); err != nil {
		a.logger.Warn("credential save failed", "platform", platform, "error", err)
		return
	}
	a.logger.Info("rotated credentials saved", "platform", platform)
}

func fingerprint(value any, extra ...any) string {
	raw, _ := json.Marshal(struct {
		V any   `json:"v"`
		E []any `json:"e,omitempty"`
	}{V: value, E: extra})
	return string(raw)
}

// Config returns the effective configuration.
func (a *App) Config() config.Config {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg
}

func (a *App) RuntimeInfo() config.Runtime {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.runtime
}

// UpdateStatus returns the result of the last release check, or nil when no
// check has finished yet.
func (a *App) UpdateStatus() *update.Status {
	a.updateMu.RLock()
	defer a.updateMu.RUnlock()
	if a.updateStatus == nil {
		return nil
	}
	status := *a.updateStatus
	return &status
}

// RefreshUpdate reads the newest GitHub release and compares it with this
// build. A newer release and a failed request both log a warning; the returned
// status is also what the console shows.
func (a *App) RefreshUpdate(ctx context.Context) update.Status {
	a.updateCheckMu.Lock()
	defer a.updateCheckMu.Unlock()
	a.updateMu.RLock()
	checker := a.updateChecker
	a.updateMu.RUnlock()
	if checker == nil {
		checker = update.NewChecker()
	}
	status := checker.Check(ctx, version.Version)
	if ctx.Err() != nil {
		// A check cancelled by shutdown or a closed request keeps the last known
		// result instead of recording a failure.
		return status
	}
	a.updateMu.Lock()
	a.updateStatus = &status
	a.updateMu.Unlock()
	switch status.State {
	case update.StateAvailable:
		a.logger.Warn("newer version available", "current", status.Current, "latest", status.Latest, "release", status.ReleaseURL)
	case update.StateFailed:
		a.logger.Warn("update check failed", "error", status.Error)
	}
	return status
}

// SetUpdateChecker replaces the release client used by RefreshUpdate.
func (a *App) SetUpdateChecker(checker *update.Checker) {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	a.updateChecker = checker
}

// SourceStatuses merges live manager state with configured disabled states.
func (a *App) SourceStatuses() []source.Status {
	cfg := a.Config()
	managerStatuses := a.sources.Statuses()
	byID := make(map[string]source.Status, len(managerStatuses))
	for _, status := range managerStatuses {
		byID[status.ID] = status
	}
	now := time.Now()
	build := func(id, platform, method string, enabled bool) source.Status {
		if !enabled {
			return source.Status{ID: id, Platform: platform, Method: method, State: "disabled", Detail: "disabled", Since: now}
		}
		if status, ok := byID[id]; ok {
			return status
		}
		return source.Status{ID: id, Platform: platform, Method: method, State: "connecting", Detail: "starting", Since: now}
	}
	out := []source.Status{
		build("bilibili", domain.PlatformBilibili, cfg.Sources.Bilibili.Method, cfg.Sources.Bilibili.Enabled),
		build("kuaishou", domain.PlatformKuaishou, cfg.Sources.Kuaishou.Method, cfg.Sources.Kuaishou.Enabled),
		build("acfun", domain.PlatformAcFun, cfg.Sources.AcFun.Method, cfg.Sources.AcFun.Enabled),
		build("youtube", domain.PlatformYouTube, cfg.Sources.YouTube.Method, cfg.Sources.YouTube.Enabled),
		build("twitch", domain.PlatformTwitch, cfg.Sources.Twitch.Method, cfg.Sources.Twitch.Enabled),
		build("demo", domain.PlatformDemo, "demo", cfg.Sources.Demo.Enabled),
	}
	order := map[string]int{
		domain.PlatformBilibili: 0,
		domain.PlatformKuaishou: 1,
		domain.PlatformAcFun:    2,
		domain.PlatformYouTube:  3,
		domain.PlatformTwitch:   4,
		domain.PlatformDemo:     5,
	}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].Platform] < order[out[j].Platform] })
	return out
}

// RestartSource stops one configured source and starts it again from the
// current configuration. The config lock is held for the whole restart so a
// concurrent save cannot be overwritten by stale source specs.
func (a *App) RestartSource(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sources.Restart(id)
	a.sources.Apply(a.sourceSpecs(a.cfg))
}

func (a *App) EngineSnapshot(limit int) []domain.Message {
	messages := a.engine.Snapshot()
	if limit > 0 && len(messages) > limit {
		messages = messages[len(messages)-limit:]
	}
	return messages
}

func (a *App) InjectMessage(message domain.Message) {
	event := domain.Event{
		Platform: message.Platform, Source: message.Source, Kind: message.Kind,
		SourceID: message.RawSourceID, Descriptor: message.Content, Content: message.Content,
		User: message.User, Amount: message.Amount, Currency: message.Currency,
		Count: message.Count, OccurredAt: time.Now(), Metadata: message.Metadata,
	}
	a.engine.Emit(event)
}

func (a *App) invalidateMappingChange(change store.Change) {
	seen := map[string]struct{}{}
	ids := make([]string, 0, len(change.Before)+len(change.Created))
	add := func(mappings []domain.Mapping) {
		for _, mapping := range mappings {
			if mapping.ID == "" {
				continue
			}
			if _, ok := seen[mapping.ID]; ok {
				continue
			}
			seen[mapping.ID] = struct{}{}
			ids = append(ids, mapping.ID)
		}
	}
	add(change.Before)
	add(change.After)
	add(change.Created)
	if len(ids) > 0 {
		a.engine.InvalidateMappingIDs(ids...)
	}
}

// UpdateMapping saves one style and publishes it as the only undoable change.
func (a *App) UpdateMapping(ctx context.Context, id, name, color, template string) (domain.Mapping, *UndoToken, error) {
	return a.undo.updateMapping(ctx, id, name, color, template)
}

// UpdateMappings saves a batch of styles and publishes it as the only undoable
// change.
func (a *App) UpdateMappings(ctx context.Context, ids []string, name, color *string) (int, *UndoToken, error) {
	return a.undo.updateMappings(ctx, ids, name, color)
}

// DeleteMapping removes one style and publishes it as the only undoable change.
func (a *App) DeleteMapping(ctx context.Context, id string) (*UndoToken, error) {
	return a.undo.deleteMapping(ctx, id)
}

// DeleteMappings removes a batch of styles and publishes it as the only
// undoable change.
func (a *App) DeleteMappings(ctx context.Context, ids []string) (int, *UndoToken, error) {
	return a.undo.deleteMappings(ctx, ids)
}

// ImportMappings imports styles and publishes the whole import as the only
// undoable change.
func (a *App) ImportMappings(ctx context.Context, mappings []domain.Mapping) (int, int, *UndoToken, error) {
	return a.undo.importMappings(ctx, mappings)
}

// UndoLast reverts the newest mapping write if token still matches and the
// five-second window has not passed.
func (a *App) UndoLast(ctx context.Context, token string) (UndoResult, error) {
	return a.undo.undo(ctx, token)
}

// ClearQueue drops every matched message from the memory queue and the disk
// queue, and tells consumers to clear their own queues and mirrored state.
func (a *App) ClearQueue() int { return a.engine.ClearQueue() }

func (a *App) Repo() *store.Store                 { return a.repo }
func (a *App) EngineStats() pipeline.Stats        { return a.engine.Stats() }
func (a *App) WebConsumer() *webconsumer.Consumer { return a.web }
func (a *App) OSC() *osc.Consumer                 { return a.osc }
func (a *App) VTS() *vts.Consumer                 { return a.vts }
func (a *App) DGLab() *dglab.Consumer             { return a.dglab }
func (a *App) Webhook() *webhook.Consumer         { return a.webhook }
func (a *App) Uptime() time.Duration              { return time.Since(a.startAt) }

func (a *App) StartedAt() time.Time { return a.startAt }

// EmitEvent injects a synthetic input event (used by the preview button).
func (a *App) EmitEvent(event domain.Event) { a.engine.Emit(event) }
