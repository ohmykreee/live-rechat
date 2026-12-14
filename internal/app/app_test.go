package app

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/i18n"
	"github.com/ohmykreee/live-rechat/internal/queuefile"
	"github.com/ohmykreee/live-rechat/internal/store"
	"github.com/ohmykreee/live-rechat/internal/update"
	"github.com/ohmykreee/live-rechat/internal/version"
)

func catalogTestConfig(bilibiliEnabled, kuaishouEnabled bool, kuaishouMethod string) config.Config {
	cfg := config.Default()
	cfg.Sources.Bilibili.Enabled = bilibiliEnabled
	cfg.Sources.Kuaishou.Enabled = kuaishouEnabled
	cfg.Sources.Kuaishou.Method = kuaishouMethod
	return cfg
}

func TestNewlyEnabledCatalogPlatforms(t *testing.T) {
	tests := []struct {
		name   string
		before config.Config
		after  config.Config
		want   []string
	}{
		{
			name:   "enable bilibili",
			before: catalogTestConfig(false, false, "relay"),
			after:  catalogTestConfig(true, false, "relay"),
			want:   []string{domain.PlatformBilibili},
		},
		{
			name:   "enable kuaishou direct",
			before: catalogTestConfig(false, false, "web"),
			after:  catalogTestConfig(false, true, "web"),
			want:   []string{domain.PlatformKuaishou},
		},
		{
			name:   "switch kuaishou relay to companion",
			before: catalogTestConfig(false, true, "relay"),
			after:  catalogTestConfig(false, true, "companion"),
			want:   []string{domain.PlatformKuaishou},
		},
		{
			name:   "keep kuaishou enabled",
			before: catalogTestConfig(false, true, "web"),
			after:  catalogTestConfig(false, true, "companion"),
			want:   nil,
		},
		{
			name:   "keep bilibili enabled",
			before: catalogTestConfig(true, false, "relay"),
			after:  catalogTestConfig(true, false, "relay"),
			want:   nil,
		},
		{
			name:   "disable bilibili",
			before: catalogTestConfig(true, false, "relay"),
			after:  catalogTestConfig(false, false, "relay"),
			want:   nil,
		},
		{
			name:   "relay has no catalog",
			before: catalogTestConfig(false, false, "relay"),
			after:  catalogTestConfig(false, true, "relay"),
			want:   nil,
		},
		{
			name:   "enable both in platform order",
			before: catalogTestConfig(false, false, "relay"),
			after:  catalogTestConfig(true, true, "web"),
			want:   []string{domain.PlatformBilibili, domain.PlatformKuaishou},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := newlyEnabledCatalogPlatforms(test.before, test.after)
			if !slices.Equal(got, test.want) {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}

func newCatalogTestApp(t *testing.T) (*App, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	repo, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	return &App{
		repo:           repo,
		logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		ctx:            context.Background(),
		catalogRefresh: map[string]bool{},
	}, path
}

func TestPrepareGiftCatalogRefresh(t *testing.T) {
	app, path := newCatalogTestApp(t)
	ctx := context.Background()

	app.prepareGiftCatalogRefresh([]string{domain.PlatformBilibili})
	if !app.takeGiftCatalogRefresh(domain.PlatformBilibili) {
		t.Fatal("a missing catalog should request a fetch")
	}
	if app.takeGiftCatalogRefresh(domain.PlatformBilibili) {
		t.Fatal("a catalog fetch request should be consumed once")
	}

	items := []domain.GiftItem{{
		Platform: domain.PlatformBilibili, SourceID: "1", Name: "Rocket", Price: 100, Currency: "CNY",
	}}
	if err := app.repo.SaveGiftCatalog(ctx, domain.PlatformBilibili, items); err != nil {
		t.Fatal(err)
	}
	if _, _, err := app.repo.EnsureMapping(ctx, store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "1", Descriptor: "Rocket",
	}, nil); err != nil {
		t.Fatal(err)
	}
	app.prepareGiftCatalogRefresh([]string{domain.PlatformBilibili})
	if app.takeGiftCatalogRefresh(domain.PlatformBilibili) {
		t.Fatal("a fresh catalog with gift mappings should not request a fetch")
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stale := time.Now().UTC().Add(-giftCatalogMaxAge - time.Hour).Format(time.RFC3339Nano)
	if _, err := db.Exec(`UPDATE gift_catalog_sync SET fetched_at = ? WHERE platform = ?`, stale, domain.PlatformBilibili); err != nil {
		t.Fatal(err)
	}
	app.prepareGiftCatalogRefresh([]string{domain.PlatformBilibili})
	if !app.takeGiftCatalogRefresh(domain.PlatformBilibili) {
		t.Fatal("a stale catalog should request a fetch")
	}
}

func TestRefreshUpdateStoresStatus(t *testing.T) {
	application, _ := newCatalogTestApp(t)
	if application.UpdateStatus() != nil {
		t.Fatal("the update status should be empty before the first check")
	}

	tag, latest := newerRelease(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fmt.Sprintf(`{"tag_name":%q}`, tag)))
	}))
	defer server.Close()
	application.SetUpdateChecker(&update.Checker{Client: server.Client(), APIURL: server.URL})

	status := application.RefreshUpdate(context.Background())
	if status.State != update.StateAvailable || status.Latest != latest {
		t.Fatalf("unexpected refresh result: %+v", status)
	}
	stored := application.UpdateStatus()
	if stored == nil || stored.State != update.StateAvailable || stored.Latest != latest {
		t.Fatalf("the refresh result was not stored: %+v", stored)
	}
}

