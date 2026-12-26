package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"math/big"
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
	webconsumer "github.com/ohmykreee/live-rechat/internal/consumer/web"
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
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	application.RefreshUpdate(ctx)
	if got := application.UpdateStatus(); got == nil || got.State != stored.State || got.Latest != stored.Latest || !got.CheckedAt.Equal(stored.CheckedAt) {
		t.Fatalf("a canceled refresh replaced the last completed result: %+v", got)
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
	t.Cleanup(application.Stop)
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
	t.Cleanup(application.Stop)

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
	t.Cleanup(application.Stop)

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

func TestUpdateConfigClassifiesRestartRequirements(t *testing.T) {
	tests := []struct {
		name  string
		apply func(*config.Config)
		want  []string
	}{
		{
			name:  "listen address",
			apply: func(c *config.Config) { c.Server.Host = "0.0.0.0" },
			want:  []string{"server.host"},
		},
		{
			name:  "trusted proxies",
			apply: func(c *config.Config) { c.Server.TrustedProxies = "127.0.0.1" },
			want:  []string{"server.trusted_proxies"},
		},
		{
			name:  "log output",
			apply: func(c *config.Config) { c.App.LogOutput = "stdout" },
			want:  []string{"app.log"},
		},
		{
			name:  "queue persistence",
			apply: func(c *config.Config) { c.Middleware.PersistQueue = true },
			want:  []string{"middleware.persist_queue"},
		},
		{
			name:  "avatar concurrency",
			apply: func(c *config.Config) { c.Server.AvatarConcurrency = 1 },
			want:  []string{"server.avatar_concurrency"},
		},
		{
			name:  "overlay websocket clients",
			apply: func(c *config.Config) { c.Consumers.Web.WSClientLimit = 1 },
			want:  []string{"consumers.web.ws_client_limit"},
		},
		{
			name:  "data directory",
			apply: func(c *config.Config) { c.Storage.DataDir = "next-data" },
			want:  []string{"storage.data_dir"},
		},
		{
			name:  "database path",
			apply: func(c *config.Config) { c.Storage.DatabasePath = "next.db" },
			want:  []string{"storage.database_path"},
		},
		{
			name: "hot settings",
			apply: func(c *config.Config) {
				c.App.Language = "ja"
				c.Middleware.ReorderWindowMS = 17
				c.Consumers.Web.MaxMessages = 10
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			rt := config.Runtime{
				ConfigPath:   filepath.Join(dir, "config.toml"),
				DataDir:      dir,
				DatabasePath: filepath.Join(dir, "test.db"),
			}
			application, err := New(config.Default(), rt, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(application.Stop)
			next := application.Config()
			test.apply(&next)
			restart, err := application.UpdateConfig(next)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(restart, test.want) {
				t.Fatalf("restart_required = %v, want %v", restart, test.want)
			}
		})
	}
}

func TestUpdateConfigPreservesStartupTLSFilesAndRejectsSchemaVersionMismatch(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	certPath, keyPath := writeAppTestCertificate(t, dir)
	cfg.Server.TLSCertFile = certPath
	cfg.Server.TLSKeyFile = keyPath
	rt := config.Runtime{
		ConfigPath:   filepath.Join(dir, "config.toml"),
		DataDir:      dir,
		DatabasePath: filepath.Join(dir, "test.db"),
	}
	application, err := New(cfg, rt, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(application.Stop)

	next := application.Config()
	next.Server.TLSCertFile = ""
	next.Server.TLSKeyFile = ""
	restart, err := application.UpdateConfig(next)
	if err != nil {
		t.Fatal(err)
	}
	if len(restart) != 0 {
		t.Fatalf("runtime TLS file overrides should not trigger a restart, got %v", restart)
	}
	applied := application.Config()
	if applied.Server.TLSCertFile != cfg.Server.TLSCertFile || applied.Server.TLSKeyFile != cfg.Server.TLSKeyFile {
		t.Fatalf("startup TLS file overrides were cleared: %+v", applied.Server)
	}
	var persisted config.Config
	if _, err := toml.DecodeFile(rt.ConfigPath, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Server.TLSCertFile != "" || persisted.Server.TLSKeyFile != "" {
		t.Fatalf("TLS file overrides were persisted: %+v", persisted.Server)
	}

	next = application.Config()
	next.SchemaVersion = 99
	next.Middleware.HistorySize = 321
	if _, err := application.UpdateConfig(next); err == nil || !strings.Contains(err.Error(), "schema_version") {
		t.Fatalf("mismatched schema_version should be rejected, got %v", err)
	}
	if got := application.Config().SchemaVersion; got != cfg.SchemaVersion {
		t.Fatalf("rejected save changed schema_version to %d", got)
	}
	if got := application.Config().Middleware.HistorySize; got != cfg.Middleware.HistorySize {
		t.Fatalf("rejected save changed history_size to %d", got)
	}
	if _, err := toml.DecodeFile(rt.ConfigPath, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.SchemaVersion != cfg.SchemaVersion || persisted.Middleware.HistorySize != cfg.Middleware.HistorySize {
		t.Fatalf("rejected save changed the saved config: schema_version=%d history_size=%d", persisted.SchemaVersion, persisted.Middleware.HistorySize)
	}
}

func writeAppTestCertificate(t *testing.T, dir string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "example.com"},
		DNSNames:     []string{"example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath
}

func TestFailedConfigSaveKeepsRunningConsumerSettings(t *testing.T) {
	dir := t.TempDir()
	rt := config.Runtime{ConfigPath: filepath.Join(dir, "config.toml"), DatabasePath: filepath.Join(dir, "test.db")}
	cfg := config.Default()
	if err := config.Save(rt.ConfigPath, cfg); err != nil {
		t.Fatal(err)
	}
	a, err := New(cfg, rt, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Stop)
	next := cfg
	next.Consumers.Web.Enabled = false
	// A directory in place of the staging file fails writes even as root.
	blocker := rt.ConfigPath + ".tmp"
	if err := os.Mkdir(blocker, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := a.UpdateConfig(next); err == nil {
		t.Fatal("expected a save error")
	}
	var saved config.Config
	if _, err := toml.DecodeFile(rt.ConfigPath, &saved); err != nil {
		t.Fatal(err)
	}
	if !saved.Consumers.Web.Enabled || !a.Config().Consumers.Web.Enabled || !a.WebConsumer().Status().Enabled {
		t.Fatal("failed save disabled the overlay on disk or at runtime")
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if _, err := a.UpdateConfig(next); err != nil {
		t.Fatal(err)
	}
	if a.WebConsumer().Status().Enabled {
		t.Fatal("a successful retry should disable the overlay immediately")
	}
}

type deliveryGate struct {
	web     *webconsumer.Consumer
	started chan struct{}
	resume  chan struct{}
}

func (g *deliveryGate) Consume(message domain.Message) {
	// Let the real web consumer receive the message before pausing delivery,
	// independent of the engine's randomized sink iteration order.
	g.web.Consume(message)
	close(g.started)
	select {
	case <-g.resume:
	case <-time.After(2 * time.Second): // A serialized clear may wait for delivery.
	}
}

func (g *deliveryGate) ConsumePresence(data domain.PresenceData) {
	g.web.ConsumePresence(data)
}

func (g *deliveryGate) QueueCleared() {
	g.web.QueueCleared()
}

func TestClearDuringDeliveryDoesNotRestoreOldPresence(t *testing.T) {
	rt := config.Runtime{DatabasePath: filepath.Join(t.TempDir(), "test.db")}
	a, err := New(config.Default(), rt, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	gate := &deliveryGate{web: a.WebConsumer(), started: make(chan struct{}), resume: make(chan struct{})}
	a.engine.AddSink("web", gate)
	a.Start(t.Context())
	a.EmitEvent(domain.Event{
		Platform: domain.PlatformDemo, Kind: domain.KindEnter, SourceID: "viewer",
		User: domain.User{ID: "before-clear", Name: "Ada"},
	})
	select {
	case <-gate.started:
	case <-time.After(2 * time.Second):
		t.Fatal("entry did not reach the consumer")
	}
	// The event is already in history, but its presence callback is pending.
	cleared := a.ClearQueue()
	close(gate.resume)
	a.engine.Stop() // Join delivery before inspecting the still-running overlay.
	if cleared != 1 || a.EngineStats().History != 0 {
		t.Fatalf("expected the one pending entry to be cleared, got %d", cleared)
	}
	if got := a.WebConsumer().Status(); got.Present != 0 || got.Messages != 0 {
		t.Fatalf("cleared entry returned to the overlay: present=%d messages=%d", got.Present, got.Messages)
	}
}

type messageSink chan domain.Message

func (s messageSink) Consume(msg domain.Message) { s <- msg }

func TestImportAndUndoAffectOnlyFutureMessages(t *testing.T) {
	ctx := t.Context()
	rt := config.Runtime{DatabasePath: filepath.Join(t.TempDir(), "styles.db")}
	app, err := New(config.Default(), rt, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Stop)
	delivered := make(messageSink, 3)
	app.engine.AddSink("test", delivered)
	app.Start(ctx)
	emit := func() domain.Message {
		t.Helper()
		app.EmitEvent(domain.Event{
			Platform: domain.PlatformDemo, Kind: domain.KindGift, SourceID: "rose", Item: "Rose",
			User: domain.User{Name: "Ada"}, Count: 2, OccurredAt: time.Unix(1700000000, 0),
		})
		var msg domain.Message
		select {
		case msg = <-delivered:
		case <-time.After(2 * time.Second):
			t.Fatal("gift was not delivered")
		}
		if msg.Mapping == nil {
			t.Fatal("gift has no style")
		}
		return msg
	}
	first := emit()
	// Two rows in the same import refer to the same style by ID and by source.
	byID := *first.Mapping
	byID.TextTemplate = "intermediate"
	bySource := byID
	bySource.ID = "from-another-installation"
	bySource.TextTemplate = "{count} from {user}"
	_, _, token, err := app.ImportMappings(ctx, []domain.Mapping{byID, bySource})
	if err != nil || token == nil {
		t.Fatalf("expected an undoable import: %v", err)
	}
	if got := emit(); got.Mapping.ID != first.Mapping.ID || got.Text != "2 from Ada" {
		t.Fatalf("wrong style after import: %+v", got)
	}
	result, err := app.UndoLast(ctx, token.Token)
	if err != nil || result.Restored != 1 || result.Deleted != 0 {
		t.Fatalf("expected one restored style, got %+v, %v", result, err)
	}
	if got := emit(); got.Text != first.Text {
		t.Fatalf("rendering after undo = %q, want %q", got.Text, first.Text)
	}
	history := app.EngineSnapshot(0)
	if len(history) != 3 {
		t.Fatalf("history has %d messages, want 3", len(history))
	}
	for i, want := range []string{first.Text, "2 from Ada", first.Text} {
		msg := history[i]
		if msg.Text != want || msg.Mapping == nil || msg.Mapping.ID != first.Mapping.ID {
			t.Errorf("history[%d] = %+v, want %q with style %q", i, msg, want, first.Mapping.ID)
		}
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
	t.Cleanup(first.Stop)
	first.Start(t.Context())
	first.EmitEvent(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindMessage,
		Content: "persisted message", User: domain.User{ID: "u1", Name: "viewer"}, OccurredAt: time.Now(),
	})
	deadline := time.Now().Add(2 * time.Second)
	for first.WebConsumer().Status().Messages != 1 {
		if time.Now().After(deadline) {
			t.Fatal("the message never reached the overlay")
		}
		time.Sleep(5 * time.Millisecond)
	}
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

	checkRestart := func(wantVisible int) {
		t.Helper()
		restored, err := New(cfg, runtime, logger)
		if err != nil {
			t.Fatal(err)
		}
		defer restored.Stop()
		if got := restored.EngineSnapshot(0); len(got) != 1 || got[0].Content != "persisted message" {
			t.Fatalf("unexpected middleware history: %+v", got)
		}
		if got := restored.WebConsumer().Status().Messages; got != wantVisible {
			t.Fatalf("restored overlay history = %d, want %d", got, wantVisible)
		}
	}
	checkRestart(1)
	// Without the overlay references, middleware history alone must not backfill it.
	if err := os.Remove(filepath.Join(persistDir, queuefile.WebName)); err != nil {
		t.Fatal(err)
	}
	checkRestart(0)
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
