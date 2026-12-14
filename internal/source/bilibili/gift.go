package bilibili

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

var bilibiliGiftCatalogURL = "https://api.live.bilibili.com/xlive/web-room/v1/giftPanel/roomGiftList"
var bilibiliRoomInitURL = "https://api.live.bilibili.com/room/v1/Room/room_init"

type giftCatalogResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		GiftConfig struct {
			BaseConfig struct {
				List []struct {
					ID       int64   `json:"id"`
					Name     string  `json:"name"`
					Price    float64 `json:"price"`
					CoinType string  `json:"coin_type"`
					ImgBasic string  `json:"img_basic"`
				} `json:"list"`
			} `json:"base_config"`
		} `json:"gift_config"`
	} `json:"data"`
}

// loadGiftCatalog fetches the room gift panel once when the startup check asks
// for it. A failed fetch must not block the live connection.
func (s *Source) loadGiftCatalog(ctx context.Context, client *http.Client, roomID int64, rt source.Runtime) {
	if !rt.NeedsGiftCatalog(domain.PlatformBilibili) {
		return
	}
	if err := s.refreshGiftCatalog(ctx, client, roomID, rt); err != nil {
		s.logger.Warn("bilibili gift catalog load failed", "error", err)
	}
}

// RefreshGiftCatalog forces a gift panel fetch for the configured room without
// touching the running danmaku connection.
func (s *Source) RefreshGiftCatalog(ctx context.Context, rt source.Runtime) error {
	client := &http.Client{Timeout: 20 * time.Second}
	switch s.cfg.Method {
	case "web":
		roomID, err := s.resolveRoom(ctx, client, s.httpHeaders())
		if err != nil {
			return err
		}
		return s.refreshGiftCatalog(ctx, client, roomID, rt)
	case "official":
		roomID := s.officialRoomID.Load()
		if roomID <= 0 {
			return errors.New("connect the Bilibili official room first, then refresh the gift list")
		}
		return s.refreshGiftCatalog(ctx, client, roomID, rt)
	default:
		return source.ErrNotConfigured
	}
}

func (s *Source) refreshGiftCatalog(ctx context.Context, client *http.Client, roomID int64, rt source.Runtime) error {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()

	items, err := s.fetchGiftCatalog(ctx, client, roomID)
	if err != nil {
		return fmt.Errorf("could not fetch the Bilibili gift list; check the network and try again: %w", err)
	}
	if len(items) == 0 {
		return errors.New("Bilibili returned an empty gift list; try again later")
	}
	if err := rt.SaveGiftCatalog(domain.PlatformBilibili, items); err != nil {
		return fmt.Errorf("cannot save the Bilibili gift list; try again later: %w", err)
	}
	s.logger.Info("bilibili gift catalog updated", "count", len(items))
	return nil
}

func (s *Source) fetchGiftCatalog(ctx context.Context, client *http.Client, roomID int64) ([]domain.GiftItem, error) {
	endpoint, err := url.Parse(bilibiliGiftCatalogURL)
	if err != nil {
		return nil, err
	}
	query := endpoint.Query()
	query.Set("platform", "pc")
	query.Set("room_id", strconv.FormatInt(roomID, 10))
	endpoint.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	headers := s.httpHeaders()
	headers.Set("Referer", fmt.Sprintf("https://live.bilibili.com/%d", roomID))
	for key, values := range headers {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gift catalog returned status %d", response.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	return parseGiftCatalog(raw)
}

func parseGiftCatalog(raw []byte) ([]domain.GiftItem, error) {
	var payload giftCatalogResponse
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	if payload.Code != 0 {
		message := strings.TrimSpace(payload.Message)
		if message == "" {
			message = fmt.Sprintf("error code %d", payload.Code)
		}
		return nil, fmt.Errorf("%s", message)
	}
	out := make([]domain.GiftItem, 0, len(payload.Data.GiftConfig.BaseConfig.List))
	for _, entry := range payload.Data.GiftConfig.BaseConfig.List {
		name := strings.TrimSpace(entry.Name)
		if entry.ID <= 0 || name == "" {
			continue
		}
		price := entry.Price
		if entry.CoinType != "gold" {
			price = 0
		} else {
			price /= 1000
		}
		out = append(out, domain.GiftItem{
			Platform: domain.PlatformBilibili,
			SourceID: strconv.FormatInt(entry.ID, 10),
			Name:     name,
			Price:    price,
			Currency: "CNY",
			IconURL:  entry.ImgBasic,
			Metadata: map[string]any{"gift_id": entry.ID, "coin_type": entry.CoinType},
		})
	}
	return out, nil
}