// newerRelease returns a tag far above the running build so the wiring tests do
// not need a new fixture after every version bump.
func newerRelease(t *testing.T) (tag, latest string) {
	t.Helper()
	raw := strings.TrimPrefix(version.Version, "v")
	majorText, rest, _ := strings.Cut(raw, ".")
	major, err := strconv.Atoi(majorText)
	if err != nil {
		t.Fatalf("cannot parse the build version %q: %v", version.Version, err)
	}
	if rest == "" {
		rest = "0.0"
	}
	latest = fmt.Sprintf("%d.%s", major+100, rest)
	return "v" + latest, latest
}

// A fresh database is seeded with app.language. The configured language wins
// over the detected system language, even when the two differ.
func TestNewSeedsMappingsInConfiguredLanguageRegardlessOfSystem(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	body := `schema_version = 1

[app]
  language = "ja"
`
	if err := os.WriteFile(configPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, rt, err := config.Load(config.Overrides{ConfigPath: configPath, DataDir: filepath.Join(dir, "data")})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.Language != i18n.LangJapanese {
		t.Fatalf("config language was not loaded: %q", cfg.App.Language)
	}
	application, err := New(cfg, rt, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = application.repo.Close() })
	mapping, err := application.repo.GetByID(context.Background(), "seed_bili_message")
	if err != nil {
		t.Fatal(err)
	}
	wantName, wantTemplate := i18n.Builtin(i18n.LangJapanese, domain.PlatformBilibili, string(domain.KindMessage), "chat")
	if mapping.Name != wantName || mapping.TextTemplate != wantTemplate {
		t.Fatalf("fresh database should seed in the configured language: got %q / %q", mapping.Name, mapping.TextTemplate)
	}
}

