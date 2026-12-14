package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

type appRefreshSource struct {
	started chan struct{}
	stopped chan struct{}
	err     error

	mu    sync.Mutex
	calls int
}

func (s *appRefreshSource) ID() string       { return "test" }
func (s *appRefreshSource) Platform() string { return "test" }
func (s *appRefreshSource) Method() string   { return "test" }

func (s *appRefreshSource) Run(ctx context.Context, _ source.Runtime) error {
	s.started <- struct{}{}
	<-ctx.Done()
	close(s.stopped)
	return ctx.Err()
}

func (s *appRefreshSource) RefreshGiftCatalog(context.Context, source.Runtime) error {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	return s.err
}

func TestRefreshGiftCatalogRefreshesPlatformsIndependently(t *testing.T) {
	cfg := config.Default()
	cfg.Sources.Bilibili.Enabled = true
	cfg.Sources.AcFun.Enabled = true
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	bilibili := &appRefreshSource{started: make(chan struct{}, 1), stopped: make(chan struct{})}
	acfun := &appRefreshSource{started: make(chan struct{}, 1), stopped: make(chan struct{}), err: errors.New("offline")}
	manager := source.NewManager(func(domain.Event) {}, source.CatalogHooks{}, nil, logger, nil)
	manager.Apply([]source.Spec{
		{ID: "bilibili", Fingerprint: "bilibili", Build: func() (source.Source, error) { return bilibili, nil }},
		{ID: "acfun", Fingerprint: "acfun", Build: func() (source.Source, error) { return acfun, nil }},
	})
	t.Cleanup(manager.StopAll)
	for _, started := range []chan struct{}{bilibili.started, acfun.started} {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("source did not start")
		}
	}

	application := &App{cfg: cfg, sources: manager, logger: logger}
	result, err := application.RefreshGiftCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Platforms) != 1 || result.Platforms[0] != domain.PlatformBilibili {
		t.Fatalf("unexpected refreshed platforms: %v", result.Platforms)
	}
	if len(result.Failures) != 1 || result.Failures[0].Platform != domain.PlatformAcFun || result.Failures[0].Message != "offline" {
		t.Fatalf("unexpected refresh failures: %+v", result.Failures)
	}
	for _, test := range []struct {
		name   string
		source *appRefreshSource
	}{
		{name: "bilibili", source: bilibili},
		{name: "acfun", source: acfun},
	} {
		test.source.mu.Lock()
		calls := test.source.calls
		test.source.mu.Unlock()
		if calls != 1 {
			t.Fatalf("%s refresh calls = %d, want 1", test.name, calls)
		}
		select {
		case <-test.source.stopped:
			t.Fatalf("%s source stopped during catalog refresh", test.name)
		default:
		}
	}
}

func TestRefreshGiftCatalogNeedsCatalogPlatform(t *testing.T) {
	application := &App{cfg: config.Default()}
	if _, err := application.RefreshGiftCatalog(context.Background()); err == nil {
		t.Fatal("refresh without an enabled catalog platform should fail")
	}
}
