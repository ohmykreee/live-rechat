package bilibili

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

type giftTestRuntime struct {
	saved      []domain.GiftItem
	needsCalls int
}

func (r *giftTestRuntime) Emit(domain.Event) {}
func (r *giftTestRuntime) Connected(string)  {}
func (r *giftTestRuntime) Warn(string)       {}
func (r *giftTestRuntime) CachedGiftCatalog(string) []domain.GiftItem {
	return nil
}
func (r *giftTestRuntime) NeedsGiftCatalog(string) bool {
	r.needsCalls++
	return true
}
func (r *giftTestRuntime) SaveGiftCatalog(_ string, items []domain.GiftItem) error {
	r.saved = append([]domain.GiftItem(nil), items...)
	return nil
}

func testGiftPanelResponse() string {
	return `{"code":0,"data":{"gift_config":{"base_config":{"list":[{"id":31036,"name":"Flower","price":100,"coin_type":"gold","img_basic":"https://example.test/flower.png"}]}}}}`
}

func TestRefreshGiftCatalogWithoutReconnect(t *testing.T) {
	roomParam := ""
	giftRoomParam := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/room_init":
			roomParam = r.URL.Query().Get("id")
			_, _ = io.WriteString(w, `{"code":0,"data":{"room_id":456}}`)
		case "/gift_panel":
			giftRoomParam = r.URL.Query().Get("room_id")
			_, _ = io.WriteString(w, testGiftPanelResponse())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	oldRoomURL, oldGiftURL := bilibiliRoomInitURL, bilibiliGiftCatalogURL
	bilibiliRoomInitURL = server.URL + "/room_init"
	bilibiliGiftCatalogURL = server.URL + "/gift_panel"
	t.Cleanup(func() {
		bilibiliRoomInitURL, bilibiliGiftCatalogURL = oldRoomURL, oldGiftURL
	})

	source := New(Config{Method: "web", RoomID: "123"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	runtime := &giftTestRuntime{}
	if err := source.RefreshGiftCatalog(context.Background(), runtime); err != nil {
		t.Fatal(err)
	}
	if roomParam != "123" || giftRoomParam != "456" {
		t.Fatalf("unexpected room resolution: room_init=%q gift=%q", roomParam, giftRoomParam)
	}
	if runtime.needsCalls != 0 {
		t.Fatal("manual refresh must not consume the automatic fetch flag")
	}
	if len(runtime.saved) != 1 || runtime.saved[0].SourceID != "31036" || runtime.saved[0].Name != "Flower" {
		t.Fatalf("unexpected saved catalog: %+v", runtime.saved)
	}
}

func TestRefreshGiftCatalogOfficialUsesConnectedRoom(t *testing.T) {
	giftRoomParam := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gift_panel" {
			http.NotFound(w, r)
			return
		}
		giftRoomParam = r.URL.Query().Get("room_id")
		_, _ = io.WriteString(w, testGiftPanelResponse())
	}))
	defer server.Close()

	oldGiftURL := bilibiliGiftCatalogURL
	bilibiliGiftCatalogURL = server.URL + "/gift_panel"
	t.Cleanup(func() { bilibiliGiftCatalogURL = oldGiftURL })

	source := New(Config{Method: "official"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	runtime := &giftTestRuntime{}
	if err := source.RefreshGiftCatalog(context.Background(), runtime); err == nil {
		t.Fatal("official refresh before a room is connected should fail")
	}
	source.officialRoomID.Store(789)
	if err := source.RefreshGiftCatalog(context.Background(), runtime); err != nil {
		t.Fatal(err)
	}
	if giftRoomParam != "789" {
		t.Fatalf("official refresh used room %q, want 789", giftRoomParam)
	}
}