func TestUpdateConfigKeepsStorageFieldsEmpty(t *testing.T) {
	dir := t.TempDir()
	overrideDir := filepath.Join(dir, "override-data")
	cfg, rt, err := config.Load(config.Overrides{
		ConfigPath: filepath.Join(dir, "config.toml"),
		DataDir:    overrideDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	application, err := New(cfg, rt, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = application.repo.Close() })

	next := application.Config()
	if next.Storage.DataDir != "" || next.Storage.DatabasePath != "" {
		t.Fatalf("resolved paths leaked into the config: %+v", next.Storage)
	}
	if _, err := application.UpdateConfig(next); err != nil {
		t.Fatal(err)
	}
	var persisted config.Config
	if _, err := toml.DecodeFile(rt.ConfigPath, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Storage.DataDir != "" || persisted.Storage.DatabasePath != "" {
		t.Fatalf("UpdateConfig wrote resolved paths to the file: %+v", persisted.Storage)
	}
}

func TestUpdateConfigRejectsOutOfRangeIntegers(t *testing.T) {
	dir := t.TempDir()
	cfg, rt, err := config.Load(config.Overrides{
		ConfigPath: filepath.Join(dir, "config.toml"),
		DataDir:    filepath.Join(dir, "data"),
	})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	application, err := New(cfg, rt, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = application.repo.Close() })

	next := application.Config()
	next.Middleware.HistorySize = 50001
	if _, err := application.UpdateConfig(next); err == nil || !strings.Contains(err.Error(), "history_size must be between 1 and 50000") {
		t.Fatalf("out-of-range history size should be rejected, got %v", err)
	}
	if application.Config().Middleware.HistorySize == 50001 {
		t.Fatal("rejected config was applied")
	}
	var persisted config.Config
	if _, err := toml.DecodeFile(rt.ConfigPath, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Middleware.HistorySize == 50001 {
		t.Fatal("rejected config was written to config.toml")
	}
}

func TestQueuePersistenceRestoresOverlayHistory(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Middleware.PersistQueue = true
	cfg.Middleware.PersistQueueFsyncMS = 10
	runtime := config.Runtime{
		ConfigPath:   filepath.Join(dir, "config.toml"),
		ConfigDir:    dir,
		DataDir:      filepath.Join(dir, "data"),
		DatabasePath: filepath.Join(dir, "data", "live-rechat.db"),
	}
	if err := os.MkdirAll(filepath.Dir(runtime.DatabasePath), 0o755); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	first, err := New(cfg, runtime, logger)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	first.Start(ctx)
	first.EmitEvent(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindMessage,
		Content: "persisted message", User: domain.User{ID: "u1", Name: "viewer"}, OccurredAt: time.Now(),
	})
	deadline := time.Now().Add(2 * time.Second)
	for first.EngineStats().History != 1 {
		if time.Now().After(deadline) {
			cancel()
			first.Stop()
			t.Fatal("the message never reached the queue")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	first.Stop()

	persistDir := filepath.Join(filepath.Dir(runtime.DatabasePath), "persist")
	for name, kind := range map[string]string{
		queuefile.MiddlewareName:    queuefile.KindMiddleware,
		queuefile.WebName:           queuefile.KindWeb,
		queuefile.WebHighlightsName: queuefile.KindWebHighlights,
		queuefile.WebhookName:       queuefile.KindWebhook,
	} {
		raw, err := os.ReadFile(filepath.Join(persistDir, name))
		if err != nil {
			t.Fatalf("queue persistence should create %s: %v", name, err)
		}
		if !strings.HasPrefix(string(raw), queuefile.Header(kind)) {
			t.Fatalf("%s should carry the %s header, got %q", name, kind, raw)
		}
	}
	raw, err := os.ReadFile(filepath.Join(persistDir, queuefile.WebName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "persisted message") {
		t.Fatalf("the overlay queue should store references, not message bodies: %q", raw)
	}

	second, err := New(cfg, runtime, logger)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Stop()
	if stats := second.EngineStats(); stats.History != 1 {
		t.Fatalf("the restored queue should hold one entry, got %d", stats.History)
	}
	if status := second.WebConsumer().Status(); status.Messages != 1 {
		t.Fatalf("the overlay history should be restored from its own references, got %d", status.Messages)
	}
}

func TestMiddlewareQueueDoesNotBackfillOverlayHistory(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Middleware.PersistQueue = true
	cfg.Middleware.PersistQueueFsyncMS = 10
	runtime := config.Runtime{
		ConfigPath:   filepath.Join(dir, "config.toml"),
		ConfigDir:    dir,
		DataDir:      filepath.Join(dir, "data"),
		DatabasePath: filepath.Join(dir, "data", "live-rechat.db"),
	}
	if err := os.MkdirAll(filepath.Dir(runtime.DatabasePath), 0o755); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	first, err := New(cfg, runtime, logger)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	first.Start(ctx)
	first.EmitEvent(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindMessage,
		Content: "middleware only", User: domain.User{ID: "u1", Name: "viewer"}, OccurredAt: time.Now(),
	})
	deadline := time.Now().Add(2 * time.Second)
	for first.EngineStats().History != 1 || first.WebConsumer().Status().Messages != 1 {
		if time.Now().After(deadline) {
			cancel()
			first.Stop()
			t.Fatal("the message never reached the middleware and overlay queues")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	first.Stop()
	if err := os.Remove(filepath.Join(filepath.Dir(runtime.DatabasePath), "persist", queuefile.WebName)); err != nil {
		t.Fatal(err)
	}

	second, err := New(cfg, runtime, logger)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Stop()
	if stats := second.EngineStats(); stats.History != 1 {
		t.Fatalf("the middleware queue should still restore one message, got %d", stats.History)
	}
	if status := second.WebConsumer().Status(); status.Messages != 0 {
		t.Fatalf("the middleware queue must not backfill overlay history, got %d", status.Messages)
	}
}

func TestCatalogPlatformsTrackAcFun(t *testing.T) {
	before := config.Default()
	if slices.Contains(catalogPlatforms(before), domain.PlatformAcFun) {
		t.Fatal("a disabled AcFun source must not be a catalog platform")
	}

	after := config.Default()
	after.Sources.AcFun.Enabled = true
	if !slices.Contains(catalogPlatforms(after), domain.PlatformAcFun) {
		t.Fatal("an enabled AcFun source must be a catalog platform")
	}
	if added := newlyEnabledCatalogPlatforms(before, after); !slices.Contains(added, domain.PlatformAcFun) {
		t.Fatal("enabling AcFun must arm one catalog fetch")
	}
}
