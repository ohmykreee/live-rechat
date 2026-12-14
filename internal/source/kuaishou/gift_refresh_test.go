package kuaishou

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestRefreshGiftCatalogWebUpdatesLookup(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		_, _ = io.WriteString(w, `{"result":1,"gifts":[{"id":42,"name":"Rocket","unitPrice":20,"picUrl":[{"url":"http://example.test/rocket.png"}]}]}`)
	}))
	defer server.Close()

	oldURL := kuaishouGiftCatalogURL
	kuaishouGiftCatalogURL = server.URL
	t.Cleanup(func() { kuaishouGiftCatalogURL = oldURL })

	source := New(Config{Method: "web"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	runtime := &fakeRuntime{}
	if err := source.RefreshGiftCatalog(context.Background(), runtime); err != nil {
		t.Fatal(err)
	}
	info, ok := source.gifts.get(42)
	if !ok || info.Name != "Rocket" || info.UnitPrice != 20 || info.IconURL != "https://example.test/rocket.png" {
		t.Fatalf("unexpected in-memory gift: %+v", info)
	}
	if len(runtime.gifts) != 1 || runtime.gifts[0].Name != "Rocket" || runtime.gifts[0].Price != 2 {
		t.Fatalf("unexpected saved catalog: %+v", runtime.gifts)
	}
	if runtime.needsCalls != 0 {
		t.Fatal("manual refresh must not consume the automatic fetch flag")
	}
}

func TestRefreshGiftCatalogCompanionForcesOnlineFetch(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_, _ = io.WriteString(w, `{"result":1,"gifts":[{"id":42,"name":"Rocket","unitPrice":20}]}`)
	}))
	defer server.Close()

	oldURL := kuaishouGiftCatalogURL
	kuaishouGiftCatalogURL = server.URL
	t.Cleanup(func() { kuaishouGiftCatalogURL = oldURL })

	source := New(Config{Method: "companion"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	source.companionCatalogDone = true
	runtime := &fakeRuntime{gifts: []domain.GiftItem{{
		Platform: domain.PlatformKuaishou, SourceID: "7", Name: "Cached", Price: 1, Currency: "CNY",
	}}}
	if err := source.RefreshGiftCatalog(context.Background(), runtime); err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Fatalf("manual refresh made %d online requests, want 1", requests)
	}
	if runtime.needsCalls != 0 {
		t.Fatal("manual refresh must not consume the automatic fetch flag")
	}
	if _, ok := source.gifts.get(42); !ok {
		t.Fatal("fresh online gift is missing from the in-memory lookup")
	}
	if _, ok := source.gifts.get(7); !ok {
		t.Fatal("manual refresh dropped the cached catalog entry")
	}
	if len(runtime.gifts) != 2 {
		t.Fatalf("manual refresh saved %d entries, want 2", len(runtime.gifts))
	}
}
