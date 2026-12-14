package source

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

type refreshTestSource struct {
	started chan struct{}
	stopped chan struct{}
}

func (s *refreshTestSource) ID() string       { return "bilibili" }
func (s *refreshTestSource) Platform() string { return domain.PlatformBilibili }
func (s *refreshTestSource) Method() string   { return "web" }

func (s *refreshTestSource) Run(ctx context.Context, _ Runtime) error {
	s.started <- struct{}{}
	<-ctx.Done()
	close(s.stopped)
	return ctx.Err()
}

func (s *refreshTestSource) RefreshGiftCatalog(_ context.Context, rt Runtime) error {
	return rt.SaveGiftCatalog(domain.PlatformBilibili, []domain.GiftItem{{
		Platform: domain.PlatformBilibili,
		SourceID: "31036",
		Name:     "flower",
		Price:    0.1,
		Currency: "CNY",
	}})
}

func TestManagerRefreshGiftCatalogKeepsSourceRunning(t *testing.T) {
	var mu sync.Mutex
	var saved []domain.GiftItem
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	manager := NewManager(func(domain.Event) {}, CatalogHooks{
		Save: func(platform string, items []domain.GiftItem) error {
			mu.Lock()
			defer mu.Unlock()
			if platform != domain.PlatformBilibili {
				t.Fatalf("saved unexpected platform %q", platform)
			}
			saved = append([]domain.GiftItem(nil), items...)
			return nil
		},
	}, nil, logger, nil)
	source := &refreshTestSource{started: make(chan struct{}, 1), stopped: make(chan struct{})}
	manager.Apply([]Spec{{
		ID:          "bilibili",
		Fingerprint: "one",
		Build:       func() (Source, error) { return source, nil },
	}})
	t.Cleanup(manager.StopAll)

	select {
	case <-source.started:
	case <-time.After(time.Second):
		t.Fatal("source did not start")
	}
	if err := manager.RefreshGiftCatalog(context.Background(), "bilibili"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-source.stopped:
		t.Fatal("gift catalog refresh stopped the source")
	default:
	}
	mu.Lock()
	defer mu.Unlock()
	if len(saved) != 1 || saved[0].SourceID != "31036" || saved[0].Name != "flower" {
		t.Fatalf("unexpected saved catalog: %+v", saved)
	}
}

func TestManagerRefreshGiftCatalogRejectsMissingSource(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	manager := NewManager(func(domain.Event) {}, CatalogHooks{}, nil, logger, nil)
	if err := manager.RefreshGiftCatalog(context.Background(), "missing"); err == nil {
		t.Fatal("refreshing a missing source should fail")
	}
}
