package acfun

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

// bananaGiftID is the catalog id of the free banana gift. The legacy banana
// signal does not carry an id, so it reuses the catalog entry.
const bananaGiftID int64 = 1

// acfunCoinsPerCNY converts a gift price. AcFun tops up 10 AC coins for one
// yuan, and every gift price is quoted in whole AC coins.
const acfunCoinsPerCNY = 10.0

// giftEntry is one item of the room gift list response.
type giftEntry struct {
	ID       int64       `json:"giftId"`
	Name     string      `json:"giftName"`
	Price    int         `json:"giftPrice"`
	PayType  int         `json:"payWalletType"`
	PngPic   []imageNode `json:"pngPicList"`
	SmallPng []imageNode `json:"smallPngPicList"`
	WebpPic  []imageNode `json:"webpPicList"`
}

type imageNode struct {
	URL string `json:"url"`
}

// icon returns the largest static picture of the gift.
func (e giftEntry) icon() string {
	for _, list := range [][]imageNode{e.PngPic, e.SmallPng, e.WebpPic} {
		for _, node := range list {
			if url := strings.TrimSpace(node.URL); url != "" {
				return strings.ReplaceAll(url, "http://", "https://")
			}
		}
	}
	return ""
}

// giftInfo is the catalog entry the event mapper needs.
type giftInfo struct {
	ID      int64
	Name    string
	Price   float64
	IconURL string
}

// giftCatalog keeps the room gift list in memory for one connection.
type giftCatalog struct {
	mu      sync.RWMutex
	items   map[int64]giftInfo
	loading bool
	loaded  bool
}

func (g *giftCatalog) get(id int64) (giftInfo, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	item, ok := g.items[id]
	return item, ok
}

func (g *giftCatalog) set(items map[int64]giftInfo) {
	g.mu.Lock()
	g.items = items
	g.loaded = true
	g.mu.Unlock()
}

// loadGiftCatalog seeds the catalog from the local copy and refreshes it when
// the stored one is missing or stale.
func (s *Source) loadGiftCatalog(ctx context.Context, client *apiClient, authorID string, cred credential, play playInfo, rt source.Runtime) {
	if cached := rt.CachedGiftCatalog(domain.PlatformAcFun); len(cached) > 0 {
		s.gifts.set(convertCachedGifts(cached))
	}
	if !rt.NeedsGiftCatalog(domain.PlatformAcFun) {
		return
	}
	s.refreshGiftCatalog(ctx, client, authorID, cred, play, rt)
}

// refreshGiftCatalog fetches the room gift list once per attempt.
func (s *Source) refreshGiftCatalog(ctx context.Context, client *apiClient, authorID string, cred credential, play playInfo, rt source.Runtime) {
	s.gifts.mu.Lock()
	if s.gifts.loading {
		s.gifts.mu.Unlock()
		return
	}
	s.gifts.loading = true
	s.gifts.mu.Unlock()

	entries, err := client.giftList(ctx, authorID, cred, play.liveID)

	s.gifts.mu.Lock()
	s.gifts.loading = false
	s.gifts.mu.Unlock()
	if err != nil {
		s.logger.Warn("acfun gift catalog load failed", "error", err)
		return
	}

	items := map[int64]giftInfo{}
	for _, entry := range entries {
		if entry.ID <= 0 || strings.TrimSpace(entry.Name) == "" {
			continue
		}
		price := 0.0
		if entry.PayType != 2 && entry.Price > 0 {
			price = float64(entry.Price) / acfunCoinsPerCNY
		}
		items[entry.ID] = giftInfo{
			ID:      entry.ID,
			Name:    strings.TrimSpace(entry.Name),
			Price:   price,
			IconURL: entry.icon(),
		}
	}
	if len(items) == 0 {
		s.logger.Warn("acfun gift catalog empty")
		return
	}
	s.gifts.set(items)
	catalog := make([]domain.GiftItem, 0, len(items))
	for _, item := range items {
		catalog = append(catalog, domain.GiftItem{
			Platform: domain.PlatformAcFun,
			SourceID: strconv.FormatInt(item.ID, 10),
			Name:     item.Name,
			Price:    item.Price,
			Currency: "CNY",
			IconURL:  item.IconURL,
			Metadata: map[string]any{"gift_id": item.ID},
		})
	}
	if err := rt.SaveGiftCatalog(domain.PlatformAcFun, catalog); err != nil {
		s.logger.Warn("acfun gift catalog save failed", "error", err)
	}
	s.logger.Info("acfun gift catalog updated", "count", len(items))
}

// convertCachedGifts rebuilds the in-memory catalog from the stored entries.
func convertCachedGifts(items []domain.GiftItem) map[int64]giftInfo {
	out := make(map[int64]giftInfo, len(items))
	for _, item := range items {
		id, err := strconv.ParseInt(strings.TrimSpace(item.SourceID), 10, 64)
		if err != nil || id <= 0 || strings.TrimSpace(item.Name) == "" {
			continue
		}
		out[id] = giftInfo{ID: id, Name: item.Name, Price: item.Price, IconURL: item.IconURL}
	}
	return out
}
