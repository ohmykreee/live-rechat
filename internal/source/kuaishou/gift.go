package kuaishou

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
)

type giftInfo struct {
	ID        uint64
	Name      string
	UnitPrice int
	IconURL   string
}

type giftCatalog struct {
	mu      sync.RWMutex
	items   map[uint64]giftInfo
	loaded  bool
	loading bool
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

func (s *Source) loadGiftCatalog(ctx context.Context, client *http.Client) {
	catalog := &s.gifts
	catalog.mu.Lock()
	if catalog.loaded || catalog.loading {
		catalog.mu.Unlock()
		return
	}
	catalog.loading = true
	catalog.mu.Unlock()

	items, err := fetchGiftCatalog(ctx, client, s)
	catalog.mu.Lock()
	catalog.loading = false
	if err == nil {
		catalog.items = items
		catalog.loaded = true
	}
	catalog.mu.Unlock()
	if err != nil {
		s.logger.Warn("快手礼物列表加载失败，未知礼物将使用临时名称", "error", err)
		return
	}
	s.logger.Debug("快手礼物列表已加载", "count", len(items))
}

func fetchGiftCatalog(ctx context.Context, client *http.Client, s *Source) (map[uint64]giftInfo, error) {
	endpoint := "https://v.m.chenzhongtech.com/rest/wd/live/gift/all"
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
