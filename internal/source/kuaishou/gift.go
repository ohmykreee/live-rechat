package kuaishou

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

var kuaishouGiftCatalogURL = "https://v.m.chenzhongtech.com/rest/wd/live/gift/all"

type giftInfo struct {
	ID        uint64
	Name      string
	UnitPrice int
	IconURL   string
}

type giftCatalog struct {
	mu    sync.RWMutex
	items map[uint64]giftInfo
}

func (g *giftCatalog) get(id uint64) (giftInfo, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	item, ok := g.items[id]
	return item, ok
}

func (g *giftCatalog) count() int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return len(g.items)
}

func (g *giftCatalog) set(items []domain.GiftItem) {
	next := make(map[uint64]giftInfo, len(items))
	for _, item := range items {
		raw := strings.TrimSpace(item.SourceID)
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 || strings.TrimSpace(item.Name) == "" {
			continue
		}
		next[id] = giftInfo{ID: id, Name: item.Name, UnitPrice: int(item.Price * 10), IconURL: item.IconURL}
	}
	g.mu.Lock()
	g.items = next
	g.mu.Unlock()
}

func (s *Source) loadGiftCatalog(ctx context.Context, client *http.Client, rt source.Runtime) {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	if cached := rt.CachedGiftCatalog(domain.PlatformKuaishou); len(cached) > 0 {
		s.gifts.set(cached)
	}
	if !rt.NeedsGiftCatalog(domain.PlatformKuaishou) {
		return
	}
	if err := s.refreshWebGiftCatalogLocked(ctx, client, rt); err != nil {
		s.logger.Warn("kuaishou gift catalog load failed", "error", err)
	}
}

func (s *Source) refreshWebGiftCatalog(ctx context.Context, client *http.Client, rt source.Runtime) error {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	return s.refreshWebGiftCatalogLocked(ctx, client, rt)
}

func (s *Source) refreshWebGiftCatalogLocked(ctx context.Context, client *http.Client, rt source.Runtime) error {
	items, err := fetchGiftCatalog(ctx, client, s)
	if err != nil {
		return fmt.Errorf("could not fetch the Kuaishou gift list; check the network and try again: %w", err)
	}
	if len(items) == 0 {
		return errors.New("Kuaishou returned an empty gift list; try again later")
	}
	converted := catalogItems(items)
	s.gifts.set(converted)
	if err := rt.SaveGiftCatalog(domain.PlatformKuaishou, converted); err != nil {
		return fmt.Errorf("cannot save the Kuaishou gift list; try again later: %w", err)
	}
	s.logger.Info("kuaishou gift catalog updated", "count", len(items))
	return nil
}

// RefreshGiftCatalog forces a catalog fetch for the active Kuaishou method
// without restarting the source.
func (s *Source) RefreshGiftCatalog(ctx context.Context, rt source.Runtime) error {
	switch s.cfg.Method {
	case "web":
		return s.refreshWebGiftCatalog(ctx, s.httpClient(), rt)
	case "companion":
		return s.refreshCompanionGiftCatalog(ctx, rt, true)
	default:
		return errors.New("this Kuaishou connection method does not provide a gift list; switch to direct or live companion mode and try again")
	}
}

func catalogItems(items map[uint64]giftInfo) []domain.GiftItem {
	out := make([]domain.GiftItem, 0, len(items))
	for _, item := range items {
		out = append(out, domain.GiftItem{
			Platform: domain.PlatformKuaishou,
			SourceID: strconv.FormatUint(item.ID, 10),
			Name:     item.Name,
			Price:    float64(item.UnitPrice) / 10,
			Currency: "CNY",
			IconURL:  item.IconURL,
			Metadata: map[string]any{"gift_id": item.ID, "unit_price": item.UnitPrice},
		})
	}
	return out
}

func fetchGiftCatalog(ctx context.Context, client *http.Client, s *Source) (map[uint64]giftInfo, error) {
	endpoint := kuaishouGiftCatalogURL
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return nil, err
	}
	header := s.requestHeaders("https://live.kuaishou.com/")
	header.Set("Host", "v.m.chenzhongtech.com")
	header.Set("Origin", "https://v.m.chenzhongtech.com")
	header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 16_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.6 Mobile/15E148 Safari/604.1")
	for key, values := range header {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 12<<20))
	if err != nil {
		return nil, err
	}
	var payload struct {
		Result int `json:"result"`
		Gifts  []struct {
			ID        uint64 `json:"id"`
			Name      string `json:"name"`
			UnitPrice int    `json:"unitPrice"`
			PicURL    []struct {
				URL string `json:"url"`
			} `json:"picUrl"`
		} `json:"gifts"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	out := make(map[uint64]giftInfo, len(payload.Gifts))
	for _, gift := range payload.Gifts {
		icon := ""
		if len(gift.PicURL) > 0 {
			icon = strings.ReplaceAll(gift.PicURL[0].URL, "http://", "https://")
		}
		if gift.ID == 0 {
			continue
		}
		out[gift.ID] = giftInfo{ID: gift.ID, Name: gift.Name, UnitPrice: gift.UnitPrice, IconURL: icon}
	}
	return out, nil
}
